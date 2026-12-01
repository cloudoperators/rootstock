// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// This file sets up workers and batches of submissions for Go throughput benchmarks.
// Setup, warm-up, and cleanup happen before or after the measured work.
// A reading is prepared PDU data; a submission wraps a reading with a unique submission ID.
// Producers send submissions to the queue; workers process them and write results to the cache.
// One benchmark operation is one submission processed and its result stored; a batch groups submissions.
package harness

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
	"github.com/cloudoperators/rootstock/internal/processing"
)

// ProcessorThroughputHarness keeps workers running while one batch of submissions is tested at a time.
type ProcessorThroughputHarness struct {
	results           *CountingCache
	queue             chan Submission
	readings          []Reading
	cfg               ThroughputConfig
	cancel            context.CancelFunc
	shutdownRequested <-chan struct{}
	processorDone     <-chan error
	mu                sync.Mutex
	active            bool
	producersDone     <-chan struct{}
	batchCancel       context.CancelFunc
	nextID            uint64
	stopOnce          sync.Once
	stopErr           error
}

type ThroughputConfig struct {
	WorkerCount     int
	ProducerCount   int
	QueueCapacity   int
	BatchTimeout    time.Duration
	StartupTimeout  time.Duration
	ShutdownTimeout time.Duration
	Cache           cache.Cache[CachedResult]
	StartProcessor  StartProcessor
}

// Fill in time limits and the processor function when the caller leaves them unset.
func (c ThroughputConfig) defaults() ThroughputConfig {
	// This works on a copy; the caller's configuration is left unchanged.
	if c.BatchTimeout == 0 {
		c.BatchTimeout = time.Minute
	}

	if c.StartupTimeout == 0 {
		c.StartupTimeout = 5 * time.Second
	}

	if c.ShutdownTimeout == 0 {
		c.ShutdownTimeout = 5 * time.Second
	}

	if c.StartProcessor == nil {
		c.StartProcessor = processing.Start
	}

	return c
}

// `NewProcessorThroughputHarness()` starts the workers and finishes a warm-up run.
// Call it before starting the benchmark timer; it also arranges cleanup when the test ends.
func NewProcessorThroughputHarness(
	tb testing.TB, cfg ThroughputConfig, readings []Reading,
) *ProcessorThroughputHarness {
	// Declare this a helper function.
	// Report setup failures at the caller's line rather than inside this helper.
	tb.Helper()

	// Check the settings before starting workers.
	cfg = cfg.defaults()
	if err := validateThroughput(cfg, readings); err != nil {
		tb.Fatal(err)
	}

	// Stop the workers when the test ends, even if setup fails.
	ctx, cancel := context.WithCancel(tb.Context())
	tb.Cleanup(cancel)
	// Keep a copy of `readings` so later changes by the caller cannot affect the test.
	h := &ProcessorThroughputHarness{
		results: NewCountingCache(cfg.Cache), queue: make(chan Submission, cfg.QueueCapacity),
		readings: append([]Reading(nil), readings...), cfg: cfg,
		cancel: cancel, shutdownRequested: ctx.Done(),
	}

	// Give the processor a cache that counts each finished result write.
	runtime, err := cfg.StartProcessor(ctx, h.queue, h.results, cfg.WorkerCount)
	if err != nil {
		tb.Fatalf("start throughput processor: %v", err)
	}

	if runtime.Done == nil {
		tb.Fatal("processor must supply a shutdown channel")
	}

	h.processorDone = runtime.Done

	// Cleanup waits until the workers have actually stopped.
	tb.Cleanup(func() {
		if err := h.Stop(); err != nil {
			tb.Errorf("throughput shutdown: %v", err)
		}
	})

	if runtime.Ready == nil {
		tb.Fatal("processor must supply a readiness channel")
	}

	// Wait for the workers to be ready before producers send submissions.
	waitForReady(ctx, tb, runtime, cfg.StartupTimeout)

	// Warm-up uses every prepared reading and sends at least `cfg.QueueCapacity` submissions, reusing readings if needed.
	// Producers wait for `warmup.Run()`; workers consume concurrently, so the queue may never fill.
	warmup, err := h.PrepareBatch(ctx, max(len(readings), cfg.QueueCapacity))
	if err != nil {
		tb.Fatalf("prepare throughput warm-up: %v", err)
	}

	// Warmup populates the result cache before timing, so measured writes replace existing PDU entries.
	// This moves initial cache allocations outside timing and may also warm CPU caches.
	// Wait for every warm-up write to finish so it cannot count toward the measured batch.
	if err := warmup.Run(); err != nil {
		tb.Fatalf("throughput warm-up: %v", err)
	}

	return h
}

// Check that the settings and readings are usable before starting any work.
func validateThroughput(cfg ThroughputConfig, readings []Reading) error {
	if cfg.WorkerCount < 1 || cfg.ProducerCount < 1 || cfg.QueueCapacity < 1 ||
		cfg.BatchTimeout <= 0 || cfg.StartupTimeout <= 0 || cfg.ShutdownTimeout <= 0 {
		return errors.New("invalid throughput configuration")
	}

	if len(readings) == 0 {
		return errors.New("throughput requires prepared readings")
	}

	// The processor uses the PDU ID as the result cache key.
	for _, reading := range readings {
		if reading.PDUID == "" {
			return errors.New("throughput reading requires a PDU ID")
		}
	}

	return nil
}

// Wait for the workers to be ready. Fail setup if they stop or take too long to start.
func waitForReady(ctx context.Context, tb testing.TB, runtime ProcessorRuntime, timeout time.Duration) {
	tb.Helper()

	// Startup has its own time limit even if the test's context has no deadline.
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-runtime.Ready:
	case <-runtime.Done:
		tb.Fatal("processor exited before readiness")
	case <-ctx.Done():
		tb.Fatalf("processor startup canceled: %v", ctx.Err())
	case <-timer.C:
		tb.Fatalf("processor did not become ready within %s", timeout)
	}
}

// A Batch groups submissions whose results must all reach the cache; the measured batch has `b.N` submissions.
// `Run()` releases the producers and waits for every result to be stored; warm-up uses a separate batch.
type Batch struct {
	h             *ProcessorThroughputHarness
	ctx           context.Context //nolint:containedctx // The batch keeps its context until it finishes or stops.
	cancel        context.CancelFunc
	gate          chan struct{}
	producersDone <-chan struct{}
	completion    <-chan struct{}
	count         uint64
	before        uint64
	runOnce       sync.Once
}

// `PrepareBatch()` reserves a unique submission ID for each submission and sets the expected result count.
// It starts the producers but holds them until `Run()`, keeping setup outside the measured time.
func (h *ProcessorThroughputHarness) PrepareBatch(ctx context.Context, count int) (*Batch, error) {
	// Keep two callers from preparing batches that would share the same result count.
	h.mu.Lock()
	defer h.mu.Unlock()

	if count < 1 {
		return nil, errors.New("batch requires a positive operation count")
	}

	if h.active {
		return nil, errors.New("another throughput batch is active")
	}

	if err := h.stateError(ctx); err != nil {
		return nil, err
	}

	// Check that assigning this batch's IDs will not exceed the largest uint64 value.
	if uint64(count) > ^uint64(0)-h.nextID {
		return nil, errors.New("submission ID range overflows")
	}

	// Prepare a notification that fires after all this batch's results have been stored.
	completion, err := h.results.Expect(uint64(count))
	if err != nil {
		return nil, err
	}

	// The batch's time limit starts here, including the time spent waiting for `Run()`.
	batchCtx, cancel := context.WithTimeout(ctx, h.cfg.BatchTimeout)
	// Save the starting write count so `Run()` can check how many new results this batch produced.
	batch := &Batch{
		h: h, ctx: batchCtx, cancel: cancel, gate: make(chan struct{}), completion: completion,
		count: uint64(count), before: h.results.Count(),
	}
	// Producers are created now but wait at the gate until `Run()` starts the measured work.
	batch.producersDone = batch.startProducers(count, h.nextID)
	// Reserve these submission IDs so the next batch starts with different ones.
	h.nextID += uint64(count)
	// Keep enough information for cleanup to stop producers, including those still at the gate.
	h.producersDone = batch.producersDone
	h.batchCancel = cancel
	h.active = true

	return batch, nil
}

// Each producer sends its own share of the submissions after `Run()` lets it start.
// The returned channel signals that sending has finished; workers may still be processing submissions.
func (b *Batch) startProducers(count int, offset uint64) <-chan struct{} {
	var ready, finished sync.WaitGroup

	// Avoid starting producers that would have no submissions to send.
	producers := min(count, b.h.cfg.ProducerCount)
	if producers < 1 {
		done := make(chan struct{})
		close(done)

		return done
	}

	stride := uint64(producers)
	nextID := offset

	ready.Add(producers)

	for producer := range producers {
		nextID++
		// Each producer keeps its own starting ID, then advances by the number of producers.
		firstID := nextID

		finished.Go(func() {
			ready.Done()

			// Cancellation can release a producer even if `Run()` never opens the gate.
			select {
			case <-b.ctx.Done():
				return
			case <-b.h.shutdownRequested:
				return
			case <-b.gate:
			}
			// Producers take turns through the batch's submission positions so each sends a different share.
			id := firstID

			for index := producer; index < count; {
				if b.ctx.Err() != nil {
					return
				}

				// Reuse prepared readings as needed, but give every submission a different submission ID.
				submission := Submission{ID: id, Reading: b.h.readings[index%len(b.h.readings)]}
				// A full queue blocks sending; cancellation must still let the producer exit.
				select {
				case <-b.ctx.Done():
					return
				case <-b.h.shutdownRequested:
					return
				case b.h.queue <- submission:
				}

				// Stop before stepping beyond this producer's final position or overflowing its ID.
				if count-index <= producers {
					return
				}

				index += producers
				id += stride
			}
		})
	}

	// Wait for every producer to start before returning control to the benchmark timer.
	ready.Wait()

	done := make(chan struct{})

	// One channel lets `Run()` and `Stop()` both wait for all producers to exit.
	go func() { finished.Wait(); close(done) }()

	return done
}

// `Run()` releases producers to send submissions and waits for their results while the benchmark timer runs.
// If the run fails, it stops the workers so leftover work cannot affect another measurement.
func (b *Batch) Run() error {
	ran := false

	// Closing the gate releases all producers; `runOnce` prevents a second call from closing it again.
	b.runOnce.Do(func() { ran = true; close(b.gate) })

	if !ran {
		return errors.New("throughput batch can only run once")
	}

	// Release the batch's deadline resources on both success and failure.
	defer b.cancel()

	// Producers finishing their submissions is not enough: workers may still be processing or storing results.
	err := b.h.wait(b.ctx, b.producersDone)
	if err == nil {
		err = b.h.wait(b.ctx, b.completion)
	}

	// A completion signal alone does not rule out extra writes, so also check the total increase.
	if err == nil && b.h.results.Count()-b.before != b.count {
		err = errors.New("processor publication count does not match submitted operations")
	}

	if err != nil {
		// Unfinished work may still exist; stop the whole runtime before allowing another batch.
		b.h.cancel()
	}

	b.h.mu.Lock()
	b.h.active = false
	b.h.mu.Unlock()

	return err
}

// Wait for sending or result storage to finish, while also checking for cancellation or worker failure.
func (h *ProcessorThroughputHarness) wait(ctx context.Context, done <-chan struct{}) error {
	if err := h.stateError(ctx); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-h.shutdownRequested:
		return context.Canceled
	case err := <-h.processorDone:
		return processorExitError(err)
	case <-done:
		// Completion and cancellation can arrive together; do not accept success after cancellation.
		return h.stateError(ctx)
	}
}

// Check whether the run was canceled or the workers stopped before continuing.
func (h *ProcessorThroughputHarness) stateError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	select {
	case <-h.shutdownRequested:
		return context.Canceled
	default:
	}

	// The default branch makes this a quick check, not a wait for workers to exit.
	select {
	case err := <-h.processorDone:
		return processorExitError(err)
	default:
		return nil
	}
}

// Workers stopping early is a failure, even if they report that they stopped without an error.
func processorExitError(err error) error {
	if err != nil {
		return fmt.Errorf("throughput processor exited: %w", err)
	}

	return errors.New("throughput processor exited before batch completion")
}

// `Stop()` asks the producers and workers to stop, then waits for them within one time limit.
// Calling it again is safe and returns the same result.
func (h *ProcessorThroughputHarness) Stop() error {
	// Cleanup and explicit `Stop()` calls share one shutdown attempt and its saved result.
	h.stopOnce.Do(func() {
		// Ask workers and producers to stop; cancellation alone does not wait for their exit.
		h.cancel()
		h.mu.Lock()
		producers := h.producersDone
		cancelBatch := h.batchCancel
		h.mu.Unlock()

		if cancelBatch != nil {
			cancelBatch()
		}

		// Producers and workers share this deadline rather than receiving separate time allowances.
		timer := time.NewTimer(h.cfg.ShutdownTimeout)
		defer timer.Stop()

		if producers != nil {
			select {
			case <-producers:
			case <-timer.C:
				h.stopErr = errors.New("throughput producers did not stop before the shutdown deadline")
				return
			}
		}

		select {
		case err := <-h.processorDone:
			h.stopErr = err
		case <-timer.C:
			h.stopErr = errors.New("throughput processor did not stop before the shutdown deadline")
		}
	})

	return h.stopErr
}

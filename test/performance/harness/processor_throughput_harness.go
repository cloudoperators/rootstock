// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// This file sets up workers and groups of readings for Go throughput benchmarks.
// Setup, warm-up, and cleanup happen before or after the measured work.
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

// ProcessorThroughputHarness keeps workers running while one group of readings is tested at a time.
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

// NewProcessorThroughputHarness starts the workers and finishes a warm-up run.
// Call it before starting the benchmark timer; it also arranges cleanup when the test ends.
func NewProcessorThroughputHarness(
	tb testing.TB, cfg ThroughputConfig, readings []Reading,
) *ProcessorThroughputHarness {
	// Setup and warm-up finish before timing starts.
	tb.Helper()

	// Check the settings before starting workers.
	cfg = cfg.defaults()
	if err := validateThroughput(cfg, readings); err != nil {
		tb.Fatal(err)
	}

	// Stop the workers when the test ends, even if setup fails.
	ctx, cancel := context.WithCancel(tb.Context())
	tb.Cleanup(cancel)
	// Keep a copy of the readings so later changes by the caller cannot affect the test.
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

	// Wait for the workers to be ready before giving them readings.
	waitForReady(ctx, tb, runtime, cfg.StartupTimeout)

	// Warm-up uses every PDU input and the queue before timing starts.
	warmup, err := h.PrepareBatch(ctx, max(len(readings), cfg.QueueCapacity))
	if err != nil {
		tb.Fatalf("prepare throughput warm-up: %v", err)
	}

	// Finish every warm-up result before counting results for the measured run.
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

// Batch prepares the goroutines that send readings and holds them until timing starts.
// Run releases them and waits until every result has been stored.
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

// PrepareBatch assigns unique IDs and sets how many finished results to wait for.
// It starts the senders but holds them until Run, keeping setup outside the measured time.
func (h *ProcessorThroughputHarness) PrepareBatch(ctx context.Context, count int) (*Batch, error) {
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

	if uint64(count) > ^uint64(0)-h.nextID {
		return nil, errors.New("submission ID range overflows")
	}

	completion, err := h.results.Expect(uint64(count))
	if err != nil {
		return nil, err
	}

	batchCtx, cancel := context.WithTimeout(ctx, h.cfg.BatchTimeout)
	batch := &Batch{
		h: h, ctx: batchCtx, cancel: cancel, gate: make(chan struct{}), completion: completion,
		count: uint64(count), before: h.results.Count(),
	}
	batch.producersDone = batch.startProducers(count, h.nextID)
	h.nextID += uint64(count)
	h.producersDone = batch.producersDone
	h.batchCancel = cancel
	h.active = true

	return batch, nil
}

// Each producer sends its own share of the readings after Run lets it start.
// The returned channel signals that sending has finished; workers may still be processing readings.
func (b *Batch) startProducers(count int, offset uint64) <-chan struct{} {
	var ready, finished sync.WaitGroup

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
		firstID := nextID

		finished.Go(func() {
			ready.Done()

			select {
			case <-b.ctx.Done():
				return
			case <-b.h.shutdownRequested:
				return
			case <-b.gate:
			}
			// Producers take turns through the reading positions so each sends a different share.
			id := firstID

			for index := producer; index < count; {
				if b.ctx.Err() != nil {
					return
				}

				submission := Submission{ID: id, Reading: b.h.readings[index%len(b.h.readings)]}
				select {
				case <-b.ctx.Done():
					return
				case <-b.h.shutdownRequested:
					return
				case b.h.queue <- submission:
				}

				if count-index <= producers {
					return
				}

				index += producers
				id += stride
			}
		})
	}

	ready.Wait()

	done := make(chan struct{})

	go func() { finished.Wait(); close(done) }()

	return done
}

// Run sends the readings and waits for all their results while the benchmark timer runs.
// If the run fails, it stops the workers so leftover work cannot affect another measurement.
func (b *Batch) Run() error {
	ran := false

	b.runOnce.Do(func() { ran = true; close(b.gate) })

	if !ran {
		return errors.New("throughput batch can only run once")
	}

	defer b.cancel()

	err := b.h.wait(b.ctx, b.producersDone)
	if err == nil {
		err = b.h.wait(b.ctx, b.completion)
	}

	if err == nil && b.h.results.Count()-b.before != b.count {
		err = errors.New("processor publication count does not match submitted operations")
	}

	if err != nil {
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

// Stop asks the senders and workers to stop, then waits for them within one time limit.
// Calling it again is safe and returns the same result.
func (h *ProcessorThroughputHarness) Stop() error {
	h.stopOnce.Do(func() {
		h.cancel()
		h.mu.Lock()
		producers := h.producersDone
		cancelBatch := h.batchCancel
		h.mu.Unlock()

		if cancelBatch != nil {
			cancelBatch()
		}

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

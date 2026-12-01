// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// Package harness prepares finite workloads and tracks completed cache writes
// for native Go throughput benchmarks.
//
// Naming used throughout the harness:
//   - Reading: prepared PDU measurement data, reused when a batch needs more submissions than readings.
//   - Submission: a reading plus a unique submission ID, sent to the queue by a producer.
//   - Result: the processed measurement data; CachedResult also carries its submission ID.
//   - Batch: a group of submissions whose results must all be stored before it finishes.
//   - Operation: one unit of work - submission processed and its result stored; the measured batch contains `b.N` operations.
//   - Producer: a goroutine that sends submissions to the queue.
//   - Worker: a processor goroutine that receives submissions and writes results to the cache.
//
// A PDU ID identifies the device; a submission ID identifies one submission of a reading from that device.
// Reusing a reading creates a new submission ID but keeps the same PDU ID and replaces that PDU's cached result.
package harness

import (
	"context"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
	"github.com/cloudoperators/rootstock/internal/processing"
)

// Reading is prepared PDU measurement data, before processing; multiple submissions can reuse it.
type Reading = processing.Reading

// Result is one processed, cache-ready PDU measurement.
type Result = processing.Result

// Source is a protocol-neutral mock PDU source.
type Source interface {
	// `IDs()` enumerates the stable PDU IDs served by the source.
	IDs() []string
	// `Read()` returns one scraped measurement for the given PDU ID.
	Read(ctx context.Context, pduID string) (Reading, error)
}

// Submission wraps a Reading with a unique submission ID for one trip through the processor.
type Submission = processing.Submission

// CachedResult wraps a Result with the submission ID that produced it.
// The processor stores it under `Result.PDUID` in the result cache.
type CachedResult = processing.CachedResult

// ProcessorRuntime represents an independently running processor. `Ready` closes once all
// workers are ready. `Done` delivers the terminal error (`nil` on clean shutdown),
// then closes, only after every worker has exited. `StartProcessor()` must return
// promptly and all started resources must respect cancellation, including when
// startup fails.
type ProcessorRuntime = processing.Runtime

// `StartProcessor()` connects a scenario to a production processor implementation.
// Its adapter must preserve submission IDs; it must not substitute test-side
// processing for production work. It does not own or close the input queue.
type StartProcessor func(context.Context, <-chan Submission, cache.Cache[CachedResult], int) (ProcessorRuntime, error)

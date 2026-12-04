// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

//go:build performance

package scenarios_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/test/performance/harness"
	"github.com/cloudoperators/rootstock/test/performance/mockpdu"
)

func scrapeInputs(tb testing.TB, n int) []harness.Reading {
	tb.Helper()

	source, err := mockpdu.NewRedfishScaled("../../../testdata/pdu-mockup", n)
	require.NoError(tb, err)

	inputs := make([]harness.Reading, 0, n)

	for _, id := range source.IDs() {
		reading, err := source.Read(tb.Context(), id)
		require.NoError(tb, err)

		inputs = append(inputs, reading)
	}

	return inputs
}

func BenchmarkRedfishProcessorThroughput(b *testing.B) {
	scenarios := []struct {
		name          string
		pdus          int
		workers       int
		producers     int
		queueCapacity int
	}{
		{name: "pdus=1/workers=1/producers=1", pdus: 1, workers: 1, producers: 1, queueCapacity: 256},
		{name: "pdus=10/workers=4/producers=4", pdus: 10, workers: 4, producers: 4, queueCapacity: 1024},
		{name: "pdus=100/workers=4/producers=4", pdus: 100, workers: 4, producers: 4, queueCapacity: 1024},
		{name: "pdus=1000/workers=4/producers=4", pdus: 1000, workers: 4, producers: 4, queueCapacity: 1024},
		{name: "pdus=100/workers=1/producers=4", pdus: 100, workers: 1, producers: 4, queueCapacity: 1024},
		{name: "pdus=100/workers=4/producers=1", pdus: 100, workers: 4, producers: 1, queueCapacity: 1024},
		{name: "pdus=100/workers=4/producers=8", pdus: 100, workers: 4, producers: 8, queueCapacity: 1024},
	}
	for _, scenario := range scenarios {
		b.Run(scenario.name, func(b *testing.B) { // B for Benchmark
			load := harness.NewProcessorThroughputHarness(b, harness.ThroughputConfig{
				WorkerCount: scenario.workers, ProducerCount: scenario.producers, QueueCapacity: scenario.queueCapacity,
			}, scrapeInputs(b, scenario.pdus))
			batch, err := load.PrepareBatch(b.Context(), b.N) // N for iteration counter
			require.NoError(b, err)
			b.ReportAllocs()
			// Completion remains timed: stopping after submission would omit queued processor work.
			b.ResetTimer()

			err = batch.Run()

			b.StopTimer()
			require.NoError(b, err)
			require.NoError(b, load.Stop())
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "results/s")
		})
	}
}

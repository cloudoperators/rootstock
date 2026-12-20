// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	redfishfilters "github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/internal/redfish"
	"github.com/cloudoperators/rootstock/performance/internal/pdumock"
	"github.com/cloudoperators/rootstock/pkg/log"
)

const scrapeTimeout = 30 * time.Second

func BenchmarkRedfishPipeline(b *testing.B) {
	// mockPDUs is the number of distinct simulated PDU servers a single rootstock instance has to scrape.
	// scrapeWorkers lists the numbers of concurrent scrape workers inside that instance to try against them,
	// comparable to the manager's workerCount. They share one cache and one HTTP client
	// b.SetParallelism multiplies each value by GOMAXPROCS, so the actual worker count is
	// scrapeWorkers * GOMAXPROCS (the default PERFTEST_CPU=1 makes the two equal).
	// A single instance is expected to handle 5000 PDUs, so the scrapeWorkers values stay low.
	scenarios := []struct {
		mockPDUs      int
		scrapeWorkers []int
	}{
		{mockPDUs: 1, scrapeWorkers: []int{1}},
		{mockPDUs: 100, scrapeWorkers: []int{1}},
		{mockPDUs: 1000, scrapeWorkers: []int{1}},
		{mockPDUs: 5000, scrapeWorkers: []int{1, 10, 100}},
	}

	// initialize global scrape rules
	err := redfishfilters.Update([]byte(rule))
	require.NoError(b, err, "Rule initialization error.")

	for _, scenario := range scenarios {
		b.Run(fmt.Sprintf("mockPDUs=%d", scenario.mockPDUs), func(b *testing.B) {
			// A benchmark that only calls b.Run is executed once, so the servers are built once per PDU
			// count and shut down when this block ends. Only the servers of the running scenario are alive.
			pdus := newMockPDUServers(b, scenario.mockPDUs)

			for _, workers := range scenario.scrapeWorkers {
				b.Run(fmt.Sprintf("scrapeWorkers=%d", workers), func(b *testing.B) {
					scrapeAll(b, pdus, workers)
				})
			}
		})
	}
}

// scrapeAll is the measured unit of work: it spreads b.N scrapes over the mock PDUs using scrapeWorkers
// concurrent workers (times GOMAXPROCS).
func scrapeAll(b *testing.B, pdus *mockPDUServers, scrapeWorkers int) {
	b.Helper()
	ctx := b.Context()
	b.SetParallelism(scrapeWorkers)
	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		// set scrape job (collect a single metric from a PDU)
		// includes:
		// - collect PDU index from PDU
		// - collect metric index from PDU selected from index
		// Each worker owns its job because the address changes on every scrape.
		job := manager.ScrapeJob{
			Username:     "",
			Password:     "",
			Protocol:     "redfish",
			Manufacturer: "Panduit",
		}

		for pb.Next() { // while there is another iteration to be done
			job.IP = pdus.nextHost()

			scrapeCtx, cancel := context.WithTimeout(ctx, scrapeTimeout)
			_, err := pdus.scraper.Scrape(scrapeCtx, &job)

			cancel()

			if err != nil {
				b.Errorf("Redfish scrape failed: %v", err)
				return
			}
		}
	})
	b.StopTimer()
}

// mockPDUServers is a pool of simulated PDUs together with a scraper that can reach them.
type mockPDUServers struct {
	pool    *pdumock.Pool
	scraper redfish.Scraper
}

// newMockPDUServers starts count in-memory PDU servers.
// They bind no OS port, which loopback TCP could not sustain at this scale.
func newMockPDUServers(b *testing.B, count int) *mockPDUServers {
	b.Helper()

	pool := pdumock.NewPool(b, count, RedfishServer())
	// Errors only: the scraper logs every scrape at info level.
	logger := log.New(log.WithLevel("error"))

	return &mockPDUServers{
		pool: pool,
		scraper: redfish.New(
			logger,
			scrapeTimeout,
			redfish.WithHTTPClient(pool.Client()),
			// Shared by all workers of the scenario, but not by other scenarios.
			redfish.WithCache(metric.NewCache()),
		),
	}
}

// nextHost returns the next PDU as a bare host, since the scraper adds the https:// scheme itself.
func (m *mockPDUServers) nextHost() string {
	return strings.TrimPrefix(m.pool.NextTarget(), "http://")
}

// Redfish resource routes and the fixtures that back them.
const (
	routeRackPDUs        = "/redfish/v1/PowerEquipment/RackPDUs"
	routeRackPDU1        = "/redfish/v1/PowerEquipment/RackPDUs/1"
	routeRackPDU1Metrics = "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics"

	fixtureRackPDUs        = "../../testdata/pdu-mockup/redfish/v1/PowerEquipment/RackPDUs/index.json"
	fixtureRackPDU1        = "../../testdata/pdu-mockup/redfish/v1/PowerEquipment/RackPDUs/1/index.json"
	fixtureRackPDU1Metrics = "../../testdata/pdu-mockup/redfish/v1/PowerEquipment/RackPDUs/1/Metrics/index.json"
)

// RedfishServer serves the RackPDUs collection, PDU 1 metadata and summary metrics from a single handler.
func RedfishServer() http.HandlerFunc {
	fixtures := map[string][]byte{
		routeRackPDUs:        mustReadFixture(fixtureRackPDUs),
		routeRackPDU1:        mustReadFixture(fixtureRackPDU1),
		routeRackPDU1Metrics: mustReadFixture(fixtureRackPDU1Metrics),
	}

	return func(w http.ResponseWriter, r *http.Request) {
		data, ok := fixtures[strings.TrimSuffix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	}
}

func mustReadFixture(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(fmt.Errorf("load Redfish fixture %q: %w", path, err))
	}

	return data
}

const rule = `common:
  labels:
    commonIDs: &commonIDs
      uri: ."@odata.id"
      id: .Id

filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/1
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/1/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
            help: "Total PDU power consumption in watts"
            labels:
              <<: *commonIDs

          - key: apparent_power_va
            value: .PowerWatts.ApparentVA
            type: gauge
            help: "Total PDU apparent power in volt-amperes"
            labels:
              <<: *commonIDs

          - key: reactive_power_var
            value: .PowerWatts.ReactiveVAR
            type: gauge
            help: "Total PDU reactive power in volt-amperes reactive"
            labels:
              <<: *commonIDs

          - key: power_factor
            value: .PowerWatts.PowerFactor
            type: gauge
            help: "PDU power factor"
            labels:
              <<: *commonIDs

          - key: energy_kwh
            value: .EnergykWh.Reading
            type: counter
            help: "Total PDU energy consumption in kilowatt-hours"
            labels:
              <<: *commonIDs
`

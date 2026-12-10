// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cloudoperators/rootstock/internal/filters"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/redfish"
	"github.com/stretchr/testify/assert"
)

func BenchmarkRedfishPipeline(b *testing.B) {
	scenarios := []struct {
		parallelism int
	}{
		{1}, {10}, {100}, {500}, {1000}, {5000},
	}

	const scrapeTimeout = 30 * time.Second

	// Share a native in-memory HTTP server; this measures HTTP-to-cache work, not loopback TCP capacity.
	// Performance tests would crash because the TCP overhead was too great to handle all the requests.
	server := httptest.NewTestServer(b, RedfishServer())
	defer server.Close()
	scrape := redfish.NewScraper(redfish.WithHTTPClient(server.Client()))

	// initialize global scrape rules
	err := filters.Update([]byte(rule))
	assert.Nil(b, err, "Rule initialization error.")

	// set scrape job (collect a single metric from a PDU)
	// includes:
	// - collect PDU index from PDU
	// - collect metric index from PDU selected from index
	job := manager.ScrapeJob{
		IP:           server.URL, // Include the scheme so the scraper uses HTTP for the mock server.
		Username:     "",
		Password:     "",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	}

	for _, scenario := range scenarios {
		b.Run(fmt.Sprintf("parallelism=%d", scenario.parallelism), func(b *testing.B) {
			ctx := b.Context()
			b.SetParallelism(scenario.parallelism)
			b.ReportAllocs()
			b.ResetTimer()

			// this is the benchmark's unit of work
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() { // while there is another iteration to be done
					scrapeCtx, cancel := context.WithTimeout(ctx, scrapeTimeout)
					_, err := scrape(scrapeCtx, &job)
					cancel()
					if err != nil {
						b.Errorf("Redfish scrape failed: %v", err)
						return
					}
				}
			})
			b.StopTimer()
		})
	}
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

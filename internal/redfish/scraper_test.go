// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// newTestDevice returns a scraper bound to a [newTestServer].
func newTestDevice(t *testing.T, responses map[string]json.RawMessage, failures map[string]int) *scraper {
	t.Helper()

	return newTestScraper(t, newTestServer(t, responses, failures).Listener.Addr().String())
}

// newTestServer starts a TLS test server that serves responses for the given
// paths, fails the paths in failures with the given HTTP status code, and
// returns 404 for everything else. TLS is required because the scraper
// hardcodes "https://"; the client's InsecureSkipVerify accepts the test cert.
func newTestServer(t *testing.T, responses map[string]json.RawMessage, failures map[string]int) *httptest.Server {
	t.Helper()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code, ok := failures[r.URL.Path]; ok {
			http.Error(w, http.StatusText(code), code)
			return
		}

		body, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}

		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	return server
}

// newTestScraper returns a scraper bound to the device at ip.
func newTestScraper(t *testing.T, ip string) *scraper {
	t.Helper()

	base, ok := New(log.NewMockLogger(), 5*time.Second).(*scraper)
	require.True(t, ok)

	s, err := base.forDevice(ip, "testuser", "testpass")
	require.NoError(t, err)

	return s
}

// mustJSON marshals v to JSON and panics if that fails.
func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}

	return b
}

// --- fetchMemberURLs ---

func TestFetchMemberURLs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		doc  map[string]any
		want []string
	}{
		{
			name: "standard Members key",
			doc: map[string]any{
				"Members": []any{
					map[string]any{"@odata.id": "/RackPDUs/1"},
					map[string]any{"@odata.id": "/RackPDUs/2"},
				},
			},
			want: []string{"/RackPDUs/1", "/RackPDUs/2"},
		},
		{
			name: "vendor-specific key falls back to scan",
			doc: map[string]any{
				"Branches": []any{
					map[string]any{"@odata.id": "/Branches/A"},
				},
			},
			want: []string{"/Branches/A"},
		},
		{
			name: "Members takes priority over other array keys",
			doc: map[string]any{
				"Members": []any{
					map[string]any{"@odata.id": "/Members/1"},
				},
				"Branches": []any{
					map[string]any{"@odata.id": "/Branches/A"},
				},
			},
			want: []string{"/Members/1"},
		},
		{
			name: "fallback scan collects every vendor-specific array key",
			doc: map[string]any{
				"Branches": []any{
					map[string]any{"@odata.id": "/Branches/A"},
				},
				"Outlets": []any{
					map[string]any{"@odata.id": "/Outlets/1"},
				},
			},
			want: []string{"/Branches/A", "/Outlets/1"},
		},
		{
			name: "empty document returns no members",
			doc:  map[string]any{},
			want: []string{},
		},
		{
			name: "array without @odata.id objects returns no members",
			doc: map[string]any{
				"Tags": []any{"foo", "bar"},
			},
			want: []string{},
		},
	}

	const path = "/redfish/v1/PowerEquipment/RackPDUs"

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newTestDevice(t, map[string]json.RawMessage{path: mustJSON(tc.doc)}, nil)

			got, err := s.fetchMemberURLs(context.Background(), path)
			require.NoError(t, err)
			// The fallback scan iterates a map, so member order is not stable.
			assert.ElementsMatch(t, tc.want, got)
		})
	}
}

// --- findMeta ---

func TestFindMeta(t *testing.T) {
	t.Parallel()

	raw := []byte(`{"Manufacturer":"Panduit","Name":"PDU-1"}`)
	meta, err := metric.NewMeta(raw, "1.2.3.4", metric.Redfish)
	require.NoError(t, err)

	metas := map[string]metric.Metadata{
		"/redfish/v1/PowerEquipment/RackPDUs/1": meta,
	}

	tests := []struct {
		name     string
		routeURL string
		wantNil  bool
	}{
		{
			name:     "exact match",
			routeURL: "/redfish/v1/PowerEquipment/RackPDUs/1",
			wantNil:  false,
		},
		{
			name:     "parent is the metadata URL",
			routeURL: "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
			wantNil:  false,
		},
		{
			name:     "grandparent is the metadata URL",
			routeURL: "/redfish/v1/PowerEquipment/RackPDUs/1/Branches/A",
			wantNil:  false,
		},
		{
			name:     "no ancestor in metas returns nil",
			routeURL: "/redfish/v1/PowerEquipment/RackPDUs/2/Metrics",
			wantNil:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := findMeta(tc.routeURL, metas)
			if tc.wantNil {
				assert.Nil(t, got)
			} else {
				assert.NotNil(t, got)
			}
		})
	}
}

// --- resolveWildcards ---

func TestResolveWildcards(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		pattern   string
		responses map[string]json.RawMessage
		failures  map[string]int
		want      []string
		wantErrs  int
	}{
		{
			name:    "no wildcard returns pattern unchanged",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
			want:    []string{"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics"},
		},
		{
			name:    "single wildcard expands to all collection members",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics",
			responses: map[string]json.RawMessage{
				"/redfish/v1/PowerEquipment/RackPDUs": mustJSON(map[string]any{
					"Members": []any{
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1"},
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/2"},
					},
				}),
			},
			want: []string{
				"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
				"/redfish/v1/PowerEquipment/RackPDUs/2/Metrics",
			},
		},
		{
			name:    "nested wildcards expand recursively",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Branches/#",
			responses: map[string]json.RawMessage{
				"/redfish/v1/PowerEquipment/RackPDUs": mustJSON(map[string]any{
					"Members": []any{
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1"},
					},
				}),
				"/redfish/v1/PowerEquipment/RackPDUs/1/Branches": mustJSON(map[string]any{
					"Members": []any{
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1/Branches/A"},
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1/Branches/B"},
					},
				}),
			},
			want: []string{
				"/redfish/v1/PowerEquipment/RackPDUs/1/Branches/A",
				"/redfish/v1/PowerEquipment/RackPDUs/1/Branches/B",
			},
		},
		{
			name:    "collection fetch error is returned with no URLs",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics",
			failures: map[string]int{
				"/redfish/v1/PowerEquipment/RackPDUs": http.StatusServiceUnavailable,
			},
			wantErrs: 1,
		},
		{
			name:    "nested member fetch error is skipped and returned",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Branches/#",
			responses: map[string]json.RawMessage{
				"/redfish/v1/PowerEquipment/RackPDUs": mustJSON(map[string]any{
					"Members": []any{
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1"},
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/2"},
					},
				}),
				"/redfish/v1/PowerEquipment/RackPDUs/1/Branches": mustJSON(map[string]any{
					"Members": []any{
						map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1/Branches/A"},
					},
				}),
			},
			failures: map[string]int{
				"/redfish/v1/PowerEquipment/RackPDUs/2/Branches": http.StatusServiceUnavailable,
			},
			want:     []string{"/redfish/v1/PowerEquipment/RackPDUs/1/Branches/A"},
			wantErrs: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newTestDevice(t, tc.responses, tc.failures)

			got, errs := s.resolveWildcards(context.Background(), tc.pattern)

			assert.Equal(t, tc.want, got)
			assert.Len(t, errs, tc.wantErrs)
		})
	}
}

// --- get ---

func TestGet(t *testing.T) {
	t.Parallel()

	const path = "/redfish/v1/test"

	tests := []struct {
		name           string
		responseStatus int
		responseBody   string
		gets           int
		wantErr        bool
		wantBody       string
		wantRequests   int
	}{
		{
			name:           "returns body and sends basic auth",
			responseStatus: http.StatusOK,
			responseBody:   `{"Name":"PDU-1"}`,
			gets:           1,
			wantBody:       `{"Name":"PDU-1"}`,
			wantRequests:   1,
		},
		{
			name:           "repeated gets are served from the cache",
			responseStatus: http.StatusOK,
			responseBody:   `{"Name":"PDU-1"}`,
			gets:           3,
			wantBody:       `{"Name":"PDU-1"}`,
			wantRequests:   1,
		},
		{
			name:           "returns error on non-200 and does not cache it",
			responseStatus: http.StatusUnauthorized,
			gets:           2,
			wantErr:        true,
			wantRequests:   2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var (
				mu               sync.Mutex
				requests         int
				gotUser, gotPass string
			)

			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				requests++
				gotUser, gotPass, _ = r.BasicAuth()
				mu.Unlock()

				w.WriteHeader(tc.responseStatus)
				_, _ = w.Write([]byte(tc.responseBody))
			}))
			t.Cleanup(server.Close)

			s := newTestScraper(t, server.Listener.Addr().String())

			for range tc.gets {
				body, err := s.get(context.Background(), path)
				if tc.wantErr {
					require.Error(t, err)
					continue
				}

				require.NoError(t, err)
				assert.JSONEq(t, tc.wantBody, string(body))
			}

			mu.Lock()
			defer mu.Unlock()

			assert.Equal(t, tc.wantRequests, requests)
			assert.Equal(t, "testuser", gotUser)
			assert.Equal(t, "testpass", gotPass)
		})
	}
}

// --- Scrape (end-to-end) ---

const (
	rackPDUs = "/redfish/v1/PowerEquipment/RackPDUs"

	scraperFilterContent = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
            help: "Total PDU power consumption in watts"
            labels:
              uri: ."@odata.id"
`
)

type testPDU struct {
	name   string
	serial string
	watts  float64
}

// pduResponses returns the Redfish documents for a RackPDUs collection holding
// pdus, numbered from 1, each with a metadata and a Metrics document.
func pduResponses(pdus ...testPDU) map[string]json.RawMessage {
	res := make(map[string]json.RawMessage, 2*len(pdus)+1)
	members := make([]any, 0, len(pdus))

	for i, p := range pdus {
		u := fmt.Sprintf("%s/%d", rackPDUs, i+1)
		members = append(members, map[string]any{"@odata.id": u})
		res[u] = mustJSON(map[string]any{"Manufacturer": "Panduit", "Name": p.name, "SerialNumber": p.serial})
		res[u+"/Metrics"] = mustJSON(map[string]any{
			"@odata.id":  u + "/Metrics",
			"PowerWatts": map[string]any{"Reading": p.watts},
		})
	}

	res[rackPDUs] = mustJSON(map[string]any{"Members": members})

	return res
}

// resetSingletonCache returns the process-wide metric cache singleton, emptied
// before and after the test so that sequential tests do not observe each
// other's metrics. Callers must not run in parallel.
func resetSingletonCache(t *testing.T) metric.Cache {
	t.Helper()

	c := metric.GetCache()
	clearCache(t, c)
	t.Cleanup(func() { clearCache(t, c) })

	return c
}

func clearCache(t *testing.T, c metric.Cache) {
	t.Helper()

	for id := range c.GetAll() {
		require.NoError(t, c.Delete(id))
	}
}

func TestScrape(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state and the
	// singleton cache is shared.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	onePDU := pduResponses(testPDU{name: "PDU-1", serial: "SN001", watts: 1234.5})
	twoPDUs := pduResponses(
		testPDU{name: "PDU-A", serial: "SN001", watts: 1234.5},
		testPDU{name: "PDU-B", serial: "SN002", watts: 567.8},
	)

	tests := []struct {
		name string

		manufacturer string
		nilJob       bool

		responses map[string]json.RawMessage
		failures  map[string]int
		scrapes   int
		withCache bool

		wantErr     string
		wantMetrics map[string]float64
		wantLabels  map[string]string
	}{
		{
			name:         "single PDU produces one metric with origin, content and device labels",
			manufacturer: "Panduit",
			responses:    onePDU,
			wantMetrics:  map[string]float64{rackPDUs + "/1/Metrics": 1234.5},
			wantLabels: map[string]string{
				"protocol":     "redfish",
				"manufacturer": "Panduit",
				"uri":          rackPDUs + "/1/Metrics",
				"deviceName":   "PDU-1",
				"serialNumber": "SN001",
			},
		},
		{
			name:         "two PDUs produce distinct metrics",
			manufacturer: "Panduit",
			responses:    twoPDUs,
			wantMetrics: map[string]float64{
				rackPDUs + "/1/Metrics": 1234.5,
				rackPDUs + "/2/Metrics": 567.8,
			},
		},
		{
			name:         "repeated scrapes do not create duplicates",
			manufacturer: "Panduit",
			responses:    onePDU,
			scrapes:      2,
			wantMetrics:  map[string]float64{rackPDUs + "/1/Metrics": 1234.5},
		},
		{
			name:         "data fetch failure on one PDU does not fail the scrape",
			manufacturer: "Panduit",
			responses:    twoPDUs,
			failures:     map[string]int{rackPDUs + "/1/Metrics": http.StatusServiceUnavailable},
			wantMetrics:  map[string]float64{rackPDUs + "/2/Metrics": 567.8},
		},
		{
			name:         "WithCache writes into the given cache only",
			manufacturer: "Panduit",
			responses:    onePDU,
			withCache:    true,
			wantMetrics:  map[string]float64{rackPDUs + "/1/Metrics": 1234.5},
		},
		{
			name:         "unknown manufacturer fails without writing metrics",
			manufacturer: "UnknownVendor",
			responses:    onePDU,
			wantErr:      "get meta route",
		},
		{
			name:         "metadata fetch failure fails without writing metrics",
			manufacturer: "Panduit",
			responses:    onePDU,
			failures:     map[string]int{rackPDUs + "/1": http.StatusForbidden},
			wantErr:      "no metadata fetched",
		},
		{
			name:    "nil job is rejected",
			nilJob:  true,
			wantErr: "must not be nil",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			singleton := resetSingletonCache(t)
			addr := newTestServer(t, tc.responses, tc.failures).Listener.Addr().String()

			target := singleton

			var opts []Option

			if tc.withCache {
				target = metric.NewCache()
				opts = append(opts, WithCache(target))
			}

			var job *manager.ScrapeJob
			if !tc.nilJob {
				job = &manager.ScrapeJob{
					IP:           addr,
					Username:     "admin",
					Password:     "password",
					Protocol:     metric.Redfish,
					Manufacturer: tc.manufacturer,
				}
			}

			s := New(log.NewMockLogger(), 5*time.Second, opts...)

			var (
				status int
				err    error
			)

			for range max(tc.scrapes, 1) {
				status, err = s.Scrape(context.Background(), job)
			}

			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, http.StatusOK, status)
			}

			got := make(map[string]float64)

			for _, m := range target.GetAll() {
				rm := m.Read()
				assert.Equal(t, "power_watts", rm.Key)
				assert.Equal(t, addr, rm.Labels["deviceIP"])

				for k, v := range tc.wantLabels {
					assert.Equal(t, v, rm.Labels[k], "label %q", k)
				}

				got[rm.Labels["route"]] = rm.Value
			}

			require.Len(t, got, len(tc.wantMetrics))

			for route, want := range tc.wantMetrics {
				assert.InDelta(t, want, got[route], 1e-9, "route %q", route)
			}

			if tc.withCache {
				assert.Empty(t, singleton.GetAll(), "WithCache must not write to the singleton")
			}
		})
	}
}

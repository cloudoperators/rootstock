// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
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

// newTestDevice starts a TLS test server that serves responses for the given
// paths, fails the paths in failures with the given HTTP status code, and
// returns 404 for everything else. It returns a scraper bound to that server.
func newTestDevice(t *testing.T, responses map[string]json.RawMessage, failures map[string]int) *scraper {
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

	return newTestScraper(t, server.Listener.Addr().String())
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

// --- extractMemberURLs ---

func TestExtractMemberURLs(t *testing.T) {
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
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestExtractMemberURLs_MultipleVendorKeys verifies that the fallback scan
// collects URLs from every matching array field, not just the first one found.
func TestExtractMemberURLs_MultipleVendorKeys(t *testing.T) {
	t.Parallel()

	const path = "/redfish/v1/PowerEquipment/RackPDUs"

	doc := map[string]any{
		"Branches": []any{
			map[string]any{"@odata.id": "/Branches/A"},
		},
		"Outlets": []any{
			map[string]any{"@odata.id": "/Outlets/1"},
		},
	}

	s := newTestDevice(t, map[string]json.RawMessage{path: mustJSON(doc)}, nil)

	got, err := s.fetchMemberURLs(context.Background(), path)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"/Branches/A", "/Outlets/1"}, got)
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

// --- resolvePattern ---

func TestResolvePattern(t *testing.T) {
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

// --- Scraper (end-to-end) ---

const scraperFilterContent = `filters:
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

// newScraperTestServer returns a TLS [httptest.Server] serving the minimum set of
// Redfish endpoints the scraper will call. TLS is required because Scrape
// hardcodes "https://"; the client's InsecureSkipVerify accepts the test cert.
func newScraperTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()

	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Members":[{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/1"}]}`)
	})

	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Manufacturer":"Panduit","Name":"PDU-1","SerialNumber":"SN001"}`)
	})

	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1/Metrics", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w,
			`{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics","Id":"Metrics","PowerWatts":{"Reading":1234.5}}`,
		)
	})

	return httptest.NewTLSServer(mux)
}

func TestScrape_Success(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	statusCode, err := s.Scrape(context.Background(), &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	})

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, statusCode)

	metrics := cache.GetAll()
	assert.Len(t, metrics, 1, "expected exactly one metric (power_watts) in cache")
}

func TestScrape_UnknownManufacturer(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	_, err := s.Scrape(context.Background(), &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "UnknownVendor",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "get meta route")
	assert.Empty(t, cache.GetAll(), "a failed scrape must not write to the cache")
}

func TestScrape_MetadataFetchFails(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	mux := http.NewServeMux()

	// Collection lists the PDU but fetching the PDU root returns 403.
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Members":[{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/1"}]}`)
	})

	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	})

	server := httptest.NewTLSServer(mux)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	_, err := s.Scrape(context.Background(), &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no metadata fetched")
	assert.Empty(t, cache.GetAll(), "a failed scrape must not write to the cache")
}

func TestScrape_TwoPDUsProduceDistinctMetrics(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	mux := http.NewServeMux()

	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w,
			`{"Members":[{"@odata.id":%q},{"@odata.id":%q}]}`,
			"/redfish/v1/PowerEquipment/RackPDUs/1",
			"/redfish/v1/PowerEquipment/RackPDUs/2",
		)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Manufacturer":"Panduit","Name":"PDU-A","SerialNumber":"SN001"}`)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/2", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Manufacturer":"Panduit","Name":"PDU-B","SerialNumber":"SN002"}`)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1/Metrics", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics","PowerWatts":{"Reading":1234.5}}`)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/2/Metrics", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/2/Metrics","PowerWatts":{"Reading":567.8}}`)
	})

	server := httptest.NewTLSServer(mux)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	statusCode, err := s.Scrape(context.Background(), &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	})

	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, statusCode)

	metrics := cache.GetAll()
	require.Len(t, metrics, 2, "expected one metric per PDU")

	// Verify the two metrics carry distinct resolved route labels (per-PDU isolation).
	routes := make(map[string]bool, 2)
	for _, m := range metrics {
		routes[m.Read().Labels["route"]] = true
	}

	assert.Equal(t, map[string]bool{
		"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics": true,
		"/redfish/v1/PowerEquipment/RackPDUs/2/Metrics": true,
	}, routes)
}

func TestScrape_MetricLabels(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	_, err := s.Scrape(context.Background(), &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	})
	require.NoError(t, err)

	metrics := cache.GetAll()
	require.Len(t, metrics, 1)

	var rm metric.ReadMetric
	for _, m := range metrics {
		rm = m.Read()
	}

	assert.Equal(t, "power_watts", rm.Key)
	assert.InEpsilon(t, 1234.5, rm.Value, 1e-9)

	// Origin labels — injected by injectOriginLabels, route overwritten by rule.Apply.
	assert.Equal(t, "redfish", rm.Labels["protocol"])
	assert.Equal(t, "Panduit", rm.Labels["manufacturer"])
	assert.Equal(t, "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics", rm.Labels["route"])

	// Content labels — resolved from the JSON document by the rule.
	assert.Equal(t, "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics", rm.Labels["uri"])

	// Device labels — merged from the PDU metadata document.
	assert.Equal(t, "PDU-1", rm.Labels["deviceName"])
	assert.Equal(t, "SN001", rm.Labels["serialNumber"])
	assert.Equal(t, server.Listener.Addr().String(), rm.Labels["deviceIP"])
}

func TestScrape_SecondScrapeNoDuplicates(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	job := &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	}

	_, err := s.Scrape(context.Background(), job)
	require.NoError(t, err)
	assert.Len(t, cache.GetAll(), 1, "first scrape must create exactly one metric")

	_, err = s.Scrape(context.Background(), job)
	require.NoError(t, err)
	assert.Len(t, cache.GetAll(), 1, "second scrape must not create a duplicate")
}

func TestScrape_DataFetchFails_OtherPDUSucceeds(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	mux := http.NewServeMux()

	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"Members":[{"@odata.id":%q},{"@odata.id":%q}]}`,
			"/redfish/v1/PowerEquipment/RackPDUs/1",
			"/redfish/v1/PowerEquipment/RackPDUs/2",
		)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Manufacturer":"Panduit","Name":"PDU-A","SerialNumber":"SN001"}`)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/2", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Manufacturer":"Panduit","Name":"PDU-B","SerialNumber":"SN002"}`)
	})
	// PDU-1 Metrics returns 503 — scraper must skip and continue.
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1/Metrics", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/2/Metrics", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/2/Metrics","PowerWatts":{"Reading":567.8}}`)
	})

	server := httptest.NewTLSServer(mux)
	defer server.Close()

	cache := resetSingletonCache(t)
	s := New(log.NewMockLogger(), 5*time.Second)

	statusCode, err := s.Scrape(context.Background(), &manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	})

	// A partial data failure must not fail the whole scrape.
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, statusCode)

	metrics := cache.GetAll()
	require.Len(t, metrics, 1, "only the healthy PDU should produce a metric")

	for _, m := range metrics {
		assert.Equal(t, "/redfish/v1/PowerEquipment/RackPDUs/2/Metrics", m.Read().Labels["route"])
	}
}

func TestScrape_WithCache(t *testing.T) {
	// Not parallel: redfish.Update writes to package-level state and the
	// singleton cache is shared.
	require.NoError(t, redfish.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	tests := []struct {
		name          string
		cache         metric.Cache
		wantSingleton int
		wantIsolated  int
	}{
		{
			name:          "default writes into the singleton cache",
			wantSingleton: 1,
		},
		{
			name:         "WithCache writes into the given cache only",
			cache:        metric.NewCache(),
			wantIsolated: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			singleton := resetSingletonCache(t)

			var opts []Option
			if tc.cache != nil {
				opts = append(opts, WithCache(tc.cache))
			}

			s := New(log.NewMockLogger(), 5*time.Second, opts...)

			_, err := s.Scrape(context.Background(), &manager.ScrapeJob{
				IP:           server.Listener.Addr().String(),
				Username:     "admin",
				Password:     "password",
				Protocol:     metric.Redfish,
				Manufacturer: "Panduit",
			})
			require.NoError(t, err)

			assert.Len(t, singleton.GetAll(), tc.wantSingleton)

			if tc.cache != nil {
				assert.Len(t, tc.cache.GetAll(), tc.wantIsolated)
			}
		})
	}
}

func TestScrape_NilJob(t *testing.T) {
	t.Parallel()

	_, err := New(log.NewMockLogger(), time.Second).Scrape(context.Background(), nil)
	require.Error(t, err)
}

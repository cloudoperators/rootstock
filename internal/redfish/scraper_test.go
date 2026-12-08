// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/filters"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// mockClient implements Client using a fixed map of canned responses.
type mockClient struct {
	responses map[string]json.RawMessage
	errors    map[string]error
}

func (m *mockClient) Get(_ context.Context, path string, result any) error {
	if err, ok := m.errors[path]; ok {
		return err
	}

	raw, ok := m.responses[path]
	if !ok {
		return fmt.Errorf("unexpected GET %q", path)
	}

	return json.Unmarshal(raw, result)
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
			name: "empty document returns nil",
			doc:  map[string]any{},
			want: nil,
		},
		{
			name: "array without @odata.id objects returns nil",
			doc: map[string]any{
				"Tags": []any{"foo", "bar"},
			},
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, extractMemberURLs(tc.doc))
		})
	}
}

// TestExtractMemberURLs_MultipleVendorKeys verifies that the fallback scan
// collects URLs from every matching array field, not just the first one found.
func TestExtractMemberURLs_MultipleVendorKeys(t *testing.T) {
	t.Parallel()

	doc := map[string]any{
		"Branches": []any{
			map[string]any{"@odata.id": "/Branches/A"},
		},
		"Outlets": []any{
			map[string]any{"@odata.id": "/Outlets/1"},
		},
	}

	got := extractMemberURLs(doc)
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
		name    string
		pattern string
		client  *mockClient
		want    []string
		wantErr bool
	}{
		{
			name:    "no wildcard returns pattern unchanged",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
			client:  &mockClient{},
			want:    []string{"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics"},
		},
		{
			name:    "single wildcard expands to all collection members",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics",
			client: &mockClient{
				responses: map[string]json.RawMessage{
					"/redfish/v1/PowerEquipment/RackPDUs": mustJSON(map[string]any{
						"Members": []any{
							map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/1"},
							map[string]any{"@odata.id": "/redfish/v1/PowerEquipment/RackPDUs/2"},
						},
					}),
				},
			},
			want: []string{
				"/redfish/v1/PowerEquipment/RackPDUs/1/Metrics",
				"/redfish/v1/PowerEquipment/RackPDUs/2/Metrics",
			},
		},
		{
			name:    "nested wildcards expand recursively",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Branches/#",
			client: &mockClient{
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
			},
			want: []string{
				"/redfish/v1/PowerEquipment/RackPDUs/1/Branches/A",
				"/redfish/v1/PowerEquipment/RackPDUs/1/Branches/B",
			},
		},
		{
			name:    "collection fetch error bubbles up",
			pattern: "/redfish/v1/PowerEquipment/RackPDUs/#/Metrics",
			client: &mockClient{
				errors: map[string]error{
					"/redfish/v1/PowerEquipment/RackPDUs": errors.New("connection refused"),
				},
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := resolvePattern(
				context.Background(),
				tc.client,
				log.NewMockLogger(),
				tc.pattern, make(map[string]map[string]any),
			)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// --- NewScraper (end-to-end) ---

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

// newScraperTestServer returns a TLS [httptest.Server] serving the minimum set of
// Redfish endpoints the scraper will call. TLS is required because NewScraper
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

func TestNewScraper_Success(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	statusCode, err := scraperFn(context.Background(), manager.ScrapeJob{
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

func TestNewScraper_UnknownManufacturer(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	_, err := scraperFn(context.Background(), manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "UnknownVendor",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "get meta route")
}

func TestNewScraper_MetadataFetchFails(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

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

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	_, err := scraperFn(context.Background(), manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no metadata fetched")
}

func TestNewScraper_TwoPDUsProduceDistinctMetrics(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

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

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	statusCode, err := scraperFn(context.Background(), manager.ScrapeJob{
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

func TestNewScraper_MetricLabels(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	_, err := scraperFn(context.Background(), manager.ScrapeJob{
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

func TestNewScraper_SecondScrapeNoDuplicates(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

	server := newScraperTestServer(t)
	defer server.Close()

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	job := manager.ScrapeJob{
		IP:           server.Listener.Addr().String(),
		Username:     "admin",
		Password:     "password",
		Protocol:     "redfish",
		Manufacturer: "Panduit",
	}

	_, err := scraperFn(context.Background(), job)
	require.NoError(t, err)
	assert.Len(t, cache.GetAll(), 1, "first scrape must create exactly one metric")

	_, err = scraperFn(context.Background(), job)
	require.NoError(t, err)
	assert.Len(t, cache.GetAll(), 1, "second scrape must not create a duplicate")
}

func TestNewScraper_DataFetchFails_OtherPDUSucceeds(t *testing.T) {
	// Not parallel: filters.Update writes to package-level state.
	require.NoError(t, filters.Update([]byte(scraperFilterContent)))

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

	cache := metric.NewCache()
	scraperFn := NewScraper(log.NewMockLogger(), 5*time.Second, cache)

	statusCode, err := scraperFn(context.Background(), manager.ScrapeJob{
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

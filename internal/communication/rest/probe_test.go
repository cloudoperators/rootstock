// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

var (
	testOlder = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	testNewer = time.Date(2026, 12, 18, 10, 5, 0, 0, time.UTC)
)

func newTestMetric(key, pduID string, value float64, timestamp time.Time) metric.Metric {
	return metric.New(key, map[string]string{"pdu_id": pduID}, value, metric.Gauge, "help of "+key, &timestamp, nil)
}

func TestProbeHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query string
		// cached is upserted into the cache before the request.
		cached         []metric.Metric
		wantStatus     int
		wantBody       string
		wantBodySubstr string
	}{
		{
			name:       "empty cache returns no metrics",
			wantStatus: http.StatusOK,
			wantBody:   "",
		},
		{
			name: "returns the whole cache without parameters",
			cached: []metric.Metric{
				newTestMetric("power_watts", "1", 10, testOlder),
				newTestMetric("power_watts", "2", 20, testNewer),
				newTestMetric("frequency_hz", "1", 50, testNewer),
			},
			wantStatus: http.StatusOK,
			wantBody: `# HELP frequency_hz help of frequency_hz
# TYPE frequency_hz gauge
frequency_hz{pdu_id="1"} 50 1797588300000
# HELP power_watts help of power_watts
# TYPE power_watts gauge
power_watts{pdu_id="1"} 10 1797588000000
power_watts{pdu_id="2"} 20 1797588300000
`,
		},
		{
			name:  "from drops metrics older than the timestamp",
			query: "?from=2026-12-18T10:01:00Z",
			cached: []metric.Metric{
				newTestMetric("power_watts", "1", 10, testOlder),
				newTestMetric("power_watts", "2", 20, testNewer),
			},
			wantStatus: http.StatusOK,
			wantBody: `# HELP power_watts help of power_watts
# TYPE power_watts gauge
power_watts{pdu_id="2"} 20 1797588300000
`,
		},
		{
			name:  "from keeps metrics at exactly the timestamp",
			query: "?from=2026-12-18T10:00:00Z",
			cached: []metric.Metric{
				newTestMetric("power_watts", "1", 10, testOlder),
			},
			wantStatus: http.StatusOK,
			wantBody: `# HELP power_watts help of power_watts
# TYPE power_watts gauge
power_watts{pdu_id="1"} 10 1797588000000
`,
		},
		{
			name:  "from after every metric returns no metrics",
			query: "?from=2027-01-01T00:00:00Z",
			cached: []metric.Metric{
				newTestMetric("power_watts", "1", 10, testNewer),
			},
			wantStatus: http.StatusOK,
			wantBody:   "",
		},
		{
			name:           "non RFC3339 from is rejected",
			query:          "?from=1797588000",
			wantStatus:     http.StatusBadRequest,
			wantBodySubstr: "from parameter must be an RFC3339 timestamp",
		},
		{
			name: "unknown parameters are ignored",
			// Old probe parameters must not break existing scrape configs.
			query: "?target=http://pdu&labels=1",
			cached: []metric.Metric{
				newTestMetric("power_watts", "1", 10, testOlder),
			},
			wantStatus: http.StatusOK,
			wantBody: `# HELP power_watts help of power_watts
# TYPE power_watts gauge
power_watts{pdu_id="1"} 10 1797588000000
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cache := metric.NewCache()
			for _, m := range tt.cached {
				cache.Upsert(m)
			}

			s, ok := New(0, log.NewMockLogger(), cache, time.Second, "").(*server)
			require.True(t, ok)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, probeEndpoint+tt.query, http.NoBody)
			rec := httptest.NewRecorder()

			s.server.Handler.ServeHTTP(rec, req)

			require.Equal(t, tt.wantStatus, rec.Code)

			if tt.wantBodySubstr != "" {
				assert.Contains(t, rec.Body.String(), tt.wantBodySubstr)

				return
			}

			assert.Equal(t, tt.wantBody, rec.Body.String())
		})
	}
}

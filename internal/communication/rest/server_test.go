// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/pkg/log"
)

const snmpExporterUnreachable = "http://127.0.0.1:1"

// discardLogger keeps the test independent of pkg/log implementations.
type discardLogger struct{ log.MinInterface }

func (discardLogger) Info(string, ...any)  {}
func (discardLogger) Error(string, ...any) {}
func (discardLogger) Warn(string, ...any)  {}
func (discardLogger) Debug(string, ...any) {}

func TestRouter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		path            string
		credentials     map[string]PDUCredentials
		snmpExporter    http.HandlerFunc
		snmpExporterURL string
		wantStatus      int
		wantBody        string
		wantContentType string
	}{
		{
			name:       "ready returns ok",
			path:       readyEndpoint,
			wantStatus: http.StatusOK,
		},
		{
			name:       "healthz returns ok",
			path:       healthEndpoint,
			wantStatus: http.StatusOK,
		},
		{
			name:       "probe without target is rejected",
			path:       probeEndpoint,
			wantStatus: http.StatusBadRequest,
			wantBody:   "target parameter is required",
		},
		{
			name:       "redfish probe without pdu id is rejected",
			path:       probeEndpoint + "?target=https://pdu1",
			wantStatus: http.StatusBadRequest,
			wantBody:   "labels parameter is required",
		},
		{
			name:        "redfish probe for unknown pdu is rejected",
			path:        probeEndpoint + "?target=https://pdu1&labels=pdu2",
			credentials: map[string]PDUCredentials{"pdu1": {Username: "u", Password: "p"}},
			wantStatus:  http.StatusBadRequest,
			wantBody:    `no credentials configured for PDU "pdu2"`,
		},
		{
			name:        "redfish probe with invalid target is rejected",
			path:        probeEndpoint + "?target=%3A%2F%2Fbad&labels=pdu1",
			credentials: map[string]PDUCredentials{"pdu1": {Username: "u", Password: "p"}},
			wantStatus:  http.StatusBadRequest,
			wantBody:    "invalid target URL",
		},
		{
			name:       "snmp probe without exporter url is unavailable",
			path:       probeEndpoint + "?target=10.0.0.1&module=if_mib",
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "SNMP exporter URL not configured",
		},
		{
			name:            "snmp probe with unreachable exporter is bad gateway",
			path:            probeEndpoint + "?target=10.0.0.1&module=if_mib",
			snmpExporterURL: snmpExporterUnreachable,
			wantStatus:      http.StatusBadGateway,
			wantBody:        "SNMP exporter request failed",
		},
		{
			name: "snmp probe proxies exporter response",
			path: probeEndpoint + "?target=10.0.0.1&module=if_mib",
			snmpExporter: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				w.WriteHeader(http.StatusTeapot)
				_, _ = io.WriteString(w, r.URL.Path+"?"+r.URL.RawQuery)
			},
			wantStatus:      http.StatusTeapot,
			wantBody:        "/snmp?target=10.0.0.1&module=if_mib",
			wantContentType: "text/plain; version=0.0.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			snmpExporterURL := tt.snmpExporterURL
			if tt.snmpExporter != nil {
				exporter := httptest.NewServer(tt.snmpExporter)
				t.Cleanup(exporter.Close)

				snmpExporterURL = exporter.URL
			}

			s, ok := New(0, discardLogger{}, tt.credentials, time.Second, snmpExporterURL).(*server)
			require.True(t, ok)

			rec := httptest.NewRecorder()
			s.server.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil))

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.wantBody)

			if tt.wantContentType != "" {
				assert.Equal(t, tt.wantContentType, rec.Header().Get("Content-Type"))
			}
		})
	}
}

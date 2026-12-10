// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

const probeFilterContent = `filters:
  redfish:
    Panduit:
      metadata: /redfish/v1/PowerEquipment/RackPDUs/#
      rules:
        /redfish/v1/PowerEquipment/RackPDUs/#/Metrics:
          - key: power_watts
            value: .PowerWatts.Reading
            type: gauge
            help: "Total PDU power consumption in watts"
`

// newFakePDU returns a TLS server serving a single Panduit PDU.
func newFakePDU(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Members":[{"@odata.id":"/redfish/v1/PowerEquipment/RackPDUs/1"}]}`)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"Manufacturer":"Panduit","Name":"PDU-1","SerialNumber":"SN001"}`)
	})
	mux.HandleFunc("/redfish/v1/PowerEquipment/RackPDUs/1/Metrics", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"PowerWatts":{"Reading":1234.5}}`)
	})

	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)

	return server
}

func TestProbeHandler(t *testing.T) {
	// Parallel is safe: no other test in this package touches the
	// package-level filter state.
	t.Parallel()

	require.NoError(t, redfish.Update([]byte(probeFilterContent)))

	pdu := newFakePDU(t)
	host := pdu.Listener.Addr().String()

	tests := []struct {
		name         string
		query        url.Values
		credentials  map[string]PDUCredentials
		wantStatus   int
		wantContains []string
	}{
		{
			name:         "scrapes target and renders its metrics",
			query:        url.Values{"target": {host}, "labels": {"pdu1"}, "manufacturer": {"Panduit"}},
			credentials:  map[string]PDUCredentials{"pdu1": {Username: "u", Password: "p"}},
			wantStatus:   http.StatusOK,
			wantContains: []string{"power_watts{", `deviceName="PDU-1"`, "1234.5"},
		},
		{
			name:         "accepts an https target URL",
			query:        url.Values{"target": {"https://" + host}, "labels": {"pdu1"}, "manufacturer": {"Panduit"}},
			credentials:  map[string]PDUCredentials{"pdu1": {Username: "u", Password: "p"}},
			wantStatus:   http.StatusOK,
			wantContains: []string{"power_watts{"},
		},
		{
			name:         "missing target is rejected",
			query:        url.Values{"labels": {"pdu1"}, "manufacturer": {"Panduit"}},
			wantStatus:   http.StatusBadRequest,
			wantContains: []string{"target parameter is required"},
		},
		{
			name:         "missing PDU ID is rejected",
			query:        url.Values{"target": {host}, "manufacturer": {"Panduit"}},
			wantStatus:   http.StatusBadRequest,
			wantContains: []string{"labels parameter is required"},
		},
		{
			name:         "missing manufacturer is rejected",
			query:        url.Values{"target": {host}, "labels": {"pdu1"}},
			wantStatus:   http.StatusBadRequest,
			wantContains: []string{"manufacturer parameter is required"},
		},
		{
			name:         "http target is rejected",
			query:        url.Values{"target": {"http://" + host}, "labels": {"pdu1"}, "manufacturer": {"Panduit"}},
			wantStatus:   http.StatusBadRequest,
			wantContains: []string{"only https is supported"},
		},
		{
			name:         "unknown PDU ID is rejected",
			query:        url.Values{"target": {host}, "labels": {"pdu9"}, "manufacturer": {"Panduit"}},
			credentials:  map[string]PDUCredentials{"pdu1": {Username: "u", Password: "p"}},
			wantStatus:   http.StatusBadRequest,
			wantContains: []string{`no credentials configured for PDU "pdu9"`},
		},
		{
			name:         "failed scrape returns bad gateway",
			query:        url.Values{"target": {host}, "labels": {"pdu1"}, "manufacturer": {"Unknown"}},
			credentials:  map[string]PDUCredentials{"pdu1": {Username: "u", Password: "p"}},
			wantStatus:   http.StatusBadGateway,
			wantContains: []string{"probe of", "get meta route"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, ok := New(0, log.NewMockLogger(), 5*time.Second).(*server)
			require.True(t, ok)
			s.SetCredentials(tc.credentials)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, probeEndpoint+"?"+tc.query.Encode(), http.NoBody)
			rec := httptest.NewRecorder()

			s.server.Handler.ServeHTTP(rec, req)

			body, err := io.ReadAll(rec.Body)
			require.NoError(t, err)

			assert.Equal(t, tc.wantStatus, rec.Code, string(body))

			if tc.wantStatus == http.StatusOK {
				assert.Equal(t, "text/plain; charset=utf-8", rec.Header().Get("Content-Type"))
			}

			for _, want := range tc.wantContains {
				assert.Contains(t, string(body), want)
			}
		})
	}

	// Probes collect into a request-local cache and must never write into
	// the process-wide singleton.
	t.Cleanup(func() {
		assert.Empty(t, metric.GetCache().GetAll())
	})
}

func TestParseTargetHost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		target  string
		want    string
		wantErr bool
	}{
		{name: "bare host", target: "pdu.example.com", want: "pdu.example.com"},
		{name: "bare host with port", target: "10.0.0.1:8443", want: "10.0.0.1:8443"},
		{name: "https URL", target: "https://10.0.0.1", want: "10.0.0.1"},
		{name: "https URL with trailing slash", target: "https://10.0.0.1:8443/", want: "10.0.0.1:8443"},
		{name: "http URL", target: "http://10.0.0.1", wantErr: true},
		{name: "URL with path", target: "https://10.0.0.1/redfish/v1", wantErr: true},
		{name: "URL with query", target: "https://10.0.0.1?x=1", wantErr: true},
		{name: "URL with user info", target: "https://user@10.0.0.1", wantErr: true},
		{name: "missing host", target: "https://", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseTargetHost(tc.target)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

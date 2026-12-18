// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/pkg/log"
)

func TestGetMetrics(t *testing.T) {
	tests := []struct {
		name string
		// handler stubs the upstream SNMP exporter response.
		handler http.HandlerFunc
		// closeServer tears the server down before the request to force a transport error.
		closeServer bool
		want        []byte
		wantErr     bool
	}{
		{
			name: "returns decoded body on 200",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				// GetMetrics json-decodes the body into a []byte, so the body
				// must be a JSON-encoded (base64) string of the raw bytes.
				_, _ = w.Write([]byte(`"aGVsbG8="`)) // base64 of "hello"
			},
			want:    []byte("hello"),
			wantErr: false,
		},
		{
			name: "errors on non-200 status",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantErr: true,
		},
		{
			name: "errors on non-json body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("not json"))
			},
			wantErr: true,
		},
		{
			name: "errors on transport failure",
			handler: func(_ http.ResponseWriter, _ *http.Request) {
			},
			closeServer: true,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.handler)

			baseURL, err := url.Parse(server.URL)
			require.NoError(t, err)

			if tt.closeServer {
				server.Close()
			} else {
				defer server.Close()
			}

			client := NewClient(baseURL, log.Default())

			got, err := client.GetMetrics(context.Background(), "/snmp?target=1.2.3.4&module=panduit")

			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGetMetricsCancelledContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	baseURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := NewClient(baseURL, log.Default())

	got, err := client.GetMetrics(ctx, "/snmp")

	require.Error(t, err)
	assert.Nil(t, got)
}

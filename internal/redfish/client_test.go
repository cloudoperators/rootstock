// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/redfish"
	"github.com/cloudoperators/rootstock/pkg/log"
)

func setupTestServer(t *testing.T, handlers map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	for path, handler := range handlers {
		mux.HandleFunc(path, handler)
	}

	return httptest.NewServer(mux)
}

func newTestClient(t *testing.T, serverURL string) redfish.Client {
	t.Helper()

	base, err := url.Parse(serverURL)
	require.NoError(t, err)

	return redfish.NewClient(base, log.NewMockLogger(), "testuser", "testpass", 5*time.Second)
}

func TestNewClient(t *testing.T) {
	t.Parallel()

	base, err := url.Parse("https://pdu.example.com")
	require.NoError(t, err)

	client := redfish.NewClient(base, log.NewMockLogger(), "user", "pass", 10*time.Second)
	assert.NotNil(t, client)
}

func TestGet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		responseStatus int
		responseBody   string
		wantErr        bool
		checkAuth      bool
	}{
		{
			name:           "decodes JSON response and sends basic auth",
			responseStatus: http.StatusOK,
			responseBody:   `{"Name":"PDU-1"}`,
			checkAuth:      true,
		},
		{
			name:           "returns error on non-200",
			responseStatus: http.StatusUnauthorized,
			responseBody:   ``,
			wantErr:        true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var gotUser, gotPass string

			server := setupTestServer(t, map[string]http.HandlerFunc{
				"/redfish/v1/test": func(w http.ResponseWriter, r *http.Request) {
					gotUser, gotPass, _ = r.BasicAuth()
					w.WriteHeader(tc.responseStatus)
					_, _ = w.Write([]byte(tc.responseBody))
				},
			})
			defer server.Close()

			client := newTestClient(t, server.URL)
			var result map[string]any
			err := client.Get(context.Background(), "/redfish/v1/test", &result)

			if tc.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, "PDU-1", result["Name"])

			if tc.checkAuth {
				assert.Equal(t, "testuser", gotUser)
				assert.Equal(t, "testpass", gotPass)
			}
		})
	}
}

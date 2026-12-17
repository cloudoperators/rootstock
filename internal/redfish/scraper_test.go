// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/manager"
)

func TestScrapeInvalidAddress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		address   string
		wantCount int
		wantErr   string
	}{
		{
			name:      "invalid URL escape",
			address:   "http://pdu/%zz",
			wantCount: 1,
			wantErr:   "couldn't parse target address",
		},
		{
			name:      "invalid host",
			address:   "http://bad host",
			wantCount: 1,
			wantErr:   "couldn't parse target address",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			scraper := NewScraper(WithHTTPClient(nil))
			count, err := scraper(t.Context(), &manager.ScrapeJob{IP: tt.address})

			require.ErrorContains(t, err, tt.wantErr)
			assert.Equal(t, tt.wantCount, count)
		})
	}
}

func TestFetchJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		statusCode   int
		responseBody string
		bodyErr      error
		transportErr error
		wantRaw      json.RawMessage
		wantErr      string
		wantCause    error
		wantClosed   bool
	}{
		{
			name:         "valid JSON",
			statusCode:   http.StatusOK,
			responseBody: `{"PowerWatts":100}`,
			wantRaw:      json.RawMessage(`{"PowerWatts":100}`),
			wantClosed:   true,
		},
		{
			name:         "invalid JSON",
			statusCode:   http.StatusOK,
			responseBody: "invalid",
			wantErr:      "couldn't decode response",
			wantClosed:   true,
		},
		{
			name:       "empty body",
			statusCode: http.StatusOK,
			wantErr:    "couldn't decode response",
			wantCause:  io.EOF,
			wantClosed: true,
		},
		{
			name:       "body read failure while decoding",
			statusCode: http.StatusOK,
			bodyErr:    io.ErrUnexpectedEOF,
			wantErr:    "couldn't decode response",
			wantCause:  io.ErrUnexpectedEOF,
			wantClosed: true,
		},
		{
			name:         "body read failure while draining",
			statusCode:   http.StatusOK,
			responseBody: `{"PowerWatts":100}`,
			bodyErr:      io.ErrUnexpectedEOF,
			wantErr:      "couldn't drain response",
			wantCause:    io.ErrUnexpectedEOF,
			wantClosed:   true,
		},
		{
			name:       "unsuccessful HTTP status",
			statusCode: http.StatusInternalServerError,
			wantErr:    "returned HTTP 500",
			wantClosed: true,
		},
		{
			name:         "transport failure",
			transportErr: io.ErrUnexpectedEOF,
			wantErr:      "couldn't send request",
			wantCause:    io.ErrUnexpectedEOF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			baseURL, err := url.Parse("http://pdu")
			require.NoError(t, err)

			var reader io.Reader = strings.NewReader(tt.responseBody)
			if tt.bodyErr != nil {
				reader = io.MultiReader(reader, iotest.ErrReader(tt.bodyErr))
			}

			body := &scraperTestBody{Reader: reader}
			client := &http.Client{
				Transport: scraperTestTransport(func(req *http.Request) (*http.Response, error) {
					assert.Equal(t, http.MethodGet, req.Method)
					assert.Equal(t, "/metrics", req.URL.Path)

					if tt.transportErr != nil {
						return nil, tt.transportErr
					}

					return &http.Response{StatusCode: tt.statusCode, Body: body, Request: req}, nil
				}),
			}

			raw, err := fetchJSON(t.Context(), client, baseURL, "/metrics")

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}

			if tt.wantCause != nil {
				require.ErrorIs(t, err, tt.wantCause)
			}

			assert.Equal(t, tt.wantRaw, raw)
			assert.Equal(t, tt.wantClosed, body.closed)
		})
	}
}

type scraperTestTransport func(*http.Request) (*http.Response, error)

func (f scraperTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type scraperTestBody struct {
	io.Reader

	closed bool
}

func (b *scraperTestBody) Close() error {
	b.closed = true
	return nil
}

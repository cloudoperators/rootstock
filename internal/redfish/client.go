// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/cloudoperators/rootstock/pkg/log"
)

// Client is the interface the scraper uses to fetch JSON from a PDU.
type Client interface {
	// invokes the "http.Get" method and parses the response into the provided result
	Get(ctx context.Context, urlPath string, result any) error
}

type ClientImpl struct {
	baseURL    *url.URL
	httpClient *http.Client
	username   string
	password   string
	logger     log.MinInterface
}

// NewClient returns a Client that authenticates every request with HTTP Basic
// Auth. TLS certificate verification is skipped because PDUs ship with
// self-signed certificates.
func NewClient(baseURL *url.URL, logger log.MinInterface, username, password string, timeout time.Duration) Client {
	if logger == nil {
		logger = log.Default()
	}

	return &ClientImpl{
		baseURL:  baseURL,
		username: username,
		password: password,
		logger:   logger,
		httpClient: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // G402: self-signed PDU certs
			},
		},
	}
}

// Get fetches urlPath from the PDU and JSON-decodes the response body into result.
func (c *ClientImpl) Get(ctx context.Context, urlPath string, result any) error {
	fullURL := c.baseURL.ResolveReference(&url.URL{Path: urlPath})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL.String(), http.NoBody)
	if err != nil {
		return err
	}

	req.SetBasicAuth(c.username, c.password)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", urlPath, err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			c.logger.Warn("failed to close response body", log.KeyError, err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: unexpected status %d", urlPath, resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return fmt.Errorf("decode GET %s: %w", urlPath, err)
	}

	return nil
}

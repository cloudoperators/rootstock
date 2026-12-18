// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"crypto/tls"
	"net/http"
	"time"

	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// idleConnTimeout bounds how long idle keep-alive connections are pooled, so
// that short-lived scrapers (e.g. one per probe request) release them.
const idleConnTimeout = 90 * time.Second

// Scraper scrapes a single device described by a [manager.ScrapeJob].
type Scraper interface {
	// Scrape fetches the per-PDU metadata, expands every route pattern, and
	// upserts the resulting metrics into the scraper's metric cache (the
	// metric cache singleton unless configured via [WithCache]). It returns
	// the resulting HTTP status code of the scrape.
	Scrape(ctx context.Context, job *manager.ScrapeJob) (int, error)
}

// Option configures a [Scraper] created by [New].
type Option func(*scraper)

// WithHTTPClient overrides the HTTP client used to reach the targets.
func WithHTTPClient(client *http.Client) Option {
	return func(s *scraper) { s.httpClient = client }
}

// WithCache makes the scraper upsert its metrics into c instead of the
// process-wide [metric.GetCache] singleton. This is used to collect the result
// of a single on-demand probe in isolation. A nil c is ignored.
func WithCache(c metric.Cache) Option {
	return func(s *scraper) {
		if c != nil {
			s.metrics = c
		}
	}
}

// New returns a [Scraper] that uses logger for diagnostics and timeout for
// every HTTP request sent to a device. Requests authenticate with HTTP Basic
// Auth. TLS certificate verification is skipped because PDUs ship with
// self-signed certificates.
func New(logger log.MinInterface, timeout time.Duration, opts ...Option) Scraper {
	if logger == nil {
		logger = log.Default()
	}

	s := &scraper{
		logger:  logger,
		timeout: timeout,
		metrics: metric.GetCache(),
		httpClient: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // G402: self-signed PDU certs
				IdleConnTimeout: idleConnTimeout,
			},
		},
	}

	for _, opt := range opts {
		opt(s)
	}

	return s
}

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
)

// Option customizes a scraper created by NewScraper.
type Option func(*scraperConfig)

type scraperConfig struct {
	client *http.Client
}

// WithHTTPClient overrides the HTTP client used to reach the targets.
func WithHTTPClient(client *http.Client) Option {
	return func(c *scraperConfig) { c.client = client }
}

// optionally set the http client used.
// default is using a TCP stack.
// reason: performance tests override it with an in-memory client-server pattern to avoid TCP overhead.
func NewScraper(opts ...Option) func(context.Context, *manager.ScrapeJob) (int, error) {
	cfg := scraperConfig{client: http.DefaultClient}
	for _, opt := range opts {
		opt(&cfg)
	}

	return func(ctx context.Context, sj *manager.ScrapeJob) (int, error) {
		return scrape(ctx, sj, cfg.client)
	}
}

// scrape is the minimal scraper used by performance tests.
// The production implementation is maintained on another branch.
func scrape(ctx context.Context, sj *manager.ScrapeJob, client *http.Client) (int, error) {
	c := metric.CACHE

	address := sj.IP

	baseURL, err := url.Parse(address)
	if err != nil {
		return 1, fmt.Errorf("couldn't parse target address %q: %w", address, err)
	}

	sjProtocol := sj.Protocol

	routes, err := redfish.GetRoutes(sjProtocol, sj.Manufacturer)
	if err != nil {
		return 1, fmt.Errorf("couldn't get routes from filters: %w", err)
	}

	// for each route in the scrape job
	for _, r := range routes {
		meta, err := fetchOneMeta(ctx, client, baseURL, sjProtocol, sj.Manufacturer)
		if err != nil {
			return 1, fmt.Errorf("couldn't fetch metadata: %w", err)
		}

		rules, err := redfish.GetRulesByRoute(sjProtocol, sj.Manufacturer, r)
		if err != nil {
			return 1, fmt.Errorf("couldn't get rule from route: %w", err)
		}

		// for each rule of each route in the scrape job
		for _, rule := range rules {
			jsonResult, err := fetchJSON(ctx, client, baseURL, r)
			if err != nil {
				return 1, fmt.Errorf("couldn't fetch metrics from %q: %w", r, err)
			}

			// apply rule, construct metric
			now := time.Now()

			result, err := rule.Apply(jsonResult, r, &now, meta)
			if err != nil {
				return 1, fmt.Errorf("couldn't apply rule %q for route %q: %w", rule.Key, r, err)
			}

			c.Upsert(result)
		}
	}

	return 0, nil
}

// fetchOneMeta retrieves metadata for the minimal performance-test scraper.
func fetchOneMeta(
	ctx context.Context,
	client *http.Client,
	baseURL *url.URL,
	protocol metric.Protocol,
	manufacturer string,
) (metric.Metadata, error) {
	metaRoute, err := redfish.GetMetaRoute(protocol, manufacturer)
	if err != nil {
		return nil, fmt.Errorf("get metadata route: %w", err)
	}

	jsonResult, err := fetchJSON(ctx, client, baseURL, metaRoute)
	if err != nil {
		return nil, fmt.Errorf("fetch metadata from %q: %w", metaRoute, err)
	}

	meta, err := metric.NewMeta(jsonResult, baseURL.Host, protocol)
	if err != nil {
		return nil, fmt.Errorf("decode metadata: %w", err)
	}

	return meta, nil
}

// fetchJSON retrieves a JSON response and drains its body for connection reuse.
func fetchJSON(
	ctx context.Context,
	client *http.Client,
	baseURL *url.URL,
	route string,
) (raw json.RawMessage, err error) {
	// build request
	requestURL := baseURL.JoinPath(route).String()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("couldn't build request %q: %w", requestURL, err)
	}

	// send request
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't send request %q: %w", requestURL, err)
	}
	defer res.Body.Close()

	// should return 2XX
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("request %q returned HTTP %d", requestURL, res.StatusCode)
	}

	// return raw json
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("couldn't decode response from %q: %w", requestURL, err)
	}

	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		return nil, fmt.Errorf("couldn't drain response from %q: %w", requestURL, err)
	}

	return raw, nil
}

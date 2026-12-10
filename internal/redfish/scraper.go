// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// scraper implements [Scraper]. The device-specific fields (ip, username,
// password, baseURL, cache) are populated per call from the [manager.ScrapeJob].
type scraper struct {
	logger   log.MinInterface
	ip       string
	username string
	password string
	timeout  time.Duration

	// metrics receives every metric produced by a scrape.
	metrics metric.Cache

	// baseURL is the device root derived from ip.
	baseURL *url.URL
	// httpClient is shared by all scrapes; [http.Client] is safe for
	// concurrent use and reusing it lets connections be pooled.
	httpClient *http.Client

	// cache stores the raw response body for each fetched URL path so that
	// repeated gets within a single scrape (e.g. the metadata wildcard and
	// data routes that share the same collection prefix) are served without
	// re-fetching.
	cacheLock sync.RWMutex
	cache     map[string][]byte
}

// Scrape implements [Scraper]. The same Scraper is shared across concurrent
// scrapes, so the device-specific state lives on a per-call scraper rather
// than on shared state.
func (s *scraper) Scrape(ctx context.Context, job *manager.ScrapeJob) (int, error) {
	if job == nil {
		return 0, errors.New("scrape job must not be nil")
	}

	device, err := s.forDevice(job.IP, job.Username, job.Password)
	if err != nil {
		return 0, err
	}

	return device.scrape(ctx, job.Manufacturer)
}

// forDevice returns a new scraper bound to a single device. It shares the
// logger, timeout, metric cache and HTTP client of s but has its own response
// cache.
func (s *scraper) forDevice(ip, username, password string) (*scraper, error) {
	baseURL, err := url.Parse("https://" + ip)
	if err != nil {
		return nil, fmt.Errorf("parse device URL %q: %w", ip, err)
	}

	return &scraper{
		logger:     s.logger,
		ip:         ip,
		username:   username,
		password:   password,
		timeout:    s.timeout,
		metrics:    s.metrics,
		baseURL:    baseURL,
		httpClient: s.httpClient,
		cache:      make(map[string][]byte),
	}, nil
}

// scrape runs a single device scrape using the device fields set on s.
func (s *scraper) scrape(ctx context.Context, manufacturer string) (int, error) {
	logErrors := func(errs []error) {
		for _, e := range errs {
			s.logger.Error("scrape error", "ip", s.ip, "manufacturer", manufacturer, log.KeyError, e)
		}
	}

	metas, errs := s.fetchMetadata(ctx, s.ip, manufacturer)
	if len(metas) == 0 {
		return 0, errors.Join(errs...)
	}

	logErrors(errs)

	rules, err := redfish.GetRules(metric.Redfish, manufacturer)
	if err != nil {
		return 0, fmt.Errorf("get rules for %q: %w", manufacturer, err)
	}

	now := time.Now().UTC()
	scraped := 0

	for routePattern, routeRules := range rules {
		urls, errs := s.resolveWildcards(ctx, routePattern)
		logErrors(errs)

		for _, u := range urls {
			n, errs := s.buildMetrics(ctx, u, routeRules, findMeta(u, metas), &now)
			logErrors(errs)

			scraped += n
		}
	}

	s.logger.Info("scrape complete", "ip", s.ip, "manufacturer", manufacturer, "metrics-scraped", scraped)

	return http.StatusOK, nil
}

// get fetches urlPath from the device and returns the raw response body. The
// body is cached per URL path: if a previous get for the same urlPath
// succeeded, the cached body is returned without issuing a new HTTP request.
func (s *scraper) get(ctx context.Context, urlPath string) ([]byte, error) {
	if body, ok := s.cachedBody(urlPath); ok {
		return body, nil
	}

	body, err := s.fetch(ctx, urlPath)
	if err != nil {
		return nil, err
	}

	s.storeBody(urlPath, body)

	return body, nil
}

// cachedBody returns the cached response body for urlPath, if present.
func (s *scraper) cachedBody(urlPath string) ([]byte, bool) {
	s.cacheLock.RLock()
	defer s.cacheLock.RUnlock()

	body, ok := s.cache[urlPath]

	return slices.Clone(body), ok
}

// storeBody caches the response body for urlPath.
func (s *scraper) storeBody(urlPath string, body []byte) {
	s.cacheLock.Lock()
	defer s.cacheLock.Unlock()

	s.cache[urlPath] = body
}

// fetch performs the HTTP GET and returns the raw response body.
func (s *scraper) fetch(ctx context.Context, urlPath string) ([]byte, error) {
	fullURL := s.baseURL.ResolveReference(&url.URL{Path: urlPath})

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL.String(), http.NoBody)
	if err != nil {
		return nil, err
	}

	req.SetBasicAuth(s.username, s.password)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", urlPath, err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			s.logger.Error("failed to close response body", log.KeyError, err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: unexpected status %d", urlPath, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read GET %s: %w", urlPath, err)
	}

	return body, nil
}

// fetchMetadata resolves the metadata URL pattern and fetches one Metadata per
// PDU, keyed by its URL, together with every error encountered along the way.
// If no metadata could be fetched, the returned map is empty and the errors
// always include one stating so.
func (s *scraper) fetchMetadata(
	ctx context.Context,
	ip, manufacturer string,
) (map[string]metric.Metadata, []error) {
	metaRoute, err := redfish.GetMetaRoute(metric.Redfish, manufacturer)
	if err != nil {
		return nil, []error{fmt.Errorf("get meta route for %q: %w", manufacturer, err)}
	}

	metaURLs, errs := s.resolveWildcards(ctx, metaRoute)
	metas := make(map[string]metric.Metadata, len(metaURLs))

	for _, u := range metaURLs {
		raw, err := s.get(ctx, u)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to collect metadata from %q: %w", u, err))
			continue
		}

		meta, err := metric.NewMeta(raw, ip, metric.Redfish)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to construct metadata from %q: %w", u, err))
			continue
		}

		metas[u] = meta
	}

	if len(metas) == 0 {
		errs = append(errs, fmt.Errorf("no metadata fetched for %s", ip))
	}

	return metas, errs
}

// buildMetrics fetches the raw JSON at a single URL and applies every rule to it,
// upserting the resulting metrics into the scraper's metric cache. It returns
// the number of metrics produced for this URL and every error encountered along
// the way.
func (s *scraper) buildMetrics(
	ctx context.Context,
	u string,
	rules map[metric.ID]redfish.Rule,
	meta metric.Metadata,
	now *time.Time,
) (int, []error) {
	raw, err := s.get(ctx, u)
	if err != nil {
		return 0, []error{fmt.Errorf("skipping URL %q: %w", u, err)}
	}

	var errs []error

	if meta == nil {
		errs = append(errs, fmt.Errorf("no metadata found for URL %q, metric will have no device labels", u))
	}

	scraped := 0

	for _, rule := range rules {
		// Pass the actual resolved URL as route — rule.Apply writes it
		// into the route label, overwriting the pattern stored in the config.
		m, err := rule.Apply(raw, u, now, meta)
		if err != nil {
			errs = append(errs, fmt.Errorf("rule %q apply failed for %q: %w", rule.Key, u, err))
			continue
		}

		s.metrics.Upsert(m)

		scraped++
	}

	return scraped, errs
}

// resolveWildcards expands a URL pattern containing # wildcards into a list of
// concrete URLs. For each #, it fetches the collection at the prefix and
// replaces # with each member's ID.
//
// Example: /.../RackPDUs/#/Metrics
//
//	fetches /.../RackPDUs → members [/.../RackPDUs/1, /.../RackPDUs/2]
//	returns [/.../RackPDUs/1/Metrics, /.../RackPDUs/2/Metrics]
//
// Collections that fail to fetch are skipped and their errors returned
// alongside whatever URLs could be resolved.
func (s *scraper) resolveWildcards(ctx context.Context, pattern string) ([]string, []error) {
	before, after, ok := strings.Cut(pattern, "/#")
	if !ok {
		return []string{pattern}, nil
	}

	members, err := s.fetchMemberURLs(ctx, before)
	if err != nil {
		return nil, []error{err}
	}

	var (
		res  []string
		errs []error
	)

	for _, memberURL := range members {
		sub, subErrs := s.resolveWildcards(ctx, memberURL+after)
		res = append(res, sub...)
		errs = append(errs, subErrs...)
	}

	return res, errs
}

func (s *scraper) fetchMemberURLs(ctx context.Context, collection string) ([]string, error) {
	raw, err := s.get(ctx, collection)
	if err != nil {
		return nil, fmt.Errorf("GET of %q failed: %w", collection, err)
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode response of %q: %w", collection, err)
	}

	res := extractOdataIDs(doc["Members"])
	if len(res) > 0 {
		return res, nil
	}

	for key, value := range doc {
		if key == "Members" {
			continue
		}

		res = append(res, extractOdataIDs(value)...)
	}

	return res, nil
}

func extractOdataIDs(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return []string{}
	}

	var res []string

	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}

		if id, ok := obj["@odata.id"].(string); ok {
			res = append(res, id)
		}
	}

	return res
}

// findMeta walks up the URL path until it finds a matching entry in metas.
// For example, /redfish/v1/PowerEquipment/RackPDUs/1/Metrics walks to
// /redfish/v1/PowerEquipment/RackPDUs/1 which is the PDU's metadata URL.
func findMeta(u string, metas map[string]metric.Metadata) metric.Metadata {
	for ; u != "." && u != "/"; u = path.Dir(u) {
		if m := metas[u]; m != nil {
			return m
		}
	}

	return nil
}

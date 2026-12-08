// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package redfish

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/cloudoperators/rootstock/internal/filters"
	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// NewScraper returns a scraper function that satisfies the manager's scraper
// signature. It is called once per device per scrape interval.
func NewScraper(
	logger log.MinInterface,
	timeout time.Duration,
	cache metric.Cache,
) func(ctx context.Context, job manager.ScrapeJob) (int, error) {
	return func(ctx context.Context, job manager.ScrapeJob) (int, error) {
		baseURL, err := url.Parse("https://" + job.IP)
		if err != nil {
			return 0, fmt.Errorf("parse device URL %q: %w", job.IP, err)
		}

		client := NewClient(baseURL, logger, job.Username, job.Password, timeout)

		// collectionCache avoids re-fetching the same collection URL more than once
		// within a single scrape (metadata pattern and data routes often share the
		// same collection prefix).
		collectionCache := make(map[string]map[string]any)

		// Step 1: resolve the metadata URL pattern and fetch one Metadata per PDU.
		metaRoute, err := filters.GetMetaRoute(metric.Redfish, job.Manufacturer)
		if err != nil {
			return 0, fmt.Errorf("get meta route for %q: %w", job.Manufacturer, err)
		}

		metas, err := fetchMetadata(ctx, client, logger, job.IP, metaRoute, collectionCache)
		if err != nil {
			return 0, err
		}

		// Step 2: get the route patterns and rules for this manufacturer.
		routes, err := filters.GetRoutes(metric.Redfish, job.Manufacturer)
		if err != nil {
			return 0, fmt.Errorf("get routes for %q: %w", job.Manufacturer, err)
		}

		allRules, err := filters.GetRules(metric.Redfish, job.Manufacturer)
		if err != nil {
			return 0, fmt.Errorf("get rules for %q: %w", job.Manufacturer, err)
		}

		// Step 3: for each route pattern, expand wildcards, fetch raw JSON, apply rules.
		scraped := processRoutes(ctx, client, logger, cache, routes, allRules, metas, collectionCache)

		logger.Info("scrape complete",
			"ip", job.IP,
			"manufacturer", job.Manufacturer,
			"metrics", scraped,
		)

		return http.StatusOK, nil
	}
}

// fetchMetadata resolves the metadata URL pattern and fetches one Metadata per
// PDU. It returns an error if no metadata could be fetched.
func fetchMetadata(
	ctx context.Context,
	client Client,
	logger log.MinInterface,
	deviceIP string,
	metaRoute string,
	collectionCache map[string]map[string]any,
) (map[string]metric.Metadata, error) {
	metaURLs, err := resolvePattern(ctx, client, logger, metaRoute, collectionCache)
	if err != nil {
		return nil, fmt.Errorf("resolve metadata pattern for %s: %w", deviceIP, err)
	}

	metas := make(map[string]metric.Metadata, len(metaURLs))

	for _, u := range metaURLs {
		meta, ok := fetchOneMeta(ctx, client, logger, deviceIP, u)
		if !ok {
			continue
		}

		metas[u] = meta
	}

	if len(metas) == 0 {
		return nil, fmt.Errorf("no metadata fetched for %s", deviceIP)
	}

	return metas, nil
}

// fetchOneMeta fetches and parses the metadata document at a single URL. It
// returns ok=false (after logging) when the fetch or parse fails.
func fetchOneMeta(
	ctx context.Context,
	client Client,
	logger log.MinInterface,
	deviceIP string,
	u string,
) (metric.Metadata, bool) {
	var raw json.RawMessage
	if err := client.Get(ctx, u, &raw); err != nil {
		logger.Warn("skipping metadata URL", "url", u, log.KeyError, err)
		return nil, false
	}

	meta, err := metric.NewMeta(raw, deviceIP, metric.Redfish)
	if err != nil {
		logger.Warn("skipping metadata URL", "url", u, log.KeyError, err)
		return nil, false
	}

	return meta, true
}

// processRoutes expands each route pattern, fetches the raw JSON for every
// resolved URL, applies the matching rules, and upserts the resulting metrics
// into the cache. It returns the number of metrics scraped.
func processRoutes(
	ctx context.Context,
	client Client,
	logger log.MinInterface,
	cache metric.Cache,
	routes []string,
	allRules filters.Rules,
	metas map[string]metric.Metadata,
	collectionCache map[string]map[string]any,
) int {
	now := time.Now().UTC()
	scraped := 0

	for _, pattern := range routes {
		urls, err := resolvePattern(ctx, client, logger, pattern, collectionCache)
		if err != nil {
			logger.Warn("skipping pattern", "pattern", pattern, log.KeyError, err)
			continue
		}

		for _, u := range urls {
			scraped += processURL(ctx, client, logger, cache, u, allRules[pattern], metas, &now)
		}
	}

	return scraped
}

// processURL fetches the raw JSON at a single URL and applies every rule to it,
// upserting the resulting metrics into the cache. It returns the number of
// metrics produced for this URL.
func processURL(
	ctx context.Context,
	client Client,
	logger log.MinInterface,
	cache metric.Cache,
	u string,
	rules map[metric.ID]filters.Rule,
	metas map[string]metric.Metadata,
	now *time.Time,
) int {
	var raw json.RawMessage
	if err := client.Get(ctx, u, &raw); err != nil {
		logger.Warn("skipping URL", "url", u, log.KeyError, err)
		return 0
	}

	// Walk up the URL path to find the PDU metadata for this URL.
	meta := findMeta(u, metas)
	if meta == nil {
		logger.Warn("no metadata found for URL, metric will have no device labels", "url", u)
	}

	scraped := 0

	for _, rule := range rules {
		// Pass the actual resolved URL as route — rule.Apply writes it
		// into the route label, overwriting the pattern stored in the config.
		m, err := rule.Apply(raw, u, now, meta)
		if err != nil {
			logger.Warn("rule apply failed", "url", u, "rule", rule.Key, log.KeyError, err)
			continue
		}

		cache.Upsert(m)

		scraped++
	}

	return scraped
}

// resolvePattern expands a URL pattern containing # wildcards into a list of
// concrete URLs. For each #, it fetches the collection at the prefix and
// replaces # with each member's ID.
//
// Example: /redfish/v1/PowerEquipment/RackPDUs/#/Metrics
//
//	fetches /redfish/v1/PowerEquipment/RackPDUs → members [/RackPDUs/1, /RackPDUs/2]
//	returns [/RackPDUs/1/Metrics, /RackPDUs/2/Metrics]
func resolvePattern(
	ctx context.Context,
	client Client,
	logger log.MinInterface,
	pattern string,
	collectionCache map[string]map[string]any,
) ([]string, error) {
	before, after, ok := strings.Cut(pattern, "/#")
	if !ok {
		return []string{pattern}, nil
	}

	prefix := before
	rest := after

	collection, ok := collectionCache[prefix]
	if !ok {
		if err := client.Get(ctx, prefix, &collection); err != nil {
			return nil, fmt.Errorf("list collection at %q: %w", prefix, err)
		}
		collectionCache[prefix] = collection
	}

	var result []string

	for _, memberURL := range extractMemberURLs(collection) {
		memberID := path.Base(memberURL)
		expanded := prefix + "/" + memberID + rest

		sub, err := resolvePattern(ctx, client, logger, expanded, collectionCache)
		if err != nil {
			logger.Warn("skipping member", "url", memberURL, log.KeyError, err)
			continue
		}

		result = append(result, sub...)
	}

	return result, nil
}

// extractMemberURLs scans a collection document for objects that carry an
// "@odata.id" field. It checks the standard "Members" key first, then scans
// ALL array fields so vendor-specific keys (e.g. "Branches", "Outlets") are
// also handled. All matching fields are collected so no URLs are missed.
func extractMemberURLs(doc map[string]any) []string {
	extract := func(value any) []string {
		items, ok := value.([]any)
		if !ok {
			return nil
		}

		var urls []string

		for _, item := range items {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}

			if id, ok := obj["@odata.id"].(string); ok {
				urls = append(urls, id)
			}
		}

		return urls
	}

	if urls := extract(doc["Members"]); len(urls) > 0 {
		return urls
	}

	var result []string

	for key, value := range doc {
		if key == "Members" {
			continue
		}

		result = append(result, extract(value)...)
	}

	return result
}

// findMeta walks up the URL path until it finds a matching entry in metas.
// For example, /redfish/v1/PowerEquipment/RackPDUs/1/Metrics walks to
// /redfish/v1/PowerEquipment/RackPDUs/1 which is the PDU's metadata URL.
func findMeta(routeURL string, metas map[string]metric.Metadata) metric.Metadata {
	u := routeURL

	for u != "." && u != "/" {
		if m, ok := metas[u]; ok {
			return m
		}

		u = path.Dir(u)
	}

	return nil
}

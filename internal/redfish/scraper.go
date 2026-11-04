<<<<<<< HEAD
=======
// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

>>>>>>> ecc70b2bcfbe52050b23b8da3bb69443a899c547
package redfish

import (
	"context"
<<<<<<< HEAD
	"strings"

	"github.com/cloudoperators/rootstock/internal/collectors/cache"
)

// "github.com/cloudoperators/rootstock/internal/manager"

type Scraper struct {
	client Client
	cache  cache.Cache[any]
}

// func (*Scraper) Scrape(_ context.Context, _ manager.ScrapeJob) manager.ScrapeResult {
// 	// implement redfish scraper logic
// 	return manager.ScrapeResult{}
// }

func NewScraper(client Client) *Scraper {
	// Create cache for storing any metrics data
	metricsCache := cache.New[any]()

	return &Scraper{
		client: client,
		cache:  metricsCache,
	}
}

func (s *Scraper) Scrape(ctx context.Context) error {
	rackPDUs, err := s.client.GetRackPDUs(ctx)
	if err != nil {
		return err
	}

	// query metrics per PDU
	for _, member := range rackPDUs.Members {
		// Extract PDU ID from the @odata.id link
		// e.g., "/redfish/v1/PowerEquipment/RackPDUs/1" -> "1"
		parts := strings.Split(member.ODataID, "/")
		if len(parts) == 0 {
			continue
		}
		pduID := parts[len(parts)-1]
		cacheKey := pduID + "_rackPDUMetrics"

		// Try to get from cache first
		cachedMetrics, err := s.cache.Get(cacheKey)
		if err == nil {
			// Cache hit - use cached metrics
			_ = cachedMetrics
			continue
		}

		// Cache miss - fetch from API
		rackPDUMetrics, err := s.client.GetPERackPDUMetrics(ctx, pduID)
		if err != nil {
			return err
		}

		// Store in cache
		s.cache.Set(cacheKey, rackPDUMetrics)
	}

	return nil
=======

	"github.com/cloudoperators/rootstock/internal/manager"
)

// Scrape implements the redfish scrape function and satisfies the manager scraper signature.
func Scrape(_ context.Context, _ manager.ScrapeJob) (int, error) {
	// implement redfish scraper logic
	return 0, nil
>>>>>>> ecc70b2bcfbe52050b23b8da3bb69443a899c547
}

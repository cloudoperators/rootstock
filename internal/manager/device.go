// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package manager

import (
	"time"

	"github.com/cloudoperators/rootstock/internal/metric"
)

// scrapeStatus holds the outcome of a single scrape attempt against a device.
// It is the internal type sent on the results channel after a scrape completes.
type scrapeStatus struct {
	ip         string
	timestamp  time.Time
	statusCode int
	err        error
	shed       bool // true when the job was dropped due to capacity, not a device error
}

// DeviceConfig is the input configuration for a single device from the static list.
type DeviceConfig struct {
	IP           string
	Protocol     metric.Protocol // eg : "redfish", "snmp"
	Manufacturer string          // eg : "Panduit" — must match a key in the filter config
}

// ScrapeJob is returned by getScrapeJob and contains only what a scraper needs to do its work.
type ScrapeJob struct {
	IP           string
	Username     string
	Password     string
	Protocol     metric.Protocol // identifies which scraper to call
	Manufacturer string          // identifies which filter rules to apply
}

type device struct {
	ip                  string
	username            string
	password            string
	protocol            metric.Protocol // matches a key in manager.scrapers
	manufacturer        string          // matches a key in the filter config
	lastScraped         time.Time
	currentlyScraped    bool
	consecutiveFailures int // counts consecutive failures for backoff calculation
}

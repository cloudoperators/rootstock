// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"

	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	snmpfilters "github.com/cloudoperators/rootstock/internal/snmp_filters"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// NewScraper returns a manager-compatible scrape function that scrapes the SNMP
// exporter for the job's device and publishes the resulting metrics on out.
func NewScraper(
	logger log.MinInterface,
	cache metric.Cache,
	out chan<- []metric.Metric,
) func(ctx context.Context, job manager.ScrapeJob) (int, error) {
	// scrape satisfies the manager scraper signature.
	return func(ctx context.Context, job manager.ScrapeJob) (int, error) {
		baseURL, err := url.Parse("https://" + job.IP)
		if err != nil {
			return 0, fmt.Errorf("parse device URL %q: %w", job.IP, err)
		}

		client := NewClient(baseURL, logger)

		metrics, err := scrapeAll(ctx, client, job, cache)
		if err != nil {
			return 0, err
		}

		select {
		case out <- metrics:
		case <-ctx.Done():
			return 0, ctx.Err()
		}

		return http.StatusOK, nil
	}
}

func scrapeAll(ctx context.Context, client Client, job manager.ScrapeJob, cache metric.Cache) ([]metric.Metric, error) {
	parser := expfmt.NewTextParser(model.UTF8Validation)

	panduitMetrics, err := client.GetMetrics(ctx, fmt.Sprintf("/snmp?target=%s&module=panduit", job.IP))
	if err != nil {
		return nil, fmt.Errorf("could not retrieve panduit metrics via snmp: %w", err)
	}

	pduMetrics, err := client.GetMetrics(ctx, fmt.Sprintf("/snmp?target=%s&module=pdu", job.IP))
	if err != nil {
		return nil, fmt.Errorf("could not retrieve pdu metrics via snmp: %w", err)
	}

	// translate the data
	allMetrics := make([]byte, 0, len(panduitMetrics)+len(pduMetrics))
	allMetrics = append(allMetrics, panduitMetrics...)
	allMetrics = append(allMetrics, pduMetrics...)

	families, err := parser.TextToMetricFamilies(bytes.NewReader(allMetrics))
	if err != nil {
		return nil, fmt.Errorf("parse snmp exposition: %w", err)
	}

	result := make([]metric.Metric, 0, len(families))

	for name, mf := range families {
		help := mf.GetHelp()

		for _, m := range mf.GetMetric() {
			labels := make(map[string]string, len(m.GetLabel()))
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}

			value, valueOK := sampleValue(m)
			if !valueOK {
				continue
			}

			result = append(result, metric.New(name, labels, value, metric.Gauge, help, nil, nil))
		}
	}

	filteredMetrics := snmpfilters.Apply(result)

	// save the data to the cache
	for _, fm := range filteredMetrics {
		cache.Upsert(fm)
	}

	return filteredMetrics, nil
}

// sampleValue extracts the numeric value from a parsed exposition sample,
// reporting false for sample kinds that carry no single scalar value.
func sampleValue(m *dto.Metric) (float64, bool) {
	switch {
	case m.Gauge != nil:
		return m.Gauge.GetValue(), true
	case m.Counter != nil:
		return m.Counter.GetValue(), true
	case m.Untyped != nil:
		return m.Untyped.GetValue(), true
	default:
		return 0, false
	}
}

package snmp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// RawMetric is the common output of any scraper before translation into Prometheus metrics.
type Metric struct {
	DeviceIP string
	Protocol string
	Key      string
	Value    float64
	Labels   map[string]string
	// Timestamp time.Time
}

func NewScraper(ctx context.Context, logger log.MinInterface, out chan<- []Metric,
) func(ctx context.Context, job manager.ScrapeJob) (int, error) {
	return func(ctx context.Context, job manager.ScrapeJob) (int, error) {
		baseURL, err := url.Parse("https://" + job.IP)
		if err != nil {
			return 0, fmt.Errorf("parse device URL %q: %w", job.IP, err)
		}

		client := NewClient(baseURL, logger)

		metrics, err := scrapeAll(ctx, client, logger, job)
		if err != nil {
			return 0, err
		}

		out <- metrics

		return http.StatusOK, nil
	}
}

func scrapeAll(
	ctx context.Context,
	client Client,
	logger log.MinInterface,
	job manager.ScrapeJob,
	// filter Filter,
) ([]Metric, error) {
	var result any
	// panduitMetrics
	_, err := client.GetMetrics(ctx, fmt.Sprintf("/snmp?target=%s&module=panduit", job.IP), result)
	if err != nil {
		return nil, fmt.Errorf("could not retireve panduit metrics via snmp", err)
	}

	// pduMetrics
	_, err = client.GetMetrics(ctx, fmt.Sprintf("/snmp?target=%s&module=pdu", job.IP), result)
	if err != nil {
		return nil, fmt.Errorf("could not retireve pdu metrics via snmp", err)
	}

	// translate the data

	// save the data to the cache

	return []Metric{}, nil
}

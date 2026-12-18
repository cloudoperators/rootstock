// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"fmt"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// fromParam optionally sets the earliest RFC3339 timestamp of returned metrics.
const fromParam = "from"

// probeCache serves the metric cache content in Prometheus exposition format.
func (s *server) probeCache(w http.ResponseWriter, req *http.Request) {
	from, err := parseFrom(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		s.log.Warn("invalid probe request", log.KeyError, err)

		return
	}

	registry := prometheus.NewRegistry()
	if err := registry.Register(&cacheCollector{cache: s.cache, from: from}); err != nil {
		http.Error(w, fmt.Sprintf("can not register cache collector: %v", err), http.StatusInternalServerError)
		s.log.Error("can not register cache collector", log.KeyError, err)

		return
	}

	promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		ErrorLog:      gatherErrorLogger{logger: s.log},
		ErrorHandling: promhttp.ContinueOnError,
	}).ServeHTTP(w, req)
}

func parseFrom(req *http.Request) (time.Time, error) {
	raw := req.URL.Query().Get(fromParam)
	if raw == "" {
		return time.Time{}, nil
	}

	from, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s parameter must be an RFC3339 timestamp: %w", fromParam, err)
	}

	return from, nil
}

// cacheCollector is an unchecked collector: the cached metric set is dynamic,
// so Describe sends no descriptors.
type cacheCollector struct {
	cache metric.Cache
	from  time.Time
}

func (*cacheCollector) Describe(chan<- *prometheus.Desc) {}

func (c *cacheCollector) Collect(ch chan<- prometheus.Metric) {
	metrics, err := c.cache.PrometheusMetrics(c.from)
	for _, m := range metrics {
		ch <- m
	}

	if err != nil {
		ch <- prometheus.NewInvalidMetric(prometheus.NewInvalidDesc(err), err)
	}
}

type gatherErrorLogger struct {
	logger log.MinInterface
}

func (l gatherErrorLogger) Println(v ...any) {
	l.logger.Error("failed to gather probe metrics", log.KeyError, fmt.Sprint(v...))
}

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/internal/shutdown"
	"github.com/cloudoperators/rootstock/pkg/log"
)

const (
	metricsEndpoint = "/metrics"
	healthEndpoint  = "/healthz"
	readyEndpoint   = "/ready"
	probeEndpoint   = "/probe"

	serverTimeout = 5 * time.Second
)

type Server interface {
	// ListenAndServe starts the rest server
	ListenAndServe()
	// Stop halts the rest server
	Stop(context.Context)
}

func New(
	port int,
	logger log.MinInterface,
	cache metric.Cache,
	scrapeTimeout time.Duration,
	snmpExporterURL string,
) Server {
	s := &server{
		server: &http.Server{
			Addr:              fmt.Sprintf(":%d", port),
			ReadHeaderTimeout: serverTimeout,
			WriteTimeout:      serverTimeout,
			IdleTimeout:       serverTimeout,
		},
		log:             logger,
		cache:           cache,
		scrapeTimeout:   scrapeTimeout,
		snmpExporterURL: snmpExporterURL,
	}

	r := chi.NewRouter()
	r.Use(middleware.Heartbeat(healthEndpoint))

	r.Handle(metricsEndpoint, promhttp.Handler())

	r.Get(readyEndpoint, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	r.Get(probeEndpoint, s.probeHandler())

	s.server.Handler = r

	return s
}

type server struct {
	server          *http.Server
	log             log.MinInterface
	wg              sync.WaitGroup
	cache           metric.Cache
	scrapeTimeout   time.Duration
	snmpExporterURL string
}

func (s *server) ListenAndServe() {
	s.log.Info("server listening", "addr", s.server.Addr)

	s.wg.Go(func() {
		err := s.server.ListenAndServe()
		if err == nil {
			return
		}

		if errors.Is(err, http.ErrServerClosed) {
			s.log.Info("server closed")
			return
		}

		s.log.Error("server failed", log.KeyError, err)
		shutdown.StopNow()
	})
}

func (s *server) Stop(ctx context.Context) {
	if s.server == nil {
		return
	}

	if err := s.server.Shutdown(ctx); err != nil {
		s.log.Error("failed to shutdown server", log.KeyError, err)
		shutdown.StopNow()
	}

	s.server = nil

	s.wg.Wait()
}

// probeHandler creates an HTTP handler for the /probe endpoint. Requests with a
// 'module' query parameter are proxied to the SNMP exporter; all others are
// served from the metric cache.
func (s *server) probeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("module") == "" {
			s.probeCache(w, req)

			return
		}

		target := req.URL.Query().Get("target")
		if target == "" {
			http.Error(w, "target parameter is required", http.StatusBadRequest)
			s.log.Warn("probe request missing target parameter")

			return
		}

		// If a module param is present, proxy to the separately-deployed SNMP exporter.
		if module := req.URL.Query().Get("module"); module != "" {
			s.log.Info("probing snmp target", "target", target, "module", module)
			s.probeSNMP(w, req, target, module)

			return
		}
	}
}

// probeSNMP proxies the probe request for target and module to the
// separately-deployed SNMP exporter and streams its response back.
func (s *server) probeSNMP(w http.ResponseWriter, req *http.Request, target, module string) {
	s.log.Info("proxying SNMP probe", "target", target, "module", module)

	if s.snmpExporterURL == "" {
		http.Error(w,
			"SNMP exporter URL not configured (set --snmp-exporter-url or SNMP_EXPORTER_URL)",
			http.StatusServiceUnavailable,
		)
		s.log.Warn("SNMP probe requested but snmp exporter URL not configured")

		return
	}

	snmpURL := fmt.Sprintf("%s/snmp?target=%s&module=%s",
		s.snmpExporterURL,
		url.QueryEscape(target),
		url.QueryEscape(module),
	)

	ctx, cancel := context.WithTimeout(req.Context(), s.scrapeTimeout)
	defer cancel()

	proxyReq, err := http.NewRequestWithContext(ctx, http.MethodGet, snmpURL, http.NoBody)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to build SNMP proxy request: %v", err), http.StatusInternalServerError)
		s.log.Error("failed to build SNMP proxy request", log.KeyError, err)

		return
	}

	resp, err := http.DefaultClient.Do(proxyReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("SNMP exporter request failed: %v", err), http.StatusBadGateway)
		s.log.Error("SNMP exporter request failed", "url", snmpURL, log.KeyError, err)

		return
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}

	w.WriteHeader(resp.StatusCode)

	if _, err := io.Copy(w, resp.Body); err != nil {
		s.log.Error("failed to copy SNMP response body", log.KeyError, err)
	}
}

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
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	prom "github.com/cloudoperators/rootstock/internal/collectors/prometheus"
	"github.com/cloudoperators/rootstock/internal/redfish"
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

// PDUCredentials holds the username and password for a single PDU.
type PDUCredentials struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type Server interface {
	// ListenAndServe starts the rest server
	ListenAndServe()
	// Stop halts the rest server
	Stop(context.Context)
}

func New(
	port int,
	logger log.MinInterface,
	credentials map[string]PDUCredentials,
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
		credentials:     credentials,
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
	credentials     map[string]PDUCredentials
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

// probeHandler creates an HTTP handler for the /probe endpoint that dynamically
// probes PDUs based on the 'target' query parameter using Prometheus collector
func (s *server) probeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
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

		// Read PDU ID from "labels" query parameter
		pduID := req.URL.Query().Get("labels")
		if pduID == "" {
			http.Error(w, "labels parameter is required (must be the PDU ID)", http.StatusBadRequest)
			s.log.Warn("probe request missing labels parameter (PDU ID)")

			return
		}

		s.log.Info("probing target", "target", target, "pduID", pduID)
		s.probeRedfish(w, req, target, pduID)
	}
}

// probeRedfish collects metrics from a Redfish PDU at target using the
// credentials configured for pduID and writes them in Prometheus text format.
func (s *server) probeRedfish(w http.ResponseWriter, req *http.Request, target, pduID string) {
	creds, ok := s.credentials[pduID]
	if !ok {
		http.Error(w, fmt.Sprintf("no credentials configured for PDU %q", pduID), http.StatusBadRequest)
		s.log.Warn("no credentials configured for PDU", "pduID", pduID)

		return
	}

	// Parse target URL
	targetURL, err := url.Parse(target)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid target URL: %v", err), http.StatusBadRequest)
		s.log.Error("invalid target URL", "target", target, log.KeyError, err)

		return
	}

	// Create redfish client with the PDU-specific credentials
	redfishClient := redfish.NewClient(
		targetURL,
		s.log,
		creds.Username,
		creds.Password,
		s.scrapeTimeout,
	)

	s.log.Info("Using PDU ID from labels parameter", "pduID", pduID)
	// Create a temporary collector for this target
	collector := prom.NewCollector(redfishClient, pduID)

	// Create a temporary registry for this specific scrape
	registry := prometheus.NewRegistry()

	err = registry.Register(collector)
	if err != nil {
		http.Error(
			w,
			fmt.Sprintf("can not register prometheus collector: %v", err),
			http.StatusInternalServerError,
		)
		s.log.Error("can not register prometheus collector", log.KeyError, err)

		return
	}

	// Use promhttp to handle the metrics collection and formatting
	h := promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		ErrorHandling: promhttp.ContinueOnError,
	})

	h.ServeHTTP(w, req)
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

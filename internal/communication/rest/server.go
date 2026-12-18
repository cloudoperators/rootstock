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

	targetParam = "target"
	moduleParam = "module"
	pduIDParam  = "labels"

	serverTimeout = 5 * time.Second
)

type PDUCredentials struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type Server interface {
	// ListenAndServe returns immediately; the server runs until Stop is called.
	ListenAndServe()
	// Stop shuts down gracefully and waits for ListenAndServe to return.
	Stop(ctx context.Context)
}

// New serves /probe for pdus; probes with a module param are proxied to the SNMP exporter at snmp.
func New(port int, logger log.MinInterface, pdus map[string]PDUCredentials, timeout time.Duration, snmp string) Server {
	s := &server{
		server: &http.Server{
			Addr:              fmt.Sprintf(":%d", port),
			ReadHeaderTimeout: serverTimeout,
			WriteTimeout:      serverTimeout,
			IdleTimeout:       serverTimeout,
		},
		log:             logger,
		credentials:     pdus,
		scrapeTimeout:   timeout,
		snmpExporterURL: snmp,
	}
	s.server.Handler = s.newRouter()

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

func (s *server) newRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Heartbeat(healthEndpoint))
	r.Handle(metricsEndpoint, promhttp.Handler())
	r.Get(readyEndpoint, ready)
	r.Get(probeEndpoint, s.probe)

	return r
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

func ready(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (s *server) probe(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	target := query.Get(targetParam)
	if target == "" {
		http.Error(w, "target parameter is required", http.StatusBadRequest)
		s.log.Warn("probe request missing target parameter")

		return
	}

	if module := query.Get(moduleParam); module != "" {
		s.log.Info("probing snmp target", "target", target, "module", module)
		s.probeSNMP(w, req, target, module)

		return
	}

	pduID := query.Get(pduIDParam)
	if pduID == "" {
		http.Error(w, "labels parameter is required (must be the PDU ID)", http.StatusBadRequest)
		s.log.Warn("probe request missing labels parameter (PDU ID)")

		return
	}

	s.log.Info("probing target", "target", target, "pduID", pduID)
	s.probeRedfish(w, req, target, pduID)
}

func (s *server) probeRedfish(w http.ResponseWriter, req *http.Request, target, pduID string) {
	creds, ok := s.credentials[pduID]
	if !ok {
		http.Error(w, fmt.Sprintf("no credentials configured for PDU %q", pduID), http.StatusBadRequest)
		s.log.Warn("no credentials configured for PDU", "pduID", pduID)

		return
	}

	targetURL, err := url.Parse(target)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid target URL: %v", err), http.StatusBadRequest)
		s.log.Error("invalid target URL", "target", target, log.KeyError, err)

		return
	}

	s.log.Info("Using PDU ID from labels parameter", "pduID", pduID)

	registry, err := s.newPDURegistry(targetURL, pduID, creds)
	if err != nil {
		http.Error(w, fmt.Sprintf("can not register prometheus collector: %v", err), http.StatusInternalServerError)
		s.log.Error("can not register prometheus collector", log.KeyError, err)

		return
	}

	promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		ErrorHandling: promhttp.ContinueOnError,
	}).ServeHTTP(w, req)
}

// newPDURegistry is per scrape so metrics never leak between PDUs.
func (s *server) newPDURegistry(targetURL *url.URL, pduID string, creds PDUCredentials) (*prometheus.Registry, error) {
	client := redfish.NewClient(targetURL, s.log, creds.Username, creds.Password, s.scrapeTimeout)

	registry := prometheus.NewRegistry()
	if err := registry.Register(prom.NewCollector(client, pduID)); err != nil {
		return nil, err
	}

	return registry, nil
}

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

	snmpURL := s.snmpProbeURL(target, module)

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

	s.copyResponse(w, resp)
}

func (s *server) snmpProbeURL(target, module string) string {
	return fmt.Sprintf("%s/snmp?target=%s&module=%s",
		s.snmpExporterURL,
		url.QueryEscape(target),
		url.QueryEscape(module),
	)
}

func (s *server) copyResponse(w http.ResponseWriter, resp *http.Response) {
	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}

	w.WriteHeader(resp.StatusCode)

	if _, err := io.Copy(w, resp.Body); err != nil {
		s.log.Error("failed to copy SNMP response body", log.KeyError, err)
	}
}

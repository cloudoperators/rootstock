// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"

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
	// SetCredentials replaces the PDU credentials used by the /probe endpoint.
	SetCredentials(map[string]PDUCredentials)
}

// New returns a Server serving /metrics, /healthz, /ready and /probe on port.
// scrapeTimeout bounds every /probe scrape; the server's write timeout is
// extended accordingly so that slow probes can still be answered.
func New(port int, logger log.MinInterface, scrapeTimeout time.Duration) Server {
	s := &server{
		server: &http.Server{
			Addr:              fmt.Sprintf(":%d", port),
			ReadHeaderTimeout: serverTimeout,
			WriteTimeout:      scrapeTimeout + serverTimeout,
			IdleTimeout:       serverTimeout,
		},
		log:           logger,
		scrapeTimeout: scrapeTimeout,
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
	server        *http.Server
	log           log.MinInterface
	wg            sync.WaitGroup
	scrapeTimeout time.Duration

	credsLock   sync.RWMutex
	credentials map[string]PDUCredentials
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

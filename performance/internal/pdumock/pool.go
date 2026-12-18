// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// Package pdumock provides an in-memory pool of fake PDU HTTP servers for performance tests.
//
// No server in the pool binds an OS port, so large pools cannot cause port exhaustion.
package pdumock

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Pool is a set of in-memory HTTP servers, each reachable under its own synthetic hostname.
// A Pool must not be copied after first use.
type Pool struct {
	transports    map[string]http.RoundTripper
	targets       []string
	targetsServed atomic.Uint64 // number of addresses NextTarget has served so far
}

// NewPool starts count in-memory servers that all serve handler. The servers are shut down
// when tb finishes.
func NewPool(tb testing.TB, count int, handler http.Handler) *Pool {
	tb.Helper()

	if count <= 0 {
		tb.Fatalf("pdumock: pool size must be positive, got %d", count)
	}

	p := &Pool{
		transports: make(map[string]http.RoundTripper, count),
		targets:    make([]string, 0, count),
	}

	for i := range count {
		host := fmt.Sprintf("pdu-%04d.test", i)

		// Never call Start or StartTLS: that would switch the server to loopback TCP.
		server := httptest.NewTestServer(tb, handler)
		p.transports[host] = server.Client().Transport
		p.targets = append(p.targets, "http://"+host)
	}

	return p
}

// Targets returns the base URL of every server in the pool; the host part identifies the server.
// The returned slice must not be modified.
func (p *Pool) Targets() []string {
	return p.targets
}

// NextTarget returns the address of the next PDU, cycling through all of them in order (round-robin).
// It is safe for concurrent use, so all workers together sweep the PDUs.
func (p *Pool) NextTarget() string {
	// Add increments atomically and returns the new total, so concurrent callers always receive different totals.
	totalPDUsServed := p.targetsServed.Add(1) - 1 // zero indexed

	// Wrap around when the served total reaches the number of targets.
	// With 3 targets, served totals 0, 1, 2, 3, 4 select target indices 0, 1, 2, 0, 1.
	// Each index is the position of a PDU address in p.targets; index 0 is the first address.
	targetCount := uint64(len(p.targets))
	pduIndex := totalPDUsServed % targetCount

	return p.targets[pduIndex]
}

// Client returns an HTTP client that routes each request to the pool server matching its host.
func (p *Pool) Client() *http.Client {
	return &http.Client{Transport: router(p.transports)}
}

// router dispatches requests by host. The map is never modified after construction,
// so concurrent use is safe.
type router map[string]http.RoundTripper

func (r router) RoundTrip(req *http.Request) (*http.Response, error) {
	transport, ok := r[req.URL.Host]
	if !ok {
		// Never fall back to real networking.
		return nil, fmt.Errorf("pdumock: no in-memory server for host %q", req.URL.Host)
	}

	return transport.RoundTrip(req)
}

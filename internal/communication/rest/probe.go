// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package rest

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/internal/redfish"
	"github.com/cloudoperators/rootstock/pkg/log"
)

const (
	probeParamTarget       = "target"
	probeParamPDUID        = "labels"
	probeParamManufacturer = "manufacturer"
)

// PDUCredentials holds the username and password for a single PDU.
type PDUCredentials struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// SetCredentials replaces the PDU credentials used by the /probe endpoint. It
// is safe to call while the server is running.
func (s *server) SetCredentials(creds map[string]PDUCredentials) {
	s.credsLock.Lock()
	defer s.credsLock.Unlock()

	s.credentials = creds
}

// lookupCredentials returns the credentials registered for pduID.
func (s *server) lookupCredentials(pduID string) (PDUCredentials, bool) {
	s.credsLock.RLock()
	defer s.credsLock.RUnlock()

	creds, ok := s.credentials[pduID]

	return creds, ok
}

// probeRequest holds the validated query parameters of a /probe request.
type probeRequest struct {
	host         string
	pduID        string
	manufacturer string
}

// probeHandler serves /probe?target=<host[:port]>&labels=<pdu-id>&manufacturer=<name>.
// For every request it runs a synchronous Redfish scrape of the target into a
// request-local metric cache and renders that cache in the Prometheus text
// format. The process-wide metric cache is not touched.
func (s *server) probeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		pr, err := parseProbeRequest(req.URL.Query())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			s.log.Warn("invalid probe request", log.KeyError, err)

			return
		}

		creds, ok := s.lookupCredentials(pr.pduID)
		if !ok {
			http.Error(w, fmt.Sprintf("no credentials configured for PDU %q", pr.pduID), http.StatusBadRequest)
			s.log.Warn("no credentials configured for PDU", "pduID", pr.pduID)

			return
		}

		cache := metric.NewCache()
		if err := s.probe(req.Context(), pr, creds, cache); err != nil {
			http.Error(w, fmt.Sprintf("probe of %q failed: %v", pr.host, err), http.StatusBadGateway)
			s.log.Error("probe failed", "target", pr.host, "pduID", pr.pduID, log.KeyError, err)

			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)

		writeMetrics(w, cache)
	}
}

// writeMetrics prints one line per cached metric:
//
//	key{label="value",...} value timestamp_ms
//
// Labels are printed in sorted order.
func writeMetrics(w io.Writer, cache metric.Cache) {
	for _, m := range cache.GetAll() {
		rm := m.Read()

		fmt.Fprint(w, rm.Key, "{")

		for i, name := range slices.Sorted(maps.Keys(rm.Labels)) {
			if i > 0 {
				fmt.Fprint(w, ",")
			}

			fmt.Fprintf(w, "%s=%q", name, rm.Labels[name])
		}

		fmt.Fprintf(w, "} %v %d\n", rm.Value, rm.Timestamp.UnixMilli())
	}
}

// probe scrapes the target described by pr into cache.
func (s *server) probe(ctx context.Context, pr probeRequest, creds PDUCredentials, cache metric.Cache) error {
	ctx, cancel := context.WithTimeout(ctx, s.scrapeTimeout)
	defer cancel()

	scraper := redfish.New(s.log, s.scrapeTimeout, redfish.WithCache(cache))

	_, err := scraper.Scrape(ctx, &manager.ScrapeJob{
		IP:           pr.host,
		Username:     creds.Username,
		Password:     creds.Password,
		Protocol:     metric.Redfish,
		Manufacturer: pr.manufacturer,
	})

	return err
}

// parseProbeRequest validates the /probe query parameters.
func parseProbeRequest(q url.Values) (probeRequest, error) {
	target := q.Get(probeParamTarget)
	if target == "" {
		return probeRequest{}, fmt.Errorf("%s parameter is required", probeParamTarget)
	}

	pduID := q.Get(probeParamPDUID)
	if pduID == "" {
		return probeRequest{}, fmt.Errorf("%s parameter is required (must be the PDU ID)", probeParamPDUID)
	}

	manufacturer := q.Get(probeParamManufacturer)
	if manufacturer == "" {
		return probeRequest{}, fmt.Errorf("%s parameter is required", probeParamManufacturer)
	}

	host, err := parseTargetHost(target)
	if err != nil {
		return probeRequest{}, err
	}

	return probeRequest{host: host, pduID: pduID, manufacturer: manufacturer}, nil
}

// parseTargetHost returns the host[:port] of target. target is either a bare
// host[:port] or an https URL without a path; Redfish is always scraped over
// HTTPS.
func parseTargetHost(target string) (string, error) {
	raw := target
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid target %q: %w", target, err)
	}

	switch {
	case u.Scheme != "https":
		return "", fmt.Errorf("invalid target %q: only https is supported", target)
	case u.Host == "":
		return "", fmt.Errorf("invalid target %q: missing host", target)
	case u.Path != "" && u.Path != "/", u.RawQuery != "", u.Fragment != "", u.User != nil:
		return "", fmt.Errorf("invalid target %q: must be host[:port] or https://host[:port]", target)
	}

	return u.Host, nil
}

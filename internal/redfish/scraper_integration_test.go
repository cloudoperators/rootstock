// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package redfish

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"
)

// Run with: make test-integration
// Or manually:
//
//	go test -tags integration -v ./internal/redfish/...
//
// Requires the DMTF mockup server running with the PDU mockup:
//
// docker run -p 8000:8000 \
//   -v /path/to/pdu-mockup:/usr/src/app/pdu-mockup \
//   dmtf/redfish-mockup-server:latest -D pdu-mockup

var mockupBase = func() string {
	if v := os.Getenv("REDFISH_MOCKUP_URL"); v != "" {
		return v
	}

	return "http://localhost:8000"
}()

// newIntegrationScraper returns a scraper bound to the mockup server. The
// mockup serves plain HTTP, so baseURL is overridden after forDevice, which
// always assumes HTTPS.
func newIntegrationScraper(t *testing.T) *scraper {
	t.Helper()

	base, err := url.Parse(mockupBase)
	if err != nil {
		t.Fatalf("parse base URL: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	root, ok := New(logger, 10*time.Second).(*scraper)
	if !ok {
		t.Fatal("New did not return a *scraper")
	}

	s, err := root.forDevice(base.Host, "admin", "password")
	if err != nil {
		t.Fatalf("forDevice: %v", err)
	}

	s.baseURL = base

	return s
}

// TestGetRackPDUsIntegration verifies that get can reach the PDU collection endpoint.
func TestGetRackPDUsIntegration(t *testing.T) {
	t.Logf("  %-22s: GET /redfish/v1/PowerEquipment/RackPDUs", "endpoint")
	s := newIntegrationScraper(t)
	ctx := context.Background()

	raw, err := s.get(ctx, "/redfish/v1/PowerEquipment/RackPDUs")
	if err != nil {
		t.Fatalf("get failed: %v", err)
	}

	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode failed: %v", err)
	}

	t.Logf("  %-22s: %d keys in response", "result", len(result))
}

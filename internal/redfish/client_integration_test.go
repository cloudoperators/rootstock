// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

//go:build integration

package redfish_test

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/cloudoperators/rootstock/internal/redfish"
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

func newIntegrationClient(t *testing.T) redfish.Client {
	t.Helper()

	base, err := url.Parse(mockupBase)
	if err != nil {
		t.Fatalf("parse base URL: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	return redfish.NewClient(base, logger, "admin", "password", 10*time.Second)
}

// TestGetRackPDUsIntegration verifies that Get can reach the PDU collection endpoint.
func TestGetRackPDUsIntegration(t *testing.T) {
	t.Logf("  %-22s: GET /redfish/v1/PowerEquipment/RackPDUs", "endpoint")
	client := newIntegrationClient(t)
	ctx := context.Background()

	var result map[string]any
	if err := client.Get(ctx, "/redfish/v1/PowerEquipment/RackPDUs", &result); err != nil {
		t.Fatalf("Get failed: %v", err)
	}

	t.Logf("  %-22s: %d keys in response", "result", len(result))
}

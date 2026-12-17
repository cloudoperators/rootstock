// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func newTestClient(t *testing.T) redfish.Client {
	t.Helper()

	base, err := url.Parse(mockupBase)
	require.NoError(t, err)

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	return redfish.NewClient(base, logger, "admin", "password", 10*time.Second)
}

func TestClient(t *testing.T) {
	tests := []struct {
		name string

		call func(ctx context.Context, c redfish.Client) (any, error)

		wantErr bool
		want    func(t *testing.T, got any)
	}{
		{
			name: "Close deletes the session created by Login",
			call: func(ctx context.Context, c redfish.Client) (any, error) {
				return nil, c.Close(ctx)
			},
		},
		{
			name: "GetPowerEquipment returns a RackPDUs link",
			call: func(ctx context.Context, c redfish.Client) (any, error) {
				return c.GetPowerEquipment(ctx)
			},
			want: func(t *testing.T, got any) {
				t.Helper()
				pe, ok := got.(*redfish.PowerEquipment)
				require.True(t, ok)
				assert.NotEmpty(t, pe.RackPDUs.ODataID)
			},
		},
		{
			name: "GetRackPDUs returns members with @odata.id links",
			call: func(ctx context.Context, c redfish.Client) (any, error) {
				return c.GetRackPDUs(ctx)
			},
			want: func(t *testing.T, got any) {
				t.Helper()
				coll, ok := got.(*redfish.RackPDUsCollection)
				require.True(t, ok)
				require.NotEmpty(t, coll.Members)
				for _, m := range coll.Members {
					assert.NotEmpty(t, m.ODataID)
				}
			},
		},
		{
			name: "GetPERackPDU returns the Id and Metrics link",
			call: func(ctx context.Context, c redfish.Client) (any, error) {
				return c.GetPERackPDU(ctx, "1")
			},
			want: func(t *testing.T, got any) {
				t.Helper()
				pdu, ok := got.(*redfish.RackPDU)
				require.True(t, ok)
				assert.NotZero(t, pdu.ID)
				assert.NotEmpty(t, pdu.Metrics.ODataID)
			},
		},
		{
			name: "GetPERackPDUMetrics returns non-negative readings",
			call: func(ctx context.Context, c redfish.Client) (any, error) {
				return c.GetPERackPDUMetrics(ctx, "1")
			},
			want: func(t *testing.T, got any) {
				t.Helper()
				m, ok := got.(*redfish.PDUMetrics)
				require.True(t, ok)
				assert.GreaterOrEqual(t, m.PowerWatts.Reading, 0.0)
				assert.GreaterOrEqual(t, m.EnergykWh.Reading, 0.0)
			},
		},
		{
			name: "GetPERackPDU fails for a non-existent PDU",
			call: func(ctx context.Context, c redfish.Client) (any, error) {
				return c.GetPERackPDU(ctx, "nonexistent")
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			client := newTestClient(t)

			require.NoError(t, client.Login(ctx))
			t.Cleanup(func() { assert.NoError(t, client.Close(ctx)) })

			got, err := tc.call(ctx, client)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			if tc.want != nil {
				tc.want(t, got)
			}
		})
	}
}

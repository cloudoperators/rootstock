// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package snmp

import (
	"context"
	"errors"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/cloudoperators/rootstock/internal/manager"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/pkg/log"
)

// fakeClient is a stub Client whose response and error are selected by the
// module query parameter of the requested path.
type fakeClient struct {
	responses map[string][]byte
	errs      map[string]error
}

func (f *fakeClient) GetMetrics(_ context.Context, path string) ([]byte, error) {
	module := moduleOf(path)
	if err := f.errs[module]; err != nil {
		return nil, err
	}

	return f.responses[module], nil
}

// moduleOf extracts the value of the module query parameter from a probe path.
func moduleOf(path string) string {
	_, after, found := strings.Cut(path, "module=")
	if !found {
		return ""
	}

	return after
}

const panduitExposition = `# HELP pduName A string identifying the PDU.
# TYPE pduName gauge
pduName{pduName="Red-1",pduNumber="1"} 1
# HELP system_uptime The uptime.
# TYPE system_uptime gauge
system_uptime 7.8e+08
`

func TestScrapeAll(t *testing.T) {
	tests := []struct {
		name      string
		responses map[string][]byte
		errs      map[string]error
		// wantKeys are the metric keys expected in the result, order-independent.
		wantKeys []string
		wantLen  int
		wantErr  bool
	}{
		{
			name: "parses panduit exposition into metrics",
			responses: map[string][]byte{
				"panduit": []byte(panduitExposition),
				"pdu":     []byte(""),
			},
			wantKeys: []string{"pduName", "system_uptime"},
			wantLen:  2,
			wantErr:  false,
		},
		{
			name: "empty panduit body yields no metrics",
			responses: map[string][]byte{
				"panduit": []byte(""),
				"pdu":     []byte(""),
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name: "errors when panduit retrieval fails",
			errs: map[string]error{
				"panduit": errors.New("boom"),
			},
			wantErr: true,
		},
		{
			name: "errors when pdu retrieval fails",
			responses: map[string][]byte{
				"panduit": []byte(panduitExposition),
			},
			errs: map[string]error{
				"pdu": errors.New("boom"),
			},
			wantErr: true,
		},
		{
			name: "errors on malformed exposition",
			responses: map[string][]byte{
				"panduit": []byte("this is not { valid exposition"),
				"pdu":     []byte(""),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeClient{responses: tt.responses, errs: tt.errs}
			job := manager.ScrapeJob{IP: "1.2.3.4", Protocol: "snmp"}
			cache := metric.NewCache()

			got, err := scrapeAll(context.Background(), client, job, cache)

			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				assert.Empty(t, cache.GetAll())

				return
			}

			require.NoError(t, err)
			assert.Len(t, got, tt.wantLen)

			gotKeys := make([]string, 0, len(got))
			for _, m := range got {
				gotKeys = append(gotKeys, m.Read().Key)
			}

			assert.ElementsMatch(t, tt.wantKeys, gotKeys)

			// scrapeAll upserts every returned metric into the cache.
			assert.Len(t, cache.GetAll(), tt.wantLen)
		})
	}
}

func TestScrapeAllParsesLabelsAndValues(t *testing.T) {
	client := &fakeClient{responses: map[string][]byte{
		"panduit": []byte(panduitExposition),
		"pdu":     []byte(""),
	}}

	got, err := scrapeAll(context.Background(), client, manager.ScrapeJob{IP: "1.2.3.4"}, metric.NewCache())
	require.NoError(t, err)

	byKey := make(map[string]metric.ReadMetric, len(got))
	for _, m := range got {
		byKey[m.Read().Key] = m.Read()
	}

	name, ok := byKey["pduName"]
	require.True(t, ok)
	assert.InDelta(t, 1.0, name.Value, 0)
	assert.Equal(t, "Red-1", name.Labels["pduName"])
	assert.Equal(t, "1", name.Labels["pduNumber"])

	uptime, ok := byKey["system_uptime"]
	require.True(t, ok)
	assert.InDelta(t, 7.8e+08, uptime.Value, 0)
}

func TestNewScraperPropagatesScrapeError(t *testing.T) {
	// NewScraper builds a real client targeting https://<job.IP>. Pointing it at
	// an unreachable address exercises the error path without a live exporter:
	// scrapeAll fails and the scraper must surface the error (and not panic or
	// block on the channel).
	out := make(chan []metric.Metric, 1)
	scrape := NewScraper(log.Default(), metric.NewCache(), out)

	code, err := scrape(t.Context(), manager.ScrapeJob{IP: "127.0.0.1:1"})

	require.Error(t, err)
	assert.Equal(t, 0, code)

	select {
	case <-out:
		t.Fatal("no metrics should be published on error")
	default:
	}
}

func TestNewScraperInvalidURL(t *testing.T) {
	out := make(chan []metric.Metric, 1)
	scrape := NewScraper(log.Default(), metric.NewCache(), out)

	// A control character in the IP makes url.Parse fail inside the scraper.
	_, err := scrape(context.Background(), manager.ScrapeJob{IP: "\x7f"})
	assert.Error(t, err)
}

func TestSampleValue(t *testing.T) {
	gauge := 1.5
	counter := 2.5
	untyped := 3.5

	tests := []struct {
		name    string
		metric  *dto.Metric
		wantVal float64
		wantOK  bool
	}{
		{name: "gauge", metric: &dto.Metric{Gauge: &dto.Gauge{Value: &gauge}}, wantVal: gauge, wantOK: true},
		{name: "counter", metric: &dto.Metric{Counter: &dto.Counter{Value: &counter}}, wantVal: counter, wantOK: true},
		{name: "untyped", metric: &dto.Metric{Untyped: &dto.Untyped{Value: &untyped}}, wantVal: untyped, wantOK: true},
		{name: "unset", metric: &dto.Metric{}, wantVal: 0, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val, ok := sampleValue(tt.metric)
			assert.Equal(t, tt.wantOK, ok)
			assert.InDelta(t, tt.wantVal, val, 0)
		})
	}
}

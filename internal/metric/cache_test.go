// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestMetric(value float64) *metric {
	m := &metric{
		Key:    "a",
		Help:   "help",
		Value:  value,
		Type:   Gauge,
		Labels: map[string]string{"pdu_id": "1"},
	}
	m.desc = prometheus.NewDesc(m.Key, m.Help, nil, m.Labels)

	return m
}

func TestMetricCacheCreate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		seed     []*metric
		metric   *metric
		wantErr  string
		errKeyFn func(*metric) string
	}{
		{
			name:   "creates a new metric",
			metric: newTestMetric(1),
		},
		{
			name:     "rejects a duplicate key",
			seed:     []*metric{newTestMetric(1)},
			metric:   newTestMetric(2),
			wantErr:  ErrMetricExists,
			errKeyFn: (*metric).ID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := NewCache()
			for _, m := range tt.seed {
				require.NoError(t, c.Create(m))
			}

			err := c.Create(tt.metric)

			if tt.wantErr != "" {
				require.EqualError(t, err, fmt.Sprintf(tt.wantErr, tt.errKeyFn(tt.metric)))

				return
			}

			require.NoError(t, err)

			got, err := c.Get(tt.metric.ID())
			require.NoError(t, err)
			assert.Same(t, tt.metric, got)
		})
	}
}

func TestMetricCacheUpdate(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)
	seeded := newTestMetric(1)

	tests := []struct {
		name          string
		seed          []*metric
		key           string
		value         float64
		timestamp     time.Time
		wantErr       string
		wantValue     float64
		wantTimestamp time.Time
	}{
		{
			name:          "updates value and timestamp of existing metric",
			seed:          []*metric{seeded},
			key:           seeded.ID(),
			value:         42.5,
			timestamp:     fixedTime,
			wantValue:     42.5,
			wantTimestamp: fixedTime,
		},
		{
			name:    "returns not found for missing key",
			key:     "missing",
			value:   1,
			wantErr: ErrMetricNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := NewCache()
			for _, m := range tt.seed {
				require.NoError(t, c.Create(m))
			}

			err := c.Update(tt.key, tt.value, tt.timestamp)

			if tt.wantErr != "" {
				require.EqualError(t, err, fmt.Sprintf(tt.wantErr, tt.key))

				return
			}

			require.NoError(t, err)

			got, err := c.Get(tt.key)
			require.NoError(t, err)

			read := got.Read()
			assert.InDelta(t, tt.wantValue, read.Value, 0)
			assert.Equal(t, tt.wantTimestamp, read.Timestamp)
		})
	}
}

func TestMetricCacheUpdatePreservesImmutableFields(t *testing.T) {
	t.Parallel()

	c := NewCache()
	original := &metric{
		Key:    "a",
		Help:   "the help text",
		Value:  1,
		Type:   Gauge,
		Labels: map[string]string{"pdu_id": "1"},
	}
	require.NoError(t, c.Create(original))

	require.NoError(t, c.Update(original.ID(), 99, time.Unix(5, 0)))

	got, err := c.Get(original.ID())
	require.NoError(t, err)

	read := got.Read()
	assert.Equal(t, "a", read.Key)
	assert.Equal(t, "the help text", read.Help)
	assert.Equal(t, Gauge, read.Type)
	assert.Equal(t, map[string]string{"pdu_id": "1"}, read.Labels)
}

func TestMetricCacheGet(t *testing.T) {
	t.Parallel()

	seeded := newTestMetric(1)

	tests := []struct {
		name    string
		seed    []*metric
		key     string
		want    *metric
		wantErr string
	}{
		{
			name: "returns an existing metric",
			seed: []*metric{seeded},
			key:  seeded.ID(),
			want: seeded,
		},
		{
			name:    "returns not found for missing key",
			key:     "missing",
			wantErr: ErrMetricNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := NewCache()
			for _, m := range tt.seed {
				require.NoError(t, c.Create(m))
			}

			got, err := c.Get(tt.key)

			if tt.wantErr != "" {
				require.EqualError(t, err, fmt.Sprintf(tt.wantErr, tt.key))
				assert.Nil(t, got)

				return
			}

			require.NoError(t, err)
			assert.Same(t, tt.want, got)
		})
	}
}

func TestMetricCacheDelete(t *testing.T) {
	t.Parallel()

	seeded := newTestMetric(1)

	tests := []struct {
		name    string
		seed    []*metric
		key     string
		wantErr string
	}{
		{
			name: "deletes an existing metric",
			seed: []*metric{seeded},
			key:  seeded.ID(),
		},
		{
			name:    "returns not found for missing key",
			key:     "missing",
			wantErr: ErrMetricNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := NewCache()
			for _, m := range tt.seed {
				require.NoError(t, c.Create(m))
			}

			err := c.Delete(tt.key)

			if tt.wantErr != "" {
				require.EqualError(t, err, fmt.Sprintf(tt.wantErr, tt.key))

				return
			}

			require.NoError(t, err)

			_, err = c.Get(tt.key)
			require.EqualError(t, err, fmt.Sprintf(ErrMetricNotFound, tt.key))
		})
	}
}

// TestMetricCacheConcurrency exercises the async-update vs. scrape pattern: writers
// call Update on a shared cached metric while readers snapshot all metrics via GetAll.
// Thread safety is ensured by the cache, so both paths go through its lock. Run
// under `go test -race` to surface data races.
func TestMetricCacheConcurrency(t *testing.T) {
	t.Parallel()

	c := NewCache()
	seeded := newTestMetric(0)
	require.NoError(t, c.Create(seeded))

	key := seeded.ID()

	const (
		writers    = 8
		readers    = 8
		iterations = 500
	)

	var wg sync.WaitGroup

	wg.Add(writers + readers)

	for i := range writers {
		go func(id int) {
			defer wg.Done()

			for j := range iterations {
				assert.NoError(t, c.Update(key, float64(id*iterations+j), time.Now()))
			}
		}(i)
	}

	for range readers {
		go func() {
			defer wg.Done()

			for range iterations {
				// GetAll snapshots the map under the cache's read lock, serializing
				// against concurrent Update calls.
				all := c.GetAll()
				assert.Contains(t, all, key)
			}
		}()
	}

	wg.Wait()
}

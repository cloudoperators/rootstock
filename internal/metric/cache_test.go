// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package metric

import (
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetCacheReturnsSingleton(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		calls int
	}{
		{name: "single call returns a non-nil cache", calls: 1},
		{name: "repeated calls return the same instance", calls: 5},
		{name: "concurrent calls return the same instance", calls: 50},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := GetCache()
			require.NotNil(t, want)

			got := make([]Cache, tt.calls)

			var wg sync.WaitGroup

			wg.Add(tt.calls)

			for i := range tt.calls {
				go func() {
					defer wg.Done()

					got[i] = GetCache()
				}()
			}

			wg.Wait()

			for _, c := range got {
				assert.Same(t, want, c)
			}
		})
	}
}

func TestNewCacheIsIsolated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		upserts int
	}{
		{name: "new cache starts empty", upserts: 0},
		{name: "writes do not leak into other caches", upserts: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := NewCache()
			other := NewCache()

			require.NotNil(t, c)
			assert.NotSame(t, GetCache(), c)
			assert.NotSame(t, other, c)

			for range tt.upserts {
				c.Upsert(New("isolated_metric", map[string]string{"a": "b"}, 1, Gauge, "help", nil, nil))
			}

			assert.Len(t, c.GetAll(), tt.upserts)
			assert.Empty(t, other.GetAll())
		})
	}
}

func TestMetricCacheUpsert(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)
	seeded := newTestMetric("the help text", 1, time.Time{})

	tests := []struct {
		name   string
		seed   []*metric
		update *metric
		want   ReadMetric
		// wantSeedKept distinguishes in-place mutation from storing update.
		wantSeedKept bool
	}{
		{
			name:   "stores a new metric when key is absent",
			update: newTestMetric("help", 1, fixedTime),
			want: ReadMetric{
				Key:       "a",
				Labels:    map[string]string{"pdu_id": "1"},
				Value:     1,
				Help:      "help",
				Type:      Gauge,
				Timestamp: fixedTime,
			},
		},
		{
			name:   "updates value and timestamp but keeps immutable fields of existing metric",
			seed:   []*metric{seeded},
			update: newTestMetric("help", 42.5, fixedTime),
			want: ReadMetric{
				Key:       "a",
				Labels:    map[string]string{"pdu_id": "1"},
				Value:     42.5,
				Help:      "the help text",
				Type:      Gauge,
				Timestamp: fixedTime,
			},
			wantSeedKept: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newCacheWith(t, tt.seed...)

			c.Upsert(tt.update)

			got, err := c.Get(tt.update.ID())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Read())

			if tt.wantSeedKept {
				assert.Same(t, tt.seed[0], got)
			} else {
				assert.Same(t, tt.update, got)
			}
		})
	}
}

func TestMetricCacheGet(t *testing.T) {
	t.Parallel()

	seeded := newTestMetric("help", 1, time.Time{})

	tests := []struct {
		name    string
		seed    []*metric
		key     ID
		want    *metric
		wantErr error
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

			c := newCacheWith(t, tt.seed...)

			got, err := c.Get(tt.key)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Contains(t, err.Error(), string(tt.key))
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

	seeded := newTestMetric("help", 1, time.Time{})

	tests := []struct {
		name    string
		seed    []*metric
		key     ID
		wantErr error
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

			c := newCacheWith(t, tt.seed...)

			err := c.Delete(tt.key)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)

			_, err = c.Get(tt.key)
			require.ErrorIs(t, err, ErrMetricNotFound)
		})
	}
}

// Run under -race: writers Upsert a shared metric while readers snapshot via GetAll.
func TestMetricCacheConcurrency(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		writers    int
		readers    int
		iterations int
	}{
		{name: "single writer and reader", writers: 1, readers: 1, iterations: 500},
		{name: "many writers and readers", writers: 8, readers: 8, iterations: 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			seeded := newTestMetric("help", 0, time.Time{})
			c := newCacheWith(t, seeded)

			var wg sync.WaitGroup

			wg.Add(tt.writers + tt.readers)

			for id := range tt.writers {
				go func() {
					defer wg.Done()

					for j := range tt.iterations {
						c.Upsert(newTestMetric("help", float64(id*tt.iterations+j), time.Now()))
					}
				}()
			}

			for range tt.readers {
				go func() {
					defer wg.Done()

					for range tt.iterations {
						assert.Contains(t, c.GetAll(), seeded.ID())
					}
				}()
			}

			wg.Wait()
		})
	}
}

func newTestMetric(help string, value float64, timestamp time.Time) *metric {
	m := &metric{
		Key:       "a",
		Help:      help,
		Value:     value,
		Type:      Gauge,
		Labels:    map[string]string{"pdu_id": "1"},
		Timestamp: timestamp,
	}
	m.desc = prometheus.NewDesc(m.Key, m.Help, nil, m.Labels)

	return m
}

func newCacheWith(t *testing.T, seed ...*metric) *cache {
	t.Helper()

	c := &cache{data: make(map[ID]Metric)}
	for _, m := range seed {
		c.Upsert(m)
	}

	return c
}

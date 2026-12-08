// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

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

// newTestMetricAt builds a test metric carrying an explicit value and timestamp,
// used to drive updates through Upsert.
func newTestMetricAt(value float64, timestamp time.Time) *metric {
	m := newTestMetric(value)
	m.Timestamp = timestamp

	return m
}

func TestMetricCacheUpsertCreates(t *testing.T) {
	t.Parallel()

	c := NewCache()
	m := newTestMetric(1)

	c.Upsert(m)

	got, err := c.Get(m.ID())
	require.NoError(t, err)
	assert.Same(t, m, got)
}

func TestMetricCacheUpsertUpdates(t *testing.T) {
	t.Parallel()

	fixedTime := time.Date(2024, 7, 22, 0, 11, 19, 0, time.UTC)

	tests := []struct {
		name          string
		seed          []*metric
		update        *metric
		wantValue     float64
		wantTimestamp time.Time
		// wantSameAsSeed asserts the stored metric is still the seeded pointer,
		// i.e. Upsert mutated the existing entry rather than replacing it.
		wantSameAsSeed bool
	}{
		{
			name:           "updates value and timestamp of existing metric",
			seed:           []*metric{newTestMetric(1)},
			update:         newTestMetricAt(42.5, fixedTime),
			wantValue:      42.5,
			wantTimestamp:  fixedTime,
			wantSameAsSeed: true,
		},
		{
			name:          "stores a new metric when key is absent",
			update:        newTestMetricAt(1, fixedTime),
			wantValue:     1,
			wantTimestamp: fixedTime,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := NewCache()
			for _, m := range tt.seed {
				c.Upsert(m)
			}

			c.Upsert(tt.update)

			got, err := c.Get(tt.update.ID())
			require.NoError(t, err)

			read := got.Read()
			assert.InDelta(t, tt.wantValue, read.Value, 0)
			assert.Equal(t, tt.wantTimestamp, read.Timestamp)

			if tt.wantSameAsSeed {
				// Upsert must mutate the existing stored metric in place.
				assert.Same(t, tt.seed[0], got)
			}
		})
	}
}

func TestMetricCacheUpsertPreservesImmutableFields(t *testing.T) {
	t.Parallel()

	c := NewCache()
	original := &metric{
		Key:    "a",
		Help:   "the help text",
		Value:  1,
		Type:   Gauge,
		Labels: map[string]string{"pdu_id": "1"},
	}
	c.Upsert(original)

	c.Upsert(newTestMetricAt(99, time.Unix(5, 0)))

	got, err := c.Get(original.ID())
	require.NoError(t, err)

	read := got.Read()
	assert.Equal(t, "a", read.Key)
	assert.Equal(t, "the help text", read.Help)
	assert.Equal(t, Gauge, read.Type)
	assert.Equal(t, map[string]string{"pdu_id": "1"}, read.Labels)
	assert.InDelta(t, 99.0, read.Value, 0)
	assert.Equal(t, time.Unix(5, 0), read.Timestamp)
}

func TestMetricCacheGet(t *testing.T) {
	t.Parallel()

	seeded := newTestMetric(1)

	tests := []struct {
		name    string
		seed    []*metric
		key     ID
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
				c.Upsert(m)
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
		key     ID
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
				c.Upsert(m)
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
// call Upsert on a shared cached metric while readers snapshot all metrics via GetAll.
// Thread safety is ensured by the cache, so both paths go through its lock. Run
// under `go test -race` to surface data races.
func TestMetricCacheConcurrency(t *testing.T) {
	t.Parallel()

	c := NewCache()
	seeded := newTestMetric(0)
	c.Upsert(seeded)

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
				c.Upsert(newTestMetricAt(float64(id*iterations+j), time.Now()))
			}
		}(i)
	}

	for range readers {
		go func() {
			defer wg.Done()

			for range iterations {
				// GetAll snapshots the map under the cache's read lock, serializing
				// against concurrent Upsert calls.
				all := c.GetAll()
				assert.Contains(t, all, key)
			}
		}()
	}

	wg.Wait()
}

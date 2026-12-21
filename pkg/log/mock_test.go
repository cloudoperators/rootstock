// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockLogger(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		level        Level
		logFn        func(l MockFullInterface)
		wantContains string
		wantMissing  string
	}{
		{name: "debug", level: DebugLvl, logFn: func(l MockFullInterface) { l.Debug("msg") }, wantContains: "msg"},
		{name: "info", level: InfoLvl, logFn: func(l MockFullInterface) { l.Info("msg") }, wantContains: "msg"},
		{name: "warn", level: WarnLvl, logFn: func(l MockFullInterface) { l.Warn("msg") }, wantContains: "msg"},
		{name: "error", level: ErrorLvl, logFn: func(l MockFullInterface) { l.Error("msg") }, wantContains: "msg"},
		{
			name:        "other level is not reported",
			level:       ErrorLvl,
			logFn:       func(l MockFullInterface) { l.Info("info-msg") },
			wantMissing: "info-msg",
		},
		{
			name:  "unsupported level reads nothing",
			level: Level(99),
			logFn: func(l MockFullInterface) { l.Info("info-msg") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ml := NewMockLogger(WithLevel(DebugLvl.String()), SetStacktrace(false))

			tt.logFn(ml)
			ml.SortByType()

			if tt.wantContains != "" {
				assert.True(t, ml.Contains(tt.level, tt.wantContains), "entries: %v", ml.ReadByType(tt.level))
				assert.Contains(t, ml.ReadAllString(), tt.wantContains)
			}

			if tt.wantMissing != "" {
				assert.False(t, ml.Contains(tt.level, tt.wantMissing))
			}

			if tt.wantContains == "" {
				assert.Empty(t, ml.ReadByType(tt.level))
			}
		})
	}
}

func TestMockTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		writes         []string
		wantAll        string
		wantNumEntries int
	}{
		{name: "empty", wantAll: ""},
		{name: "single entry", writes: []string{"one"}, wantAll: "one", wantNumEntries: 1},
		{name: "entries joined by newline", writes: []string{"one", "two"}, wantAll: "one\ntwo", wantNumEntries: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			target := newMockTarget()
			for _, w := range tt.writes {
				n, err := target.Write([]byte(w))
				require.NoError(t, err)
				assert.Equal(t, len(w), n)
			}

			assert.Equal(t, tt.wantAll, target.ReadAllString())
			assert.Equal(t, []byte(tt.wantAll), target.ReadAll())
			assert.Len(t, target.Read(), tt.wantNumEntries)
			assert.Len(t, target.ReadString(), tt.wantNumEntries)
			assert.NoError(t, target.Sync())
		})
	}
}

func TestMockTargetReturnsCopies(t *testing.T) {
	t.Parallel()

	target := newMockTarget()
	written := []byte("original")
	_, err := target.Write(written)
	require.NoError(t, err)

	written[0] = 'X'
	target.Read()[0][0] = 'Y'

	assert.Equal(t, "original", target.ReadAllString())
}

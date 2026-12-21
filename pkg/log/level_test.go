// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLevelString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		level Level
		want  string
	}{
		{name: "debug", level: DebugLvl, want: "debug"},
		{name: "info", level: InfoLvl, want: "info"},
		{name: "warn", level: WarnLvl, want: "warn"},
		{name: "error", level: ErrorLvl, want: "error"},
		{name: "unsupported level", level: Level(99), want: "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.level.String())
		})
	}
}

func TestToLevel(t *testing.T) {
	tests := []struct {
		name        string
		rawLevel    string
		want        Level
		wantWarning bool
	}{
		{name: "debug by name", rawLevel: "debug", want: DebugLvl},
		{name: "info by name", rawLevel: "info", want: InfoLvl},
		{name: "warn by name", rawLevel: "warn", want: WarnLvl},
		{name: "error by name", rawLevel: "error", want: ErrorLvl},
		{name: "name is case insensitive", rawLevel: "DeBuG", want: DebugLvl},
		{name: "debug by number", rawLevel: "-1", want: DebugLvl},
		{name: "info by number", rawLevel: "0", want: InfoLvl},
		{name: "warn by number", rawLevel: "1", want: WarnLvl},
		{name: "error by number", rawLevel: "2", want: ErrorLvl},
		{name: "unknown falls back to info with warning", rawLevel: "verbose", want: InfoLvl, wantWarning: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := captureDefault(t)

			got := toLevel(tt.rawLevel)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantWarning, len(target.Read()) > 0, "warning logged")
		})
	}
}

func TestAllLevels(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"debug", "info", "warn", "error"}, AllLevels())
}

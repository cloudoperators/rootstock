// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Not parallel: these tests replace the package-wide Default logger.

func TestPackageLevelFunctions(t *testing.T) {
	tests := []struct {
		name      string
		logFn     func()
		wantLevel string
	}{
		{name: "Debug", logFn: func() { Debug("msg", "k", "v") }, wantLevel: "DEBUG"},
		{name: "Info", logFn: func() { Info("msg", "k", "v") }, wantLevel: "INFO"},
		{name: "Warn", logFn: func() { Warn("msg", "k", "v") }, wantLevel: "WARN"},
		{name: "Error", logFn: func() { Error("msg", "k", "v") }, wantLevel: "ERROR"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := captureDefault(t)

			tt.logFn()

			entry := decodeSingleEntry(t, target)
			assert.Equal(t, tt.wantLevel, entry["lvl"])
			assert.Equal(t, "msg", entry["msg"])
			assert.Equal(t, "v", entry["k"])

			caller := callerOf(entry)
			require.NotNil(t, caller, "caller attribute missing")
			assert.Equal(t, funcName(tt.logFn), caller[funcKey], "caller must be the call site, not the log package")
		})
	}
}

func TestSetDefaultLogger(t *testing.T) {
	tests := []struct {
		name     string
		options  []Option
		wantName string
	}{
		{name: "default options", wantName: defaultOptions.name},
		{name: "custom name", options: []Option{WithName("custom")}, wantName: "custom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := defaultLogger.Load()
			originalSlog := slog.Default()

			t.Cleanup(func() {
				defaultLogger.Store(original)
				slog.SetDefault(originalSlog)
			})

			SetDefaultLogger(tt.options...)

			got, ok := Default().(*logger)
			require.True(t, ok)
			assert.NotSame(t, original, got)
			assert.Equal(t, tt.wantName, got.options.name)
			assert.Same(t, got.slog, slog.Default(), "slog default must follow")
		})
	}
}

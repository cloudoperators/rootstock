// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package log

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// newTestLogger returns a JSON logger at debug level writing to an in-memory target.
func newTestLogger(t *testing.T, options ...Option) (*logger, *mockTarget) {
	t.Helper()

	target := newMockTarget()
	all := make([]Option, 0, len(options)+4)
	all = append(all,
		WithLevel(DebugLvl.String()),
		SetStacktrace(false),
		WithInfoTarget(target),
		WithErrorTarget(target),
	)

	return newLogger(applyOptions(append(all, options...))), target
}

// captureDefault installs a test logger as Default and restores the original on cleanup.
func captureDefault(t *testing.T, options ...Option) *mockTarget {
	t.Helper()

	original := defaultLogger.Load()

	t.Cleanup(func() { defaultLogger.Store(original) })

	l, target := newTestLogger(t, options...)
	defaultLogger.Store(l)

	return target
}

func decodeEntries(t *testing.T, target *mockTarget) []map[string]any {
	t.Helper()

	raw := target.Read()
	entries := make([]map[string]any, 0, len(raw))

	for _, line := range raw {
		var entry map[string]any
		require.NoError(t, json.Unmarshal(line, &entry), "log line is not JSON: %s", line)

		entries = append(entries, entry)
	}

	return entries
}

func decodeSingleEntry(t *testing.T, target *mockTarget) map[string]any {
	t.Helper()

	entries := decodeEntries(t, target)
	require.Len(t, entries, 1)

	return entries[0]
}

// callerOf returns the caller group of an entry, or nil if absent.
func callerOf(entry map[string]any) map[string]any {
	caller, _ := entry[callerGroup].(map[string]any)
	return caller
}

// funcName returns fn's name in the caller attribute format, e.g. "log.TestX.func1".
func funcName(fn any) string {
	return filepath.Base(runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name())
}

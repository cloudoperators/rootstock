// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoggerMethods(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	tests := []struct {
		name      string
		logFn     func(l FullInterface)
		wantLevel string
	}{
		{name: "Debug", logFn: func(l FullInterface) { l.Debug("msg", "k", "v") }, wantLevel: "DEBUG"},
		{name: "Info", logFn: func(l FullInterface) { l.Info("msg", "k", "v") }, wantLevel: "INFO"},
		{name: "Warn", logFn: func(l FullInterface) { l.Warn("msg", "k", "v") }, wantLevel: "WARN"},
		{name: "Error", logFn: func(l FullInterface) { l.Error("msg", "k", "v") }, wantLevel: "ERROR"},
		{name: "DebugContext", logFn: func(l FullInterface) { l.DebugContext(ctx, "msg", "k", "v") }, wantLevel: "DEBUG"},
		{name: "InfoContext", logFn: func(l FullInterface) { l.InfoContext(ctx, "msg", "k", "v") }, wantLevel: "INFO"},
		{name: "WarnContext", logFn: func(l FullInterface) { l.WarnContext(ctx, "msg", "k", "v") }, wantLevel: "WARN"},
		{name: "ErrorContext", logFn: func(l FullInterface) { l.ErrorContext(ctx, "msg", "k", "v") }, wantLevel: "ERROR"},
		{
			name:      "Log",
			logFn:     func(l FullInterface) { l.Log(ctx, slog.LevelWarn, "msg", "k", "v") },
			wantLevel: "WARN",
		},
		{
			name:      "LogAttrs",
			logFn:     func(l FullInterface) { l.LogAttrs(ctx, slog.LevelInfo, "msg", slog.String("k", "v")) },
			wantLevel: "INFO",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t)

			tt.logFn(l)

			entry := decodeSingleEntry(t, target)
			assert.Equal(t, tt.wantLevel, entry["lvl"])
			assert.Equal(t, "msg", entry["msg"])
			assert.Equal(t, "v", entry["k"])

			caller := callerOf(entry)
			require.NotNil(t, caller, "caller attribute missing")
			assert.Contains(t, caller[fileKey], "log/logger_test.go:")
			assert.Equal(t, funcName(tt.logFn), caller[funcKey])
		})
	}
}

func TestLoggerLevelFiltering(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		level     Level
		wantLevel []string
	}{
		{name: "debug logs everything", level: DebugLvl, wantLevel: []string{"DEBUG", "INFO", "WARN", "ERROR"}},
		{name: "info drops debug", level: InfoLvl, wantLevel: []string{"INFO", "WARN", "ERROR"}},
		{name: "warn drops debug and info", level: WarnLvl, wantLevel: []string{"WARN", "ERROR"}},
		{name: "error only logs errors", level: ErrorLvl, wantLevel: []string{"ERROR"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t, WithLevel(tt.level.String()))

			l.Debug("debug")
			l.Info("info")
			l.Warn("warn")
			l.Error("error")

			gotLevels := make([]string, 0, len(tt.wantLevel))

			for _, entry := range decodeEntries(t, target) {
				lvl, _ := entry["lvl"].(string)
				gotLevels = append(gotLevels, lvl)
			}

			assert.Equal(t, tt.wantLevel, gotLevels)
		})
	}
}

func TestLoggerDerivedKeepsHandlers(t *testing.T) {
	t.Parallel()

	ctx := AppendCtx(context.Background(), slog.String("request", "r-1"))

	tests := []struct {
		name      string
		derive    func(l FullInterface) FullInterface
		wantGroup string
		wantAttrs map[string]any
	}{
		{
			name:      "With",
			derive:    func(l FullInterface) FullInterface { return l.With("component", "auth") },
			wantAttrs: map[string]any{"component": "auth", "k": "v", "request": "r-1"},
		},
		{
			name:      "WithGroup",
			derive:    func(l FullInterface) FullInterface { return l.WithGroup("grp") },
			wantGroup: "grp",
			wantAttrs: map[string]any{"k": "v", "request": "r-1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t) //nolint:contextcheck // setup only, no request context involved

			tt.derive(l).InfoContext(ctx, "msg", "k", "v")

			attrs := decodeSingleEntry(t, target)
			if tt.wantGroup != "" {
				group, ok := attrs[tt.wantGroup].(map[string]any)
				require.True(t, ok, "group %q missing", tt.wantGroup)

				attrs = group
			}

			for key, want := range tt.wantAttrs {
				assert.Equal(t, want, attrs[key], key)
			}

			assert.NotNil(t, callerOf(attrs), "caller attribute missing")
		})
	}
}

func TestLoggerNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		options   []Option
		wantName  string
		wantLevel Level
	}{
		{
			name:      "inherits parent options",
			wantName:  "parent",
			wantLevel: WarnLvl,
		},
		{
			name:      "overrides parent options",
			options:   []Option{WithName("child"), WithLevel(DebugLvl.String())},
			wantName:  "child",
			wantLevel: DebugLvl,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			parent, _ := newTestLogger(t, WithName("parent"), WithLevel(WarnLvl.String()))

			child, ok := parent.New(tt.options...).(*logger)
			require.True(t, ok)

			assert.Equal(t, tt.wantName, child.options.name)
			assert.Equal(t, tt.wantLevel, Level(child.options.level))
			assert.Equal(t, "parent", parent.options.name, "parent must not be modified")
		})
	}
}

func TestLoggerCaller(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		options    []Option
		logFn      func(l FullInterface)
		wantCaller bool
	}{
		{
			name:       "enabled by default",
			logFn:      func(l FullInterface) { l.Info("msg") },
			wantCaller: true,
		},
		{
			name:    "disabled by WithoutCaller",
			options: []Option{WithoutCaller()},
			logFn:   func(l FullInterface) { l.Info("msg") },
		},
		{
			name:       "offset skips a wrapping function",
			options:    []Option{WithCallerOffset(1)},
			logFn:      func(l FullInterface) { logThroughWrapper(l) },
			wantCaller: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t, tt.options...)

			tt.logFn(l)

			caller := callerOf(decodeSingleEntry(t, target))
			if !tt.wantCaller {
				assert.Nil(t, caller)
				return
			}

			require.NotNil(t, caller)
			assert.Equal(t, funcName(tt.logFn), caller[funcKey])
		})
	}
}

func logThroughWrapper(l FullInterface) {
	l.Info("msg")
}

func TestLoggerStacktrace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		options        []Option
		logFn          func(l FullInterface)
		wantStacktrace bool
	}{
		{
			name:           "starts at the call site",
			logFn:          func(l FullInterface) { l.Error("msg") },
			wantStacktrace: true,
		},
		{
			name:           "starts at the call site through slog",
			logFn:          func(l FullInterface) { slog.New(l.Handler()).Error("msg") },
			wantStacktrace: true,
		},
		{
			name:           "offset skips a wrapping function",
			options:        []Option{WithCallerOffset(1)},
			logFn:          func(l FullInterface) { errorThroughWrapper(l) },
			wantStacktrace: true,
		},
		{
			name:  "omitted below error level",
			logFn: func(l FullInterface) { l.Warn("msg") },
		},
		{
			name:    "omitted when disabled",
			options: []Option{SetStacktrace(false)},
			logFn:   func(l FullInterface) { l.Error("msg") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t, append([]Option{SetStacktrace(true)}, tt.options...)...)

			tt.logFn(l)

			stacktrace, _ := decodeSingleEntry(t, target)["stacktrace"].(string)
			if !tt.wantStacktrace {
				assert.Empty(t, stacktrace)
				return
			}

			firstFrame, _, _ := strings.Cut(stacktrace, "\n")
			assert.Equal(t, funcName(tt.logFn), filepath.Base(firstFrame))
		})
	}
}

func errorThroughWrapper(l FullInterface) {
	l.Error("msg")
}

func TestLoggerNilContext(t *testing.T) {
	t.Parallel()

	l, target := newTestLogger(t)

	//nolint:staticcheck // nil context must not panic
	assert.NotPanics(t, func() { l.InfoContext(nil, "msg") })
	assert.Len(t, target.Read(), 1)
}

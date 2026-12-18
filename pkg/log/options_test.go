// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
)

func TestOptions(t *testing.T) {
	t.Parallel()

	target := newMockTarget()

	tests := []struct {
		name    string
		options []Option
		want    func(o *loggerOptions)
	}{
		{name: "defaults", want: func(*loggerOptions) {}},
		{
			name:    "WithLevel",
			options: []Option{WithLevel("debug")},
			want:    func(o *loggerOptions) { o.level = zapcore.DebugLevel },
		},
		{
			name:    "WithName",
			options: []Option{WithName("named")},
			want:    func(o *loggerOptions) { o.name = "named" },
		},
		{
			name:    "WithTimeFormat",
			options: []Option{WithTimeFormat("2006-01-02")},
			want:    func(o *loggerOptions) { o.timeFormat = "2006-01-02" },
		},
		{
			name:    "WithFormat text",
			options: []Option{WithFormat("text")},
			want:    func(o *loggerOptions) { o.jsonFormat = false },
		},
		{
			name:    "WithFormat json",
			options: []Option{WithFormat("text"), WithFormat("json")},
			want:    func(*loggerOptions) {},
		},
		{
			name:    "WithFormat unknown means json",
			options: []Option{WithFormat("text"), WithFormat("yaml")},
			want:    func(*loggerOptions) {},
		},
		{
			name:    "WithoutCaller",
			options: []Option{WithoutCaller()},
			want:    func(o *loggerOptions) { o.addCaller = false },
		},
		{
			name:    "SetStacktrace",
			options: []Option{SetStacktrace(false)},
			want:    func(o *loggerOptions) { o.addStacktrace = false },
		},
		{
			name:    "WithCallerOffset",
			options: []Option{WithCallerOffset(2)},
			want:    func(o *loggerOptions) { o.callerOffset = 2 },
		},
		{
			name:    "WithInfoTarget",
			options: []Option{WithInfoTarget(target)},
			want:    func(o *loggerOptions) { o.infoTarget = target },
		},
		{
			name:    "WithErrorTarget",
			options: []Option{WithErrorTarget(target)},
			want:    func(o *loggerOptions) { o.errTarget = target },
		},
		{
			name:    "WithAdditionalTargets",
			options: []Option{WithAdditionalTargets(target, target)},
			want:    func(o *loggerOptions) { o.addTarget = []zapcore.WriteSyncer{target, target} },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := defaultOptions.deepCopy()
			tt.want(want)

			assert.Equal(t, want, applyOptions(tt.options))
		})
	}
}

func TestApplyOptionsDoesNotMutateDefaults(t *testing.T) {
	t.Parallel()

	before := *defaultOptions.deepCopy()

	applyOptions([]Option{WithName("changed"), WithAdditionalTargets(newMockTarget())})

	assert.Equal(t, before, defaultOptions)
}

func TestDeepCopy(t *testing.T) {
	t.Parallel()

	original := &loggerOptions{name: "original", addTarget: []zapcore.WriteSyncer{newMockTarget()}}

	copied := original.deepCopy()
	copied.name = "copied"
	copied.addTarget[0] = newMockTarget()

	assert.Equal(t, "original", original.name)
	assert.NotSame(t, original.addTarget[0], copied.addTarget[0], "targets slice must not be shared")
}

func TestOutputFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		format   string
		wantJSON bool
	}{
		{name: "json", format: "json", wantJSON: true},
		{name: "text", format: "text", wantJSON: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t, WithFormat(tt.format))

			l.Info("msg")

			lines := target.Read()
			require.Len(t, lines, 1)
			assert.Equal(t, tt.wantJSON, json.Valid(lines[0]))
			assert.Contains(t, string(lines[0]), "msg")
		})
	}
}

func TestOutputTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		logFn        func(l FullInterface)
		wantInfo     int
		wantError    int
		wantAdditive int
	}{
		{name: "info goes to info target", logFn: func(l FullInterface) { l.Info("msg") }, wantInfo: 1, wantAdditive: 1},
		{name: "warn goes to info target", logFn: func(l FullInterface) { l.Warn("msg") }, wantInfo: 1, wantAdditive: 1},
		{name: "error goes to error target", logFn: func(l FullInterface) { l.Error("msg") }, wantError: 1, wantAdditive: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			info, errs, additive := newMockTarget(), newMockTarget(), newMockTarget()
			l := newLogger(applyOptions([]Option{
				WithInfoTarget(info),
				WithErrorTarget(errs),
				WithAdditionalTargets(additive),
				SetStacktrace(false),
			}))

			tt.logFn(l)

			assert.Len(t, info.Read(), tt.wantInfo, "info target")
			assert.Len(t, errs.Read(), tt.wantError, "error target")
			assert.Len(t, additive.Read(), tt.wantAdditive, "additional target")
		})
	}
}

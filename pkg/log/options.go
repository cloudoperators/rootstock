// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"os"
	"time"

	"go.uber.org/zap/zapcore"
)

// WriteSyncer is an [io.Writer] that can flush buffered data, e.g. *[os.File].
type WriteSyncer interface {
	zapcore.WriteSyncer
}

// Option configures a logger.
type Option func(*loggerOptions)

type loggerOptions struct {
	level         zapcore.Level
	name          string
	timeFormat    string
	jsonFormat    bool
	addCaller     bool
	callerOffset  int
	addStacktrace bool
	infoTarget    zapcore.WriteSyncer
	errTarget     zapcore.WriteSyncer
	addTarget     []zapcore.WriteSyncer
}

var defaultOptions = loggerOptions{
	level:         zapcore.InfoLevel,
	name:          "default",
	timeFormat:    time.RFC3339,
	jsonFormat:    true,
	addCaller:     true,
	addStacktrace: true,
	infoTarget:    os.Stdout,
	errTarget:     os.Stderr,
}

func applyOptions(options []Option) *loggerOptions {
	o := defaultOptions.deepCopy()
	for _, option := range options {
		option(o)
	}

	return o
}

func (o *loggerOptions) deepCopy() *loggerOptions {
	r := *o
	r.addTarget = append([]zapcore.WriteSyncer(nil), o.addTarget...)

	return &r
}

// WithLevel sets the log level by name or numeric value.
func WithLevel(l string) Option {
	return func(o *loggerOptions) {
		o.level = zapcore.Level(toLevel(l))
	}
}

// WithName sets the logger name.
func WithName(name string) Option {
	return func(o *loggerOptions) {
		o.name = name
	}
}

// WithTimeFormat sets the time layout.
func WithTimeFormat(layout string) Option {
	return func(o *loggerOptions) {
		o.timeFormat = layout
	}
}

// WithFormat selects "json" or "text" output; anything else means json.
func WithFormat(f string) Option {
	return func(o *loggerOptions) {
		o.jsonFormat = format(f) != formatText
	}
}

// WithoutCaller omits the caller attribute.
func WithoutCaller() Option {
	return func(o *loggerOptions) {
		o.addCaller = false
	}
}

// SetStacktrace toggles stacktraces.
func SetStacktrace(enabled bool) Option {
	return func(o *loggerOptions) {
		o.addStacktrace = enabled
	}
}

// WithCallerOffset skips i additional frames when resolving the caller, for wrapping loggers.
func WithCallerOffset(i int) Option {
	return func(o *loggerOptions) {
		o.callerOffset = i
	}
}

// WithInfoTarget sets the target for entries below error level.
func WithInfoTarget(target WriteSyncer) Option {
	return func(o *loggerOptions) {
		o.infoTarget = target
	}
}

// WithErrorTarget sets the target for error entries.
func WithErrorTarget(target WriteSyncer) Option {
	return func(o *loggerOptions) {
		o.errTarget = target
	}
}

// WithAdditionalTargets sets targets that receive all entries.
func WithAdditionalTargets(targets ...WriteSyncer) Option {
	at := make([]zapcore.WriteSyncer, 0, len(targets))
	for _, t := range targets {
		at = append(at, t)
	}

	return func(o *loggerOptions) {
		o.addTarget = at
	}
}

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"log"
	"log/slog"
	"sync/atomic"
)

var defaultLogger atomic.Pointer[logger]

//nolint:gochecknoinits // guarantees a usable Default logger before any configuration
func init() {
	defaultLogger.Store(newLogger(defaultOptions.deepCopy()))
}

// Default returns the current default logger. Safe for concurrent use.
func Default() FullInterface {
	return defaultLogger.Load()
}

// SetDefaultLogger replaces the default logger and the slog default. Safe for concurrent use.
func SetDefaultLogger(options ...Option) {
	l := newLogger(applyOptions(options))
	defaultLogger.Store(l)
	log.SetFlags(stdlogFlags(&l.options))
	slog.SetDefault(l.slog)
	l.logOptions("default logger configured")
}

// stdlogFlags returns standard log flags that make [slog.SetDefault] record call sites only if the caller is enabled.
func stdlogFlags(o *loggerOptions) int {
	flags := log.Flags() &^ (log.Lshortfile | log.Llongfile)
	if o.addCaller {
		flags |= log.Lshortfile
	}

	return flags
}

// Debug logs on the default logger.
func Debug(msg string, args ...any) {
	defaultLogger.Load().log(context.Background(), slog.LevelDebug, msg, args...)
}

// Info logs on the default logger.
func Info(msg string, args ...any) {
	defaultLogger.Load().log(context.Background(), slog.LevelInfo, msg, args...)
}

// Warn logs on the default logger.
func Warn(msg string, args ...any) {
	defaultLogger.Load().log(context.Background(), slog.LevelWarn, msg, args...)
}

// Error logs on the default logger.
func Error(msg string, args ...any) {
	defaultLogger.Load().log(context.Background(), slog.LevelError, msg, args...)
}

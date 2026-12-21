// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"log/slog"
)

// MinInterface is the logging surface consumers should depend on.
type MinInterface interface {
	// Info logs with optional key-value pairs for additional information.
	Info(msg string, args ...any)
	// Error logs with optional key-value pairs for additional information.
	Error(msg string, args ...any)
	// Warn logs with optional key-value pairs for additional information.
	Warn(msg string, args ...any)
	// Debug logs with optional key-value pairs for additional information.
	Debug(msg string, args ...any)
	// Log logs with context, level, message, and optional key-value pairs for additional information.
	Log(ctx context.Context, level slog.Level, msg string, args ...any)
	// LogAttrs logs with context, level, message, and optional attributes for additional information.
	LogAttrs(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr)
}

type contextInterface interface {
	// InfoContext logs with context and optional key-value pairs for additional information.
	InfoContext(ctx context.Context, msg string, args ...any)
	// ErrorContext logs with context and optional key-value pairs for additional information.
	ErrorContext(ctx context.Context, msg string, args ...any)
	// WarnContext logs with context and optional key-value pairs for additional information.
	WarnContext(ctx context.Context, msg string, args ...any)
	// DebugContext logs with context and optional key-value pairs for additional information.
	DebugContext(ctx context.Context, msg string, args ...any)
}

// FullInterface is the complete logger, including context-aware and derivation methods.
type FullInterface interface {
	MinInterface
	contextInterface

	// Enabled checks if the logger is enabled for the given context and level.
	Enabled(ctx context.Context, level slog.Level) bool
	// Handler returns the slog.Handler used by the logger.
	Handler() slog.Handler
	// With returns a new logger with the given key-value pairs.
	With(args ...any) FullInterface
	// WithGroup returns a new logger with the given group name.
	WithGroup(name string) FullInterface
	// Sync flushes any buffered log entries to the underlying output.
	Sync()
	// New returns a child logger from the existing logger interface.
	New(options ...Option) FullInterface
}

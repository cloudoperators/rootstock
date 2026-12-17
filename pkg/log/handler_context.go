// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"log/slog"
)

type ctxKey string

const contextKey ctxKey = "slog"

// contextHandler adds attributes stored via AppendCtx to each record.
type contextHandler struct {
	slog.Handler
}

//nolint:gocritic // implements slog.Handler signature
func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if attrs, ok := ctx.Value(contextKey).([]slog.Attr); ok {
		r.AddAttrs(attrs...)
	}

	return h.Handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
	return &contextHandler{Handler: h.Handler.WithGroup(name)}
}

// AppendCtx returns a context whose log records include attr.
func AppendCtx(parent context.Context, attr slog.Attr) context.Context {
	if parent == nil {
		parent = context.Background()
	}

	if v, ok := parent.Value(contextKey).([]slog.Attr); ok {
		// Copy so sibling contexts derived from parent do not share a backing array.
		attrs := make([]slog.Attr, 0, len(v)+1)
		attrs = append(attrs, v...)

		return context.WithValue(parent, contextKey, append(attrs, attr))
	}

	return context.WithValue(parent, contextKey, []slog.Attr{attr})
}

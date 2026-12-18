// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAppendCtx(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		buildCtx  func() context.Context
		wantAttrs map[string]any
	}{
		{
			name: "single attribute",
			buildCtx: func() context.Context {
				return AppendCtx(context.Background(), slog.String("request", "r-1"))
			},
			wantAttrs: map[string]any{"request": "r-1"},
		},
		{
			name: "multiple attributes",
			buildCtx: func() context.Context {
				ctx := AppendCtx(context.Background(), slog.String("user", "alice"))
				return AppendCtx(ctx, slog.String("tenant", "acme"))
			},
			wantAttrs: map[string]any{"user": "alice", "tenant": "acme"},
		},
		{
			name: "variadic attributes in one call",
			buildCtx: func() context.Context {
				return AppendCtx(context.Background(), slog.String("user", "alice"), slog.Int("id", 7))
			},
			wantAttrs: map[string]any{"user": "alice", "id": float64(7)},
		},
		{
			name: "no attributes keeps existing",
			buildCtx: func() context.Context {
				ctx := AppendCtx(context.Background(), slog.String("user", "alice"))
				return AppendCtx(ctx)
			},
			wantAttrs: map[string]any{"user": "alice"},
		},
		{
			name: "nil parent without attributes",
			buildCtx: func() context.Context {
				//nolint:staticcheck // nil parent must fall back to background
				return AppendCtx(nil)
			},
			wantAttrs: map[string]any{},
		},
		{
			name: "nil parent",
			buildCtx: func() context.Context {
				//nolint:staticcheck // nil parent must fall back to background
				return AppendCtx(nil, slog.String("key", "value"))
			},
			wantAttrs: map[string]any{"key": "value"},
		},
		{
			name: "siblings do not share attributes",
			buildCtx: func() context.Context {
				// Three attrs leave spare capacity, which a shared backing array would expose.
				parent := AppendCtx(context.Background(), slog.String("parent", "p"))
				parent = AppendCtx(parent, slog.String("second", "s"))
				parent = AppendCtx(parent, slog.String("third", "t"))

				_ = AppendCtx(parent, slog.String("sibling", "a"))

				return AppendCtx(parent, slog.String("chosen", "b"))
			},
			wantAttrs: map[string]any{"parent": "p", "chosen": "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, target := newTestLogger(t, WithoutCaller())

			l.InfoContext(tt.buildCtx(), "msg")

			entry := decodeSingleEntry(t, target)
			for key, want := range tt.wantAttrs {
				assert.Equal(t, want, entry[key], key)
			}

			assert.NotContains(t, entry, "sibling")
		})
	}
}

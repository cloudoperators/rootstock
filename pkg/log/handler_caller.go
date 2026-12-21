// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
)

const (
	callerGroup = "caller"
	funcKey     = "func"
	fileKey     = "file"
)

// callerHandler renders the record's PC as a caller group.
type callerHandler struct {
	slog.Handler
}

//nolint:gocritic // implements slog.Handler signature
func (h *callerHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.PC != 0 {
		r.AddAttrs(callerAttr(r.PC))
	}

	return h.Handler.Handle(ctx, r)
}

func (h *callerHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &callerHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *callerHandler) WithGroup(name string) slog.Handler {
	return &callerHandler{Handler: h.Handler.WithGroup(name)}
}

func callerAttr(pc uintptr) slog.Attr {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()

	funcName := filepath.Base(frame.Function)
	if frame.Function == "" {
		funcName = "unknown"
	}

	return slog.Group(
		callerGroup,
		slog.String(fileKey, fmt.Sprintf("%s/%s:%d",
			filepath.Base(filepath.Dir(frame.File)),
			filepath.Base(frame.File),
			frame.Line,
		)),
		slog.String(funcKey, funcName),
	)
}

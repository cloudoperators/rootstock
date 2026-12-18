// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
)

const (
	// Frames skipped to reach the call site: [runtime.Callers], callerPC, log, and the public logging function.
	callerSkip = 4
	// zapslog assumes slog calls it directly; callerHandler and contextHandler add two frames.
	wrapperHandlerFrames = 2
)

// New creates a logger from the default options overridden by options.
func New(options ...Option) FullInterface {
	o := applyOptions(options)
	l := newLogger(o)
	l.logOptions("logger initialized")

	return l
}

func newLogger(o *loggerOptions) *logger {
	zapLogger := o.zapLogger()
	handler := &callerHandler{
		Handler: &contextHandler{
			Handler: zapslog.NewHandler(zapLogger.Core(),
				zapslog.WithName(o.name),
				zapslog.WithCallerSkip(max(0, wrapperHandlerFrames+o.callerOffset)),
			),
		},
	}

	return &logger{slog: slog.New(handler), core: zapLogger, options: *o}
}

type logger struct {
	slog    *slog.Logger
	core    *zap.Logger
	options loggerOptions
}

func (l *logger) logOptions(msg string) {
	l.Debug(msg,
		slog.Group("options",
			slog.Any("lvl", l.options.level),
			slog.String("timeFormat", l.options.timeFormat),
			slog.Bool("jsonFormat", l.options.jsonFormat),
			slog.Bool("stacktrace", l.options.addStacktrace),
		),
	)
}

// log must be called directly by a public logging function, see callerSkip.
func (l *logger) log(ctx context.Context, level slog.Level, msg string, args ...any) {
	ctx = orBackground(ctx)
	if !l.slog.Enabled(ctx, level) {
		return
	}

	r := slog.NewRecord(time.Now(), level, msg, l.callerPC())
	r.Add(args...)
	_ = l.slog.Handler().Handle(ctx, r)
}

func (l *logger) logAttrs(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	ctx = orBackground(ctx)
	if !l.slog.Enabled(ctx, level) {
		return
	}

	r := slog.NewRecord(time.Now(), level, msg, l.callerPC())
	r.AddAttrs(attrs...)
	_ = l.slog.Handler().Handle(ctx, r)
}

// orBackground mirrors slog, which treats a nil context as background.
func orBackground(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}

	return ctx
}

// callerPC returns 0 when the caller is disabled, which suppresses the caller attribute.
func (l *logger) callerPC() uintptr {
	if !l.options.addCaller {
		return 0
	}

	var pcs [1]uintptr
	runtime.Callers(callerSkip+l.options.callerOffset, pcs[:])

	return pcs[0]
}

func (l *logger) Debug(msg string, args ...any) {
	l.log(context.Background(), slog.LevelDebug, msg, args...)
}

func (l *logger) Info(msg string, args ...any) {
	l.log(context.Background(), slog.LevelInfo, msg, args...)
}

func (l *logger) Warn(msg string, args ...any) {
	l.log(context.Background(), slog.LevelWarn, msg, args...)
}

func (l *logger) Error(msg string, args ...any) {
	l.log(context.Background(), slog.LevelError, msg, args...)
}

func (l *logger) DebugContext(ctx context.Context, msg string, args ...any) {
	l.log(ctx, slog.LevelDebug, msg, args...)
}

func (l *logger) InfoContext(ctx context.Context, msg string, args ...any) {
	l.log(ctx, slog.LevelInfo, msg, args...)
}

func (l *logger) WarnContext(ctx context.Context, msg string, args ...any) {
	l.log(ctx, slog.LevelWarn, msg, args...)
}

func (l *logger) ErrorContext(ctx context.Context, msg string, args ...any) {
	l.log(ctx, slog.LevelError, msg, args...)
}

func (l *logger) Log(ctx context.Context, level slog.Level, msg string, args ...any) {
	l.log(ctx, level, msg, args...)
}

func (l *logger) LogAttrs(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	l.logAttrs(ctx, level, msg, attrs...)
}

func (l *logger) Enabled(ctx context.Context, level slog.Level) bool {
	return l.slog.Enabled(ctx, level)
}

func (l *logger) Handler() slog.Handler {
	return l.slog.Handler()
}

func (l *logger) With(args ...any) FullInterface {
	return &logger{slog: l.slog.With(args...), core: l.core, options: l.options}
}

func (l *logger) WithGroup(name string) FullInterface {
	return &logger{slog: l.slog.WithGroup(name), core: l.core, options: l.options}
}

func (l *logger) New(options ...Option) FullInterface {
	o := l.options.deepCopy()
	for _, option := range options {
		option(o)
	}

	return newLogger(o)
}

func (l *logger) Sync() {
	if l.core == nil {
		return
	}

	if err := l.core.Sync(); err != nil && !errors.Is(err, syscall.ENOTTY) && !errors.Is(err, syscall.EINVAL) {
		_, _ = fmt.Fprintf(os.Stderr, "failed to sync logger: %v\n", err)
	}
}

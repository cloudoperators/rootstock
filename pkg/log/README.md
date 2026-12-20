# Logging

Structured logging via `slog` with a `zap` backend.

```go
log.SetDefaultLogger(log.WithLevel("debug"), log.WithFormat("text"))
log.Info("started", "port", 8080)

logger := log.Default().New(log.WithName("scraper")).With("pdu", id)
logger.InfoContext(log.AppendCtx(ctx, slog.String("request", reqID)), "scraped")
```

- Depend on `log.MinInterface` (or `log.FullInterface` for `With`/`New`).
- Entries below error level go to stdout, errors to stderr.
- Each entry carries a `caller` group (`file`, `func`); disable with
  `log.WithoutCaller()`, adjust for wrappers with `log.WithCallerOffset(n)`.
- Tests: `log.NewMockLogger()` records output for assertions.

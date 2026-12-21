// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"strings"

	"go.uber.org/zap/zapcore"
)

// Level is a log severity.
type Level zapcore.Level

const (
	DebugLvl Level = Level(zapcore.DebugLevel)
	InfoLvl  Level = Level(zapcore.InfoLevel)
	WarnLvl  Level = Level(zapcore.WarnLevel)
	ErrorLvl Level = Level(zapcore.ErrorLevel)
)

// AllLevels returns the names of all supported levels.
func AllLevels() []string {
	return []string{
		DebugLvl.String(),
		InfoLvl.String(),
		WarnLvl.String(),
		ErrorLvl.String(),
	}
}

func (l Level) String() string {
	switch l {
	case DebugLvl, InfoLvl, WarnLvl, ErrorLvl:
		return zapcore.Level(l).String()
	default:
		return "unknown"
	}
}

// toLevel accepts a level name or its numeric value and falls back to InfoLvl.
func toLevel(rawLvl string) Level {
	l := strings.ToLower(rawLvl)
	switch l {
	case DebugLvl.String(), "-1":
		return DebugLvl
	case InfoLvl.String(), "0":
		return InfoLvl
	case WarnLvl.String(), "1":
		return WarnLvl
	case ErrorLvl.String(), "2":
		return ErrorLvl
	default:
		Warn("log level not available, using default", "level", l, "default", InfoLvl.String())
		return InfoLvl
	}
}

type format string

const (
	formatJSON format = "json"
	formatText format = "text"
)

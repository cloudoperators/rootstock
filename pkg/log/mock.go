// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0
//
//nolint:depguard // log pkg dependencies allowed in the log package
package log

import (
	"bytes"
	"strings"
	"sync"

	"go.uber.org/zap/zapcore"
)

// MockFullInterface is a logger that records its output for assertions in tests.
type MockFullInterface interface {
	FullInterface
	mockReaders
	// SortByType sorts the log entries by their type (DEBUG, ERROR, INFO, WARN).
	SortByType()
	// ReadByType returns all messages of the specified level; call SortByType first.
	ReadByType(lvl Level) []string
	// Contains checks if the log contains a message of the specified level; call SortByType first.
	Contains(lvl Level, msg string) bool
}

type mockReaders interface {
	// ReadAll returns all the data written to the logger.
	ReadAll() []byte
	// Read returns all the entries written to the logger as a slice of byte slices.
	Read() [][]byte
	// ReadAllString returns all the data written to the logger as a string.
	ReadAllString() string
	// ReadString returns all the entries written to the logger as a slice of strings.
	ReadString() []string
}

// NewMockLogger returns a logger writing all levels to an in-memory target.
func NewMockLogger(options ...Option) MockFullInterface {
	target := newMockTarget()
	options = append(options, WithInfoTarget(target), WithErrorTarget(target))

	return &mockLogger{
		FullInterface: New(options...),
		mockReaders:   target,
	}
}

type mockLogger struct {
	FullInterface
	mockReaders

	debugMsg []string
	errorMsg []string
	infoMsg  []string
	warnMsg  []string
}

func (m *mockLogger) SortByType() {
	m.debugMsg = nil
	m.errorMsg = nil
	m.infoMsg = nil
	m.warnMsg = nil

	for _, msg := range m.Read() {
		switch {
		case bytes.Contains(msg, []byte(zapcore.DebugLevel.CapitalString())):
			m.debugMsg = append(m.debugMsg, string(msg))
		case bytes.Contains(msg, []byte(zapcore.ErrorLevel.CapitalString())):
			m.errorMsg = append(m.errorMsg, string(msg))
		case bytes.Contains(msg, []byte(zapcore.InfoLevel.CapitalString())):
			m.infoMsg = append(m.infoMsg, string(msg))
		case bytes.Contains(msg, []byte(zapcore.WarnLevel.CapitalString())):
			m.warnMsg = append(m.warnMsg, string(msg))
		}
	}
}

func (m *mockLogger) ReadByType(lvl Level) []string {
	switch lvl {
	case DebugLvl:
		return m.debugMsg
	case ErrorLvl:
		return m.errorMsg
	case InfoLvl:
		return m.infoMsg
	case WarnLvl:
		return m.warnMsg
	default:
		return nil
	}
}

func (m *mockLogger) Contains(lvl Level, msg string) bool {
	for _, entry := range m.ReadByType(lvl) {
		if strings.Contains(entry, msg) {
			return true
		}
	}

	return false
}

// mockTarget is a thread-safe in-memory WriteSyncer.
type mockTarget struct {
	data [][]byte
	lock sync.Mutex
}

func newMockTarget() *mockTarget {
	return &mockTarget{data: make([][]byte, 0)}
}

func (t *mockTarget) ReadAllString() string {
	return string(t.ReadAll())
}

func (t *mockTarget) ReadString() []string {
	all := t.Read()

	res := make([]string, 0, len(all))
	for _, entry := range all {
		res = append(res, string(entry))
	}

	return res
}

func (t *mockTarget) ReadAll() []byte {
	return bytes.Join(t.Read(), []byte("\n"))
}

func (t *mockTarget) Read() [][]byte {
	t.lock.Lock()
	defer t.lock.Unlock()

	res := make([][]byte, 0, len(t.data))
	for _, entry := range t.data {
		res = append(res, bytes.Clone(entry))
	}

	return res
}

func (t *mockTarget) Write(p []byte) (n int, err error) {
	t.lock.Lock()
	defer t.lock.Unlock()

	t.data = append(t.data, bytes.Clone(p))

	return len(p), nil
}

func (*mockTarget) Sync() error {
	return nil
}

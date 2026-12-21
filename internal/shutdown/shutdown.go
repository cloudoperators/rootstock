// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package shutdown

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

var (
	cliCTX       context.Context
	shutdownLock sync.Mutex

	gracePeriod = 1 * time.Second

	stopFuncs []func()
	// exit is a variable so tests can avoid terminating the process.
	exit = os.Exit
)

//nolint:gochecknoinits // the signal context must exist before any caller uses GetContext.
func init() {
	var cancel context.CancelFunc
	//nolint:fatcontext // process-wide context, assigned once.
	cliCTX, cancel = newSignalContext()
	stopFuncs = []func(){cancel}
}

func newSignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
		syscall.SIGINT,
		syscall.SIGQUIT,
		syscall.SIGHUP,
	)
}

// GetContext returns the process-wide context, canceled on termination signals or StopNow.
func GetContext() context.Context {
	return cliCTX
}

// AddStopFunction registers f to run on StopNow, in registration order.
func AddStopFunction(f func()) {
	shutdownLock.Lock()
	defer shutdownLock.Unlock()

	stopFuncs = append(stopFuncs, f)
}

// StopNowWith runs all stop functions, waits the grace period, then exits with exitCode.
func StopNowWith(exitCode int) {
	shutdownLock.Lock()
	defer shutdownLock.Unlock()

	runStopFuncs()
	time.Sleep(gracePeriod)
	exit(exitCode)
}

// StopNow is StopNowWith(1).
func StopNow() {
	StopNowWith(1)
}

func runStopFuncs() {
	for _, f := range stopFuncs {
		f()
	}
}

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package shutdown

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Not parallel: mutates package-level state.
func TestStopNowWith(t *testing.T) {
	tests := []struct {
		name             string
		stop             func()
		addedStopFuncIDs []int
		wantCallOrder    []int
		wantExitCode     int
	}{
		{
			name:         "exits with given code without added stop functions",
			stop:         func() { StopNowWith(3) },
			wantExitCode: 3,
		},
		{
			name:             "runs added stop functions in registration order",
			stop:             func() { StopNowWith(0) },
			addedStopFuncIDs: []int{1, 2, 3},
			wantCallOrder:    []int{1, 2, 3},
			wantExitCode:     0,
		},
		{
			name:             "StopNow exits with code 1",
			stop:             StopNow,
			addedStopFuncIDs: []int{1},
			wantCallOrder:    []int{1},
			wantExitCode:     1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotExitCode := patchPackageState(t)

			var gotCallOrder []int

			for _, id := range tt.addedStopFuncIDs {
				AddStopFunction(func() { gotCallOrder = append(gotCallOrder, id) })
			}

			tt.stop()

			require.NotNil(t, *gotExitCode)
			assert.Equal(t, tt.wantExitCode, **gotExitCode)
			assert.Equal(t, tt.wantCallOrder, gotCallOrder)
		})
	}
}

func patchPackageState(t *testing.T) **int {
	t.Helper()

	origExit, origGrace, origFuncs := exit, gracePeriod, stopFuncs

	t.Cleanup(func() { exit, gracePeriod, stopFuncs = origExit, origGrace, origFuncs })

	var gotExitCode *int

	exit = func(code int) { gotExitCode = &code }
	gracePeriod = 0
	stopFuncs = nil

	return &gotExitCode
}

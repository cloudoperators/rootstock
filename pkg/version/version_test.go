// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	tests := []struct {
		name         string
		semVer       string
		buildDate    string
		gitCommit    string
		gitTag       string
		gitTreeState string
		wantErr      string
		wantRead     string
		wantMajor    int
		wantMinor    int
		wantPatch    int
	}{
		{
			name:         "clean tagged tree reads as tag",
			semVer:       "1.2.3-suf",
			buildDate:    "1970-01-01T00:00:00Z",
			gitCommit:    "abc123",
			gitTag:       "v1.2.3",
			gitTreeState: "clean",
			wantRead:     "v1.2.3",
			wantMajor:    1,
			wantMinor:    2,
			wantPatch:    3,
		},
		{
			name:         "dirty tree with commit",
			semVer:       "1.2.3",
			gitCommit:    "123456789",
			gitTreeState: "dirty",
			wantRead:     "v1.2.3+1234567.dirty",
			wantMajor:    1,
			wantMinor:    2,
			wantPatch:    3,
		},
		{
			name:         "clean tree with commit and no tag",
			semVer:       "4.5.6",
			gitCommit:    "abcdef0123",
			gitTreeState: "clean",
			wantRead:     "v4.5.6+abcdef0",
			wantMajor:    4,
			wantMinor:    5,
			wantPatch:    6,
		},
		{
			name:         "dirty tree without commit",
			semVer:       "1.2.3",
			gitTreeState: "dirty",
			wantRead:     "v1.2.3+unknown",
			wantMajor:    1,
			wantMinor:    2,
			wantPatch:    3,
		},
		{
			name:    "not a semantic version",
			semVer:  "1.2",
			wantErr: "illegal version provided: ",
		},
		{
			name:    "non-integer major component",
			semVer:  ".2.1",
			wantErr: "failed to cast \"major\" version in semantic version ",
		},
		{
			name:    "non-integer minor component",
			semVer:  "1..2",
			wantErr: "failed to cast \"minor\" version in semantic version ",
		},
		{
			name:    "non-integer patch component",
			semVer:  "1.2.",
			wantErr: "failed to cast \"patch\" version in semantic version ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Init(tt.semVer, tt.buildDate, tt.gitCommit, tt.gitTag, tt.gitTreeState)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantRead, read())

			gotMajor, gotMinor, gotPatch := semanticVersion()
			assert.Equal(t, tt.wantMajor, gotMajor)
			assert.Equal(t, tt.wantMinor, gotMinor)
			assert.Equal(t, tt.wantPatch, gotPatch)
		})
	}
}

func TestReadAll(t *testing.T) {
	platform := fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH)
	buildMeta := fmt.Sprintf("goVersion:%s compiler:%s platform:%s", runtime.Version(), runtime.Compiler, platform)

	tests := []struct {
		name         string
		semVer       string
		buildDate    string
		gitCommit    string
		gitTag       string
		gitTreeState string
		wantReadAll  string
	}{
		{
			name:         "all fields set",
			semVer:       "1.2.3-suf",
			buildDate:    "1970-01-01T00:00:00Z",
			gitCommit:    "abc123",
			gitTag:       "v1.2.3",
			gitTreeState: "clean",
			wantReadAll: "{version:1.2.3-suf major:1 minor:2 patch:3 suffix:-suf " +
				"buildDate:1970-01-01T00:00:00Z gitCommit:abc123 gitTag:v1.2.3 gitTreeState:clean " +
				buildMeta + "}",
		},
		{
			name:   "only version set",
			semVer: "0.0.0",
			wantReadAll: "{version:0.0.0 major:0 minor:0 patch:0 suffix: " +
				"buildDate: gitCommit: gitTag: gitTreeState: " + buildMeta + "}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, Init(tt.semVer, tt.buildDate, tt.gitCommit, tt.gitTag, tt.gitTreeState))
			assert.Equal(t, tt.wantReadAll, ReadAll())
		})
	}
}

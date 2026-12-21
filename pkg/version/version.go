// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"fmt"
	"regexp"
	"runtime"
	"strconv"
)

const (
	shortCommitLength = 7
	semVerMatchCount  = 5
	majorMatchIndex   = 1
	minorMatchIndex   = 2
	patchMatchIndex   = 3
	suffixMatchIndex  = 4

	treeStateClean = "clean"

	errMsgNotInt = "failed to cast %q version in semantic version %q to int: %w"
)

var (
	semVerPattern  = regexp.MustCompile(`^(\d*)\.(\d*)\.(\d*)(.*)$`)
	serviceVersion = version{}
)

// Init sets the binary version from build-time inputs.
func Init(semVersion, buildDate, gitCommit, gitTag, gitTreeState string) error {
	parsed, err := parseSemVer(semVersion)
	if err != nil {
		return err
	}

	parsed.buildDate = buildDate
	parsed.gitCommit = gitCommit
	parsed.gitTag = gitTag
	parsed.gitTreeState = gitTreeState
	parsed.goVersion = runtime.Version()
	parsed.compiler = runtime.Compiler
	parsed.platform = fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH)
	serviceVersion = parsed

	return nil
}

// ReadAll returns the complete version information.
func ReadAll() string {
	return fmt.Sprintf("%+v", serviceVersion)
}

func read() string {
	if serviceVersion.isRelease() {
		return serviceVersion.gitTag
	}

	return "v" + serviceVersion.version + serviceVersion.commitInfo()
}

func semanticVersion() (major, minor, patch int) {
	return serviceVersion.major, serviceVersion.minor, serviceVersion.patch
}

func parseSemVer(semVersion string) (version, error) {
	matches := semVerPattern.FindStringSubmatch(semVersion)
	if len(matches) != semVerMatchCount {
		return version{}, fmt.Errorf("illegal version provided: %q", semVersion)
	}

	parsed := version{version: semVersion, suffix: matches[suffixMatchIndex]}

	var err error
	if parsed.major, err = parseComponent(matches, majorMatchIndex, "major", semVersion); err != nil {
		return version{}, err
	}

	if parsed.minor, err = parseComponent(matches, minorMatchIndex, "minor", semVersion); err != nil {
		return version{}, err
	}

	if parsed.patch, err = parseComponent(matches, patchMatchIndex, "patch", semVersion); err != nil {
		return version{}, err
	}

	return parsed, nil
}

func parseComponent(matches []string, index int, component, semVersion string) (int, error) {
	value, err := strconv.Atoi(matches[index])
	if err != nil {
		return 0, fmt.Errorf(errMsgNotInt, component, semVersion, err)
	}

	return value, nil
}

// Field names and order are part of the ReadAll output.
type version struct {
	version      string
	major        int
	minor        int
	patch        int
	suffix       string
	buildDate    string
	gitCommit    string
	gitTag       string
	gitTreeState string
	goVersion    string
	compiler     string
	platform     string
}

func (v *version) isRelease() bool {
	return v.gitTag != "" && v.gitTreeState == treeStateClean
}

func (v *version) commitInfo() string {
	if len(v.gitCommit) < shortCommitLength {
		return "+unknown"
	}

	info := "+" + v.gitCommit[:shortCommitLength]
	if v.gitTreeState != treeStateClean {
		info += ".dirty"
	}

	return info
}

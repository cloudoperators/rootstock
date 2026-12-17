// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/cloudoperators/rootstock/internal/shutdown"
	"github.com/cloudoperators/rootstock/pkg/log"
)

const (
	fmtEnvVars = "%s (env: %q)"
)

// NewParameter binds a config key, env var and CLI flag (without dashes) to one value.
// relativeKey is prefixed with the CLI root key, or with the base key if WithBaseKey is set.
func NewParameter[T int | bool | string](
	relativeKey, envVar, cliFlag, usage string, defaultValue T,
) CLIParameter[T] {
	return &parameter[T]{
		relativeKey:  relativeKey,
		envVar:       envVar,
		cliFlag:      cliFlag,
		usage:        usage,
		defaultValue: defaultValue,
	}
}

type CLIParameter[T int | bool | string] interface {
	// Key returns the full dot-separated config key.
	Key() string
	// WithBaseKey makes the key relative to base instead of the CLI root key.
	WithBaseKey(base string) CLIParameter[T]
	// WithShorthand sets a one-letter flag alias (without dash).
	WithShorthand(shorthand string) CLIParameter[T]
	// WithUsage overrides the flag help text.
	WithUsage(usage string) CLIParameter[T]
	// WithDefault overrides the fallback value.
	WithDefault(defaultValue T) CLIParameter[T]
	// Value resolves by precedence: set, flag, env var, config file, default.
	Value() T
	// Register adds the flag to fs and binds it and the env var to the config key.
	Register(fs *pflag.FlagSet)
}

type parameter[T int | bool | string] struct {
	relativeKey  string
	envVar       string
	cliFlag      string
	usage        string
	defaultValue T

	baseKey      string
	cliShorthand string
}

func (p parameter[T]) Key() string {
	if p.baseKey != "" {
		return p.baseKey + "." + p.relativeKey
	}

	if cfgRootKey != "" {
		return cfgRootKey + "." + p.relativeKey
	}

	return p.relativeKey
}

func (p *parameter[T]) WithBaseKey(base string) CLIParameter[T] {
	p.baseKey = base
	return p
}

func (p *parameter[T]) WithShorthand(s string) CLIParameter[T] {
	p.cliShorthand = s
	return p
}

func (p *parameter[T]) WithUsage(s string) CLIParameter[T] {
	p.usage = s
	return p
}

func (p *parameter[T]) WithDefault(d T) CLIParameter[T] {
	p.defaultValue = d
	return p
}

//nolint:revive,forcetypeassert // the type casting will always work due to the type constraints of T
func (p parameter[T]) Value() T {
	switch any(p.defaultValue).(type) {
	case bool:
		return any(viper.GetBool(p.Key())).(T)
	case string:
		return any(viper.GetString(p.Key())).(T)
	case int:
		return any(viper.GetInt(p.Key())).(T)
	default:
		cobra.CheckErr(fmt.Errorf("unsupported type %T for flag %s", p.defaultValue, p.cliFlag))

		var zero T

		return zero
	}
}

func (p parameter[T]) Register(fs *pflag.FlagSet) {
	usage := fmt.Sprintf(fmtEnvVars, p.usage, p.envVar)

	// An empty shorthand registers no alias.
	switch defaultVal := any(p.defaultValue).(type) {
	case string:
		fs.StringVarP(new(string), p.cliFlag, p.cliShorthand, defaultVal, usage)
	case int:
		fs.IntVarP(new(int), p.cliFlag, p.cliShorthand, defaultVal, usage)
	case bool:
		fs.BoolVarP(new(bool), p.cliFlag, p.cliShorthand, defaultVal, usage)
	}

	cobra.CheckErr(viper.BindEnv(p.Key(), p.envVar))
	cobra.CheckErr(viper.BindPFlag(p.Key(), fs.Lookup(p.cliFlag)))
}

func fatalOnError(err error, msg string) {
	if err == nil {
		return
	}

	logger.Error(msg, log.KeyError, err)
	shutdown.StopNow()
}

// Swapped in tests.
var (
	mkdir = os.Mkdir
	isDir = checkDir
)

func createDirIfNotExist(dir string) error {
	is, err := isDir(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err = mkdir(dir, os.ModePerm); err != nil {
			return fmt.Errorf("unable to create directory %q: %w", dir, err)
		}
	case err == nil:
		if !is {
			return fmt.Errorf("unable to create directory %q: is not a folder", dir)
		}
	default:
		return fmt.Errorf("no stat for directory %q: %w", dir, err)
	}

	return nil
}

func checkDir(dir string) (bool, error) {
	stat, err := os.Stat(dir)
	if err != nil {
		return false, err
	}

	return stat.IsDir(), nil
}

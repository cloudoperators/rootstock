// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"bytes"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/google/uuid"
	"github.com/spf13/viper"

	"github.com/cloudoperators/rootstock/pkg/log"
)

const (
	logKeyFile = "file"
	logKeyID   = "changeID"

	emptyReadRetries  = 5
	emptyReadInterval = 20 * time.Millisecond
)

// InitFileConfig calls updateFunc with the file content once and again on every content change.
func InitFileConfig(
	filePath string, updateFunc func(content []byte) error,
) error {
	stat, err := os.Stat(filePath)
	if err != nil {
		return err
	}

	if stat.IsDir() {
		return fmt.Errorf("%q must be a file but is a directory", filePath)
	}

	viperCfg := viper.New()
	viperCfg.SetConfigFile(filePath)

	var (
		mu          sync.Mutex
		lastContent []byte
	)

	update := func() error {
		content, err := readConfigContent(filePath)
		if err != nil {
			return fmt.Errorf("failed to read config file %q: %w", filePath, err)
		}

		mu.Lock()
		defer mu.Unlock()

		if bytes.Equal(content, lastContent) {
			return nil
		}

		if err := updateFunc(content); err != nil {
			return fmt.Errorf("failed to apply config file change: %w", err)
		}

		lastContent = content

		return nil
	}

	viperCfg.OnConfigChange(onFileChange(update))
	viperCfg.WatchConfig()

	return update()
}

// readConfigContent retries empty reads, since a rewrite truncates the file before writing it.
func readConfigContent(filePath string) ([]byte, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	for attempt := 0; len(content) == 0 && attempt < emptyReadRetries; attempt++ {
		time.Sleep(emptyReadInterval)

		content, err = os.ReadFile(filePath)
		if err != nil {
			return nil, err
		}
	}

	return content, nil
}

func onFileChange(onChange func() error) func(in fsnotify.Event) {
	return func(e fsnotify.Event) {
		changeID := uuid.New()
		logger.Info("config file change - reloading", logKeyFile, e.Name, logKeyID, changeID)

		switch {
		case e.Has(fsnotify.Create) || e.Has(fsnotify.Write):
			if err := onChange(); err != nil {
				logger.Error("onChange function call failed", logKeyFile, e.Name, logKeyID, changeID, log.KeyError, err)
			}

			logger.Debug("config file change - complete", "event", e.Op, logKeyFile, e.Name, logKeyID, changeID)
		case e.Has(fsnotify.Remove) || e.Has(fsnotify.Rename) || e.Has(fsnotify.Chmod):
			logger.Debug("not implemented by viper", "event", e.Op, logKeyFile, e.Name, logKeyID, changeID)
		default:
			logger.Warn("case not handled by viper", "event", e.Op, logKeyFile, e.Name, logKeyID, changeID)
		}
	}
}

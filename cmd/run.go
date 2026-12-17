// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/communication/rest"
	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/filters/snmp"
	"github.com/cloudoperators/rootstock/internal/shutdown"
	"github.com/cloudoperators/rootstock/pkg/log"
	v "github.com/cloudoperators/rootstock/pkg/version"
)

const (
	//nolint:gosec // file name only, no credentials
	redfishCredFile    = "redfish_pdus.yaml"
	filtersRedfishFile = "filters_redfish.yaml"
	filtersSnmpFile    = "filters_snmp.yaml"
)

var (
	port = NewParameter(
		"port", "PORT", "port",
		"port of the rest server",
		9220,
	)
	scrapeTimeoutValue = 30 * time.Second
	scrapeTimeout      = NewParameter(
		"scrape.timeout", "SCRAPE_TIMEOUT", "scrape-timeout",
		"timeout for scraping upstream APIs (e.g. 15s, 1m)",
		scrapeTimeoutValue.String(),
	)
	snmpExporterURL = NewParameter(
		"snmp.exporterURL", "SNMP_EXPORTER_URL", "snmp-exporter-url",
		"URL of the separately-deployed SNMP exporter (e.g. http://snmp-exporter:9116)",
		"",
	)
)

var (
	serverLock sync.Mutex
	server     rest.Server
)

func run() *cobra.Command {
	c := &cobra.Command{
		Use:   "run",
		Short: fmt.Sprintf(`run the %s server`, cliName),
		Run: func(_ *cobra.Command, _ []string) {
			logger.Info("rootstock binary", "version", v.ReadAll())

			sTimeout, err := time.ParseDuration(scrapeTimeout.Value())
			if err != nil {
				logger.Error("failed to parse timeout", log.KeyError, err)
				shutdown.StopNow()

				return
			}

			scrapeTimeoutValue = sTimeout

			logger.Info(
				"rootstock configurations",
				"port", port.Value(),
				"scrapeTimeout", sTimeout.String(),
			)

			shutdown.AddStopFunction(func() { server.Stop(shutdown.GetContext()) })

			mustWatchFilters(filtersRedfishFile, redfish.Update, redfish.IsEmpty)
			mustWatchFilters(filtersSnmpFile, snmp.Update, snmp.IsEmpty)
			mustWatchCredentialsAndRunServer()

			waitForShutdown()
		},
	}

	port.Register(c.Flags())
	scrapeTimeout.Register(c.Flags())
	snmpExporterURL.Register(c.Flags())

	return c
}

func waitForShutdown() {
	ctx := shutdown.GetContext()
	<-ctx.Done()
	logger.Info("context done", log.KeyError, ctx.Err())

	if errors.Is(ctx.Err(), context.Canceled) {
		shutdown.StopNowWith(0)
	} else {
		shutdown.StopNow()
	}
}

func mustWatchCredentialsAndRunServer() {
	file := filepath.Join(configFolder.Value(), redfishCredFile)
	err := InitFileConfig(file, func(content []byte) error {
		creds, err := parseCredentials(content)
		if err != nil {
			return err
		}

		restartServer(creds)

		return nil
	})
	fatalOnError(err, fmt.Sprintf("failed to register file watch on %q", file))
}

func parseCredentials(content []byte) (map[string]rest.PDUCredentials, error) {
	var creds map[string]rest.PDUCredentials
	if err := yaml.Unmarshal(content, &creds); err != nil {
		return nil, fmt.Errorf("failed to parse credentials file: %w", err)
	}

	logger.Debug("pdu credentials registered", "pdus", slices.Sorted(maps.Keys(creds)))

	if len(creds) == 0 {
		logger.Warn("credentials file parsed but contains no PDUs — all probe requests will be rejected")
	}

	return creds, nil
}

func restartServer(creds map[string]rest.PDUCredentials) {
	serverLock.Lock()
	defer serverLock.Unlock()

	if server != nil {
		server.Stop(shutdown.GetContext())
	}

	server = rest.New(
		port.Value(),
		logger,
		creds,
		scrapeTimeoutValue,
		snmpExporterURL.Value(),
	)
	logger.Info("starting HTTP server", "port", port.Value())
	server.ListenAndServe()
}

func mustWatchFilters(fileName string, update func([]byte) error, isEmpty func() bool) {
	file := filepath.Join(configFolder.Value(), fileName)
	err := watchFilters(file, update, isEmpty)
	fatalOnError(err, fmt.Sprintf("failed to register file watch on %q", file))
}

// watchFilters keeps the filters in sync with file; a missing file loads no rules.
func watchFilters(file string, update func([]byte) error, isEmpty func() bool) error {
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		logger.Warn("filters file not found — no metric rules loaded", "file", file)

		return nil
	}

	return InitFileConfig(file, func(content []byte) error {
		if err := update(content); err != nil {
			return fmt.Errorf("failed to load filters file: %w", err)
		}

		if isEmpty() {
			logger.Warn("filters file contains no rules", "file", file)
		}

		logger.Info("filters loaded", "file", file)

		return nil
	})
}

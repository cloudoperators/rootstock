// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	//nolint:gosec // this is a credential file name, no sensitive information
	redfishCredFile = "redfish_pdus.yaml"
	// filtersFile holds the per-protocol/manufacturer routes and metric rules.
	filtersFile = "filters.yaml"
	// filtersSnmpFile holds the SNMP-specific routes and metric rules.
	filtersSnmpFile = "snmp_filters.yaml"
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

func run() *cobra.Command {
	c := &cobra.Command{
		Use:   "run",
		Short: fmt.Sprintf(`run the %s server`, cliName),
		// Args:  cobra.ExactArgs(1),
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

			registerFiltersWatch()
			registerSnmpFiltersWatch()
			registerCredentialsWatchAndRunServer()

			ctx := shutdown.GetContext()
			<-ctx.Done()
			logger.Info("context done", "err", ctx.Err())

			if errors.Is(ctx.Err(), context.Canceled) {
				shutdown.StopNowWith(0)
			} else {
				shutdown.StopNow()
			}
		},
	}

	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.

	port.Register(c.Flags())
	scrapeTimeout.Register(c.Flags())
	snmpExporterURL.Register(c.Flags())

	return c
}

var (
	serverLock sync.Mutex
	server     rest.Server
)

func registerCredentialsWatchAndRunServer() {
	file := filepath.Join(configFolder.Value(), redfishCredFile)
	err := InitFileConfig(
		file,
		func(content []byte) error {
			var newCreds map[string]rest.PDUCredentials
			if err := yaml.Unmarshal(content, &newCreds); err != nil {
				return fmt.Errorf("failed to parse credentials file: %w", err)
			}

			keys := make([]string, 0, len(newCreds))
			for k := range newCreds {
				keys = append(keys, k)
			}

			logger.Debug("pdu credentials registered", "pdus", keys)

			if len(newCreds) == 0 {
				logger.Warn("credentials file parsed but contains no PDUs — all probe requests will be rejected")
			}

			dynamicRunServer(logger, newCreds)

			return nil
		},
	)
	fatalOnError(err, fmt.Sprintf("failed to register file watch on %q", file))
}

func dynamicRunServer(l log.FullInterface, creds map[string]rest.PDUCredentials) {
	serverLock.Lock()
	defer serverLock.Unlock()

	if server != nil {
		server.Stop(shutdown.GetContext())
	}

	server = rest.New(
		port.Value(),
		l,
		creds,
		scrapeTimeoutValue,
		snmpExporterURL.Value(),
	)
	l.Info("starting HTTP server", "port", port.Value())
	server.ListenAndServe()
}

// registerFiltersWatch watches filters.yaml in the config folder and reloads
// the filter rules on every change. A missing file is not fatal; an invalid
// file at startup is.
func registerFiltersWatch() {
	file := filepath.Join(configFolder.Value(), filtersFile)
	fatalOnError(watchFilters(file), fmt.Sprintf("failed to register file watch on %q", file))
}

// watchFilters loads the filter definition from file into the filters package
// and keeps it in sync with the file content. If the file does not exist, a
// warning is logged and no filter rules are loaded.
func watchFilters(file string) error {
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		logger.Warn("filters file not found — no metric rules loaded", "file", file)

		return nil
	}

	return InitFileConfig(
		file,
		func(content []byte) error {
			if err := redfish.Update(content); err != nil {
				return fmt.Errorf("failed to load filters file: %w", err)
			}

			if redfish.IsEmpty() {
				logger.Warn("filters file parsed but contains no metric rules", "file", file)
			}

			logger.Info("filters loaded", "file", file)

			return nil
		},
	)
}

// registerSnmpFiltersWatch watches snmp_filters.yaml in the config folder and
// reloads the SNMP filter rules on every change. A missing file is not fatal;
// an invalid file at startup is.
func registerSnmpFiltersWatch() {
	file := filepath.Join(configFolder.Value(), filtersSnmpFile)
	fatalOnError(watchSnmpFilters(file), fmt.Sprintf("failed to register file watch on %q", file))
}

// watchSnmpFilters loads the SNMP filter definition from file into the
// snmp_filters package and keeps it in sync with the file content. If the file
// does not exist, a warning is logged and no SNMP filter rules are loaded.
func watchSnmpFilters(file string) error {
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		logger.Warn("snmp filters file not found — no snmp metric rules loaded", "file", file)

		return nil
	}

	return InitFileConfig(
		file,
		func(content []byte) error {
			if err := snmp.Update(content); err != nil {
				return fmt.Errorf("failed to load snmp filters file: %w", err)
			}

			if snmp.IsEmpty() {
				logger.Warn("snmp filters file parsed but contains no metric rules", "file", file)
			}

			logger.Info("snmp filters loaded", "file", file)

			return nil
		},
	)
}

// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/cloudoperators/rootstock/internal/communication/rest"
	"github.com/cloudoperators/rootstock/internal/filters/redfish"
	"github.com/cloudoperators/rootstock/internal/filters/snmp"
	"github.com/cloudoperators/rootstock/internal/metric"
	"github.com/cloudoperators/rootstock/internal/shutdown"
	"github.com/cloudoperators/rootstock/pkg/log"
	v "github.com/cloudoperators/rootstock/pkg/version"
)

const (
	//nolint:gosec // this is a credential file name, no sensitive information
	redfishCredFile = "redfish_pdus.yaml"
	// filtersRedfishFile holds the per-protocol/manufacturer routes and metric rules.
	filtersRedfishFile = "filters_redfish.yaml"
	// filtersSnmpFile holds the SNMP translation layer (metric/label removals and renames).
	filtersSnmpFile = "filters_snmp.yaml"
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

// pduCredentials holds the username and password for a single PDU.
type pduCredentials struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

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

			fr := filepath.Join(configFolder.Value(), filtersRedfishFile)
			err = watchFilters(fr, redfish.Update,
				func(f string) {
					if redfish.IsEmpty() {
						logger.Warn("redfish filters don't contain any rules", "file", f)
					}
				},
			)
			fatalOnError(err, fmt.Sprintf("failed to register file watch on %q", fr))

			fs := filepath.Join(configFolder.Value(), filtersSnmpFile)
			err = watchFilters(fs, snmp.Update,
				func(f string) {
					if snmp.IsEmpty() {
						logger.Warn("snmp filters don't contain any rules", "file", f)
					}
				},
			)
			fatalOnError(err, fmt.Sprintf("failed to register file watch on %q", fs))

			registerCredentialsWatch()
			runServer(logger)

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

var server rest.Server

// registerCredentialsWatch keeps the PDU credentials in sync with the
// credentials file.
func registerCredentialsWatch() {
	file := filepath.Join(configFolder.Value(), redfishCredFile)
	err := InitFileConfig(
		file,
		func(content []byte) error {
			var newCreds map[string]pduCredentials
			if err := yaml.Unmarshal(content, &newCreds); err != nil {
				return fmt.Errorf("failed to parse credentials file: %w", err)
			}

			keys := make([]string, 0, len(newCreds))
			for k := range newCreds {
				keys = append(keys, k)
			}

			logger.Debug("pdu credentials registered", "pdus", keys)

			if len(newCreds) == 0 {
				logger.Warn("credentials file parsed but contains no PDUs")
			}

			return nil
		},
	)
	fatalOnError(err, fmt.Sprintf("failed to register file watch on %q", file))
}

func runServer(l log.FullInterface) {
	server = rest.New(
		port.Value(),
		l,
		metric.GetCache(),
		scrapeTimeoutValue,
		snmpExporterURL.Value(),
	)
	l.Info("starting HTTP server", "port", port.Value())
	server.ListenAndServe()
}

// watchFilters loads the filter definition from file into the filters package
// and keeps it in sync with the file content. If the file does not exist, a
// warning is logged and no filter rules are loaded.
func watchFilters(
	file string,
	update func([]byte) error,
	warnEmpty func(string),
) error {
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		logger.Warn("filters file not found — no metric rules loaded", "file", file)

		return nil
	}

	return InitFileConfig(
		file,
		func(content []byte) error {
			if err := update(content); err != nil {
				return fmt.Errorf("failed to load filters file: %w", err)
			}

			warnEmpty(file)

			logger.Info("filters loaded", "file", file)

			return nil
		},
	)
}

# Test the Prometheus collector locally

```shell
make prometheus-local-run       # build, start mockup + Prometheus, run rootstock
make prometheus-local-cleanup   # stop and remove the Docker containers
```

`make prometheus-local-run` runs, in order:

1. `build` — compile `bin/rootstock`
2. `mockup-start` — start the Redfish mockup server
3. `prometheus-collector-start` — start Prometheus in Docker
4. `run-redfish` — run the binary with `--config-folder tmp`

> **Known issue:** `run-redfish` still passes the removed
> `--redfish-credentials-file` flag and exits with `unknown flag`. Until the
> Makefile is fixed, run step 4 manually:
> `./bin/rootstock run --config-folder tmp`.

- Prometheus uses `prometheus.yaml`: probes `/probe` every 30s with two targets
  (PDU IDs `1` and `2`, passed as `labels`).
- The mockup serves `testdata/pdu-mockup/redfish/v1`.
- Rootstock looks up credentials for each PDU ID in `tmp/redfish_pdus.yaml`; add
  entries `"1"` and `"2"` (see
  [local development](../local_development.md#1-time-config-preparation)).

## Available commands

- `make prometheus-local-run` — full setup and run
- `make prometheus-local-setup` — setup only (build, start mockup, start
  Prometheus)
- `make prometheus-local-cleanup` — teardown
- `make run-redfish` — build and run the binary only

## Accessing services

- Rootstock: http://localhost:9220
  - Probe: http://localhost:9220/probe?target=http://localhost:8000&labels=1
- Prometheus UI: http://localhost:9090
- Redfish mockup: http://localhost:8000

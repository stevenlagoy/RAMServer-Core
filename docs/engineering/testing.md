# Testing RAMServer-Core

This guide covers the Go test suite, development checks, continuous integration, and the `loadtest` utility.

## Prerequisites

For native development and testing:

- Go 1.24 or later.
- Git.
- Buf, if you are changing Protocol Buffer definitions.
- A C compiler if you want to use Go's race detector on a platform where cgo requires one.

Run Go commands from the `server/` directory unless a command explicitly says otherwise.

## Run the Go test suite

Run all Go tests:

```sh
cd server
go test ./...
```

Run the tests with Go's race detector:

```sh
go test -race ./...
```

The race-enabled test suite is the recommended baseline before submitting server changes. It helps detect unsynchronized access to shared state and other concurrency defects.

### Useful test options

Run a specific package:

```sh
go test ./rulesets/chess
```

Run tests whose names match a pattern:

```sh
go test ./rulesets/chess -run TestLegalActions
```

Show individual test names and output:

```sh
go test -v ./...
```

Disable the test cache and execute tests again:

```sh
go test -count=1 ./...
```

Generate coverage information:

```sh
go test -cover ./...
```

Generate a coverage profile for later inspection:

```sh
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

Open the coverage profile as an HTML report:

```sh
go tool cover -html=coverage.out
```

### Test selection and debugging

Go's `-run` flag accepts a regular expression. For example:

```sh
go test ./internal/session -run 'TestReconnect'
```

When investigating a failure, first reproduce it in the smallest relevant package. Use `-count=1` when you need to ensure the test is actually executed rather than served from the test cache.

For concurrency-related failures, prefer:

```sh
go test -race -count=1 ./...
```

## Repository development scripts

The repository provides Bash and PowerShell scripts for common development checks. Run them from the repository root.

| Command | Purpose |
|---|---|
| `scripts/dev.sh generate` | Regenerate Protocol Buffer code with Buf. |
| `scripts/dev.sh lint` | Run Buf lint and `go vet ./...`. |
| `scripts/dev.sh test` | Run `go test -race ./...`. |
| `scripts/dev.sh build` | Build all Go packages. |
| `scripts/dev.sh up` | Build and start Docker Compose. |
| `scripts/dev.sh down` | Stop Docker Compose. |

PowerShell equivalents:

```powershell
.\scripts\dev.ps1 generate
.\scripts\dev.ps1 lint
.\scripts\dev.ps1 test
.\scripts\dev.ps1 build
```

For a typical pre-commit check, run:

```sh
scripts/dev.sh lint
scripts/dev.sh test
scripts/dev.sh build
```

On Windows, use the corresponding `scripts/dev.ps1` commands.

Protocol changes should also be checked with the configured Buf breaking-change baseline:

```sh
buf lint
buf breaking --against <configured-baseline>
```

See [CONTRIBUTING](https://github.com/stevenlagoy/RAMServer-Core/blob/main/CONTRIBUTING.md) for the expected validation and review requirements.

## WebSocket load testing

The `server/cmd/loadtest` program runs a bounded workload against a locally running RAMServer-Core instance.

Unlike unit tests, `loadtest` starts actual WebSocket connections, performs the protocol handshake and authentication, creates game sessions, starts matches, and submits game actions. It measures completed action latency and records connection and protocol failures.

The utility is intended for local development and controlled CI testing. It is not a general-purpose remote load generator.

### Start a local server

Open a terminal and start the server from the `server/` directory:

```sh
cd server
go run ./cmd/ramserver
```

By default, local configuration uses SQLite and listens on `127.0.0.1:8080`.

The load tester expects the WebSocket endpoint:

```text
ws://127.0.0.1:8080/connect
```

Keep the server running while the load test executes.

### Run the load test

Open a second terminal, enter the `server/` directory, and run:

```sh
go run ./cmd/loadtest
```

The default configuration is:

| Option | Default | Description |
|---|---|---|
| `--target` | `ws://127.0.0.1:8080/connect` | Local WebSocket endpoint. |
| `--clients` | `2` | Number of simulated players. |
| `--duration` | `30s` | Duration of the workload. |
| `--results` | `loadtest-results.json` | JSON report output path. |

For example, run a four-client test for one minute:

```sh
go run ./cmd/loadtest --clients 4 --duration 1m
```

Specify a different report location:

```sh
go run ./cmd/loadtest --duration 60s --results results/local-loadtest.json
```

The executable can also be built and run directly:

```sh
go build -o loadtest ./cmd/loadtest
./loadtest --clients 2 --duration 30s
```

On Windows PowerShell:

```powershell
go build -o loadtest.exe ./cmd/loadtest
.\loadtest.exe --clients 2 --duration 30s
```

### Workload behavior

The load tester simulates players in pairs:

1. It opens two WebSocket connections for each pair.
2. Each player performs the protocol connection handshake and authenticates with a generated display name.
3. The first player creates a chess session.
4. The second player joins that session.
5. Both players mark themselves ready, and the tester waits for the match to begin.
6. The pair repeatedly synchronizes its state, identifies the active player, requests legal actions, and submits the first available legal action.
7. It waits for the action response and the other player's corresponding state update before recording the action as completed.
8. The workload stops after the configured duration and the connections are closed.

With two clients, the utility runs one two-player match. With four clients, it runs two independent two-player matches concurrently.

The workload uses the `chess` ruleset. It does not simulate arbitrary game selection, varied human behavior, or a large population of independent clients.

### Input restrictions

The load tester deliberately restricts its target:

- The URL must use `ws://`.
- The path must be exactly `/connect`.
- The host must be a loopback IP address (`127.0.0.1` or `::1`).
- An explicit port is required.
- URL credentials, query parameters, and fragments are not accepted.
- The client count must be either 2 or 4.
- The duration must be greater than zero and no longer than five minutes.
- The results path must not be empty.

Remote hosts and secure WebSocket (`wss://`) endpoints are rejected. Run the server locally rather than pointing this utility at the hosted service.

The setup phase has a separate 60-second grace period. Individual protocol operations use a five-second timeout.

### Results report

The utility writes a JSON report to `loadtest-results.json` by default. The file is written even when the workload reports an error, provided the report itself can be written.

The report includes:

| Field | Meaning |
|---|---|
| `target` | WebSocket endpoint tested. |
| `clients` | Number of simulated players. |
| `duration` | Configured workload duration. |
| `elapsed_seconds` | Measured elapsed workload time. |
| `started_at` / `finished_at` | Workload timestamps. |
| `connections_attempted` | Number of connection attempts. |
| `connections_established` | Successful WebSocket connections. |
| `connection_failures` | Failed connection attempts. |
| `protocol_errors` | Failures classified as protocol errors. |
| `actions_attempted` | Game actions submitted. |
| `actions_completed` | Actions for which the tester observed the expected state advancement. |
| `action_latency_ms` | Summary of completed action latencies in milliseconds. |
| `failures` | Recorded setup or workload failures. |

The `action_latency_ms` object contains:

- `count`: number of latency samples.
- `min`: minimum observed latency.
- `mean`: arithmetic mean.
- `p50`: 50th-percentile latency.
- `p95`: 95th-percentile latency.
- `p99`: 99th-percentile latency.
- `max`: maximum observed latency.

Action latency measures the interval from submitting an action until the acting client receives the corresponding advanced state and the other client observes the state update. It is an end-to-end client-observed measurement, not an isolated measurement of server execution time.

Percentiles use the nearest-rank method. All latency values are expressed in milliseconds.

The report file is written with restrictive file permissions (`0600`) on systems that support them.

### Interpreting results

A successful run should establish connections, complete the session setup, and complete at least one game action. The utility reports failure if setup or workload errors occur, or if no actions complete.

Pay attention to:

- **Connection failures:** The server could not establish all expected WebSocket connections.
- **Protocol errors:** The tester encountered an unexpected response, invalid frame, or other protocol-level failure.
- **Actions attempted versus completed:** A difference can indicate that an action was submitted but the expected state advancement was not observed.
- **P95 and P99 latency:** These help identify slower actions that are hidden by the mean.
- **Failure messages:** The report includes the recorded errors to help diagnose the run.

A successful load test is not proof of production capacity. The workload is intentionally small and bounded, and its results depend on the local machine, server configuration, persistence backend, and runtime environment.

## Continuous integration

The GitHub Actions workflow runs several independent validation jobs.

### Protocol lint

The protocol job:

- Sets up Buf.
- Runs `buf lint`.
- Runs `buf format --diff --exit-code`.

### Go server checks

The server job:

- Generates Protocol Buffer code.
- Checks Go formatting with `gofmt`.
- Runs `go vet ./...`.
- Builds all Go packages.
- Runs the complete test suite with the race detector and coverage profiling.
- Uploads the coverage profile as an artifact.
- Runs the chess `BenchmarkLegalActions` benchmark five times with memory statistics and CPU and memory profiles.

Performance profiles are uploaded as CI artifacts for inspection.

### WebSocket load test

The load-test job:

- Builds the server and load-test executables.
- Starts a Firestore emulator.
- Starts the server in cloud deployment mode using the emulator.
- Waits for the server's HTTP health endpoint to respond.
- Runs a two-client, 30-second WebSocket load test against `127.0.0.1:8080`.
- Uploads the server log, emulator log, and JSON load-test report when available.

The workflow also compares the run's P95 action latency against `performance-baseline.json`. A result more than 25% above the baseline produces a GitHub Actions warning. This comparison is a warning, not an automatic test failure.

### Docker build

The Docker job builds the server image to verify that the container build completes.

## Recommended validation before a pull request

For changes to server behavior, run the race-enabled Go suite and build:

```sh
cd server
go test -race ./...
go build ./...
```

For changes to protocol definitions, also run Buf lint and the configured breaking-change check.

For changes affecting WebSocket transport, connection handling, session lifecycle, match transitions, or action processing, run the local `loadtest` utility as an additional integration check.

For performance-sensitive changes, compare repeated load-test reports under the same machine and configuration. Use the benchmark and profiling artifacts when investigating performance regressions.

Always include the commands run and their results in the pull request.
# RAMServer-Core Server Module

The `server/` directory contains the Go implementation of RAMServer-Core. It provides the authoritative multiplayer server, session and match management, persistence integrations, transport handlers, and the public API for embedding the server in another Go application.

The server is game-agnostic at its core. Game-specific behavior is supplied through implementations of the `game.Game` interface and registered with a game registry.

## Module information

| Property | Value |
|---|---|
| Go module | `github.com/stevenlagoy/ramserver-core/server` |
| Go version | 1.24 or later |
| Primary transport | WebSocket |
| Wire format | Protocol Buffers |
| Local persistence | SQLite |
| Hosted persistence | Google Cloud Firestore |

From the repository root, enter the module directory before running Go commands:

```sh
cd server
```

## Architecture

The server separates transport, session coordination, match management, persistence, and game rules.

- **Transport** handles client connections and protocol message exchange. WebSocket is the primary client transport.
- **Session management** coordinates connected participants, session membership, authentication, reconnection, and session lifecycle.
- **Match management** maintains authoritative match state, validates actions, tracks turns and state versions, and records match results.
- **Persistence** stores match data and supports recovery of interrupted matches.
- **Game rulesets** define game-specific state, actions, validation, and player views through the shared game interface.
- **Configuration** loads and validates server settings centrally, providing typed configuration to the relevant subsystems.

Clients communicate through the language-neutral protocol defined in the repository's `proto/` directory. The server owns authoritative state: clients submit actions and render the state and views returned by the server.

## Public embedding API

The `ramserver` package is the supported entry point for embedding RAMServer-Core in another Go application. It provides the server handler and serving APIs, configuration options, and persistence setup interfaces without requiring an application to depend directly on internal implementation packages.

Use the facade when building a custom server executable. The `server/cmd/ramserver` program is the reference application.

The public API includes:

- `ramserver.Handler` for constructing an HTTP handler that serves the server endpoints.
- `ramserver.Serve` for running the server with a listener and application context.
- `ramserver.Options` for supplying server configuration and dependencies.
- Exported persistence interfaces and SQLite/Firestore initialization helpers for applications that manage their own storage lifecycle.

The `internal/` packages contain implementation details and are not extension points. External applications should use the public facade and `game` package rather than importing internal packages.

## Implementing a ruleset

A game is integrated by implementing the `game.Game` interface and registering a constructor under a stable game identifier.

Rulesets are responsible for game-specific behavior, including:

- Creating and initializing game state.
- Defining player roles and membership constraints.
- Validating and applying player actions.
- Determining turn progression and terminal conditions.
- Producing the state view visible to each participant.
- Handling membership changes where the game rules require them.

Rulesets should not implement networking, authentication, session management, or persistence. Those responsibilities belong to the server core.

The repository includes these registered games:

| Game identifier | Ruleset |
|---|---|
| `chess` | Chess |
| `gofish` | Go Fish |
| `tictactoe` | Tic-Tac-Toe |
| `ultimate_tictactoe` | Ultimate Tic-Tac-Toe |

`StubGame` is available for development and testing.

Ruleset implementations are located under `server/rulesets/`. Keep game-specific code in its own package and avoid modifying `server/internal/` to add a game.

See [Game Development](../docs/GAME-DEVELOPMENT.md) for the ruleset interface, lifecycle contracts, testing requirements, and contribution conventions.

## Transport and protocol

The server exposes its client connection endpoint over WebSocket:

```text
/connect
```

Local development commonly uses:

```text
ws://127.0.0.1:8080/connect
```

Hosted deployments use secure WebSocket connections (`wss://`). The server exchanges Protocol Buffer messages using the framing and message conventions specified in the repository documentation.

The HTTP handler also provides the server's health endpoint and configured administrative routes. Administrative access is controlled separately from ordinary client connections.

See:

- [WebSocket Transport](../docs/WEBSOCKET.md)
- [Wire Protocol](../docs/PROTOCOL.md)
- [Message Framing](../docs/FRAMING.md)
- [Administrative Tools](../docs/ADMIN-TOOLS.md)

## Configuration and persistence

Server configuration is centralized in the `server/config/` package. Settings are supplied through environment variables, parsed into typed configuration, and validated during startup. The configuration output option can be used to inspect effective settings without exposing secret values.

The main configuration areas include:

| Area | Relevant settings |
|---|---|
| Listener | `RAMSERVER_ADDR`, `PORT` |
| Deployment | `RAMSERVER_DEPLOYMENT_MODE` |
| Persistence backend | `RAMSERVER_PERSISTENCE_BACKEND` |
| Firestore | `FIRESTORE_PROJECT_ID`, `GOOGLE_CLOUD_PROJECT` |
| SQLite | `RAMSERVER_DB_PATH`, `RAMSERVER_PENDING_DIR` |
| Optional test ruleset | `RAMSERVER_STUB_GAME` |
| Administration | `RAMSERVER_ADMIN_*` |
| WebSocket origins | `RAMSERVER_ALLOWED_ORIGINS` |

Local operation uses SQLite. Hosted operation uses Firestore. The persistence layer also supports recovery of pending match data during startup.

WebSocket origin validation is configurable. Requests without an `Origin` header are accepted for non-browser clients; browser origins are checked against the server's host and configured origin policy. Localhost origins are supported across ports for local development.

See [Configuration](../docs/CONFIGURATION.md), [Persistence](../docs/PERSISTENCE.md), and [Server Operators](../docs/SERVER-OPERATORS.md) for the complete settings reference and deployment guidance.

## Command-line programs

The module contains four command-line programs:

| Program | Purpose |
|---|---|
| `cmd/ramserver` | Runs the authoritative game server. |
| `cmd/ramadmin` | Provides administrative command-line access. |
| `cmd/leanclient` | Connects to a server as a lightweight protocol client. |
| `cmd/loadtest` | Generates client connections and actions for load testing. |

Build them from the module directory:

```sh
go build ./cmd/...
```

Run the server:

```sh
go run ./cmd/ramserver
```

The server reads its listener and deployment settings from its environment. See the configuration guide rather than relying on command-line flags for runtime configuration.

The lightweight client accepts WebSocket URLs, for example:

```sh
go run ./cmd/leanclient --addr ws://127.0.0.1:8080/connect
```

Consult each command's package documentation or help output for its available arguments.

## Source layout

```text
server/
├── cmd/
│   ├── ramserver/       # Server executable
│   ├── ramadmin/        # Administrative CLI
│   ├── leanclient/      # Lightweight protocol client
│   └── loadtest/        # Load-testing client
├── config/              # Typed configuration and validation
├── game/                # Public game and ruleset interfaces
├── ramserver/           # Public embedding facade
├── internal/
│   ├── admin/           # Administrative API
│   ├── match/           # Match lifecycle and authoritative state
│   ├── persistence/     # Storage backends and recovery
│   ├── server/          # Transport and server coordination
│   └── session/         # Session lifecycle and membership
├── rulesets/
│   ├── chess/
│   ├── gofish/
│   ├── tictactoe/
│   ├── ultimatetictactoe/
│   └── StubGame/
├── go.mod
└── go.sum
```

The `internal/` directory is intentionally private to this Go module. Applications integrating the server should depend on the public `ramserver` and `game` packages.

## Development

### Prerequisites

- Go 1.24 or later
- Git
- [Buf](https://buf.build/) for Protocol Buffers generation and linting
- Docker, if using the repository's container workflow

### Generate protocol code

Protocol Buffer definitions are maintained in the repository-level `proto/` directory. Run generation from the repository root:

```sh
buf generate
```

Regenerate code after changing the protocol definitions.

### Run tests

From `server/`:

```sh
go test ./...
```

Run the race detector as well:

```sh
go test -race ./...
```

### Run static checks

```sh
go vet ./...
```

The repository's development scripts also provide generation, linting, testing, building, and Docker lifecycle commands. From the repository root:

```sh
./scripts/dev.sh test
```

On Windows PowerShell:

```powershell
.\scripts\dev.ps1 test
```

See [Contributing](../CONTRIBUTING.md) for the expected validation checks and review process.

## Related documentation

| Document | Description |
|---|---|
| [Root README](../README.md) | Project overview and quick start |
| [Configuration](../docs/CONFIGURATION.md) | Environment variables and configuration behavior |
| [Game Development](../docs/GAME-DEVELOPMENT.md) | Ruleset implementation and lifecycle contracts |
| [Client Development](../docs/CLIENT-DEVELOPMENT.md) | Client implementation guidance |
| [Wire Protocol](../docs/PROTOCOL.md) | Protocol messages and semantics |
| [WebSocket Transport](../docs/WEBSOCKET.md) | Connection endpoint and origin policy |
| [Message Framing](../docs/FRAMING.md) | Wire framing specification |
| [Persistence](../docs/PERSISTENCE.md) | Storage backends and match recovery |
| [Server Operators](../docs/SERVER-OPERATORS.md) | Deployment and operational guidance |
| [Security](../docs/SECURITY.md) | Security boundaries and reporting |

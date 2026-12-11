# RAMServer-Core

**A reusable, authoritative multiplayer server core for turn-based games.**

RAMServer-Core provides the shared server infrastructure for multiplayer turn-based games. It manages connections and sessions, maintains authoritative game state, validates player actions through game-specific rulesets, and communicates with clients through a language-neutral Protocol Buffers protocol.

Developers can implement new games behind the public `game.Game` interface without reimplementing networking, session management, action validation, or state synchronization.

**Hosted service:** [https://ramserver-core.cloud.run/](https://ramserver-core.cloud.run/)  
**Client WebSocket endpoint:** `wss://ramserver-core.cloud.run/connect`

## Documentation

| I want to... | Documentation |
|---|---|
| Run or host a server | [Server Operations](docs/SERVER-OPERATORS.md), [Configuration](docs/CONFIGURATION.md), [Persistence](docs/PERSISTENCE.md) |
| Use the administrator API | [Admin Tools](docs/ADMIN-TOOLS.md) |
| Build a game ruleset | [Game Development](docs/GAME-DEVELOPMENT.md), [Game Contribution](docs/GAME-CONTRIBUTION.md) |
| Build a client | [Wire Protocol](docs/PROTOCOL.md), [Message Framing](docs/FRAMING.md), [WebSocket Transport](docs/WEBSOCKET.md), [Client Development](docs/CLIENT-DEVELOPMENT.md) |
| Propose a client for the project | [Featured Clients](docs/FEATURED-CLIENTS.md) |
| Contribute to the project | [Contributing](CONTRIBUTING.md), [Security](docs/SECURITY.md), [Code of Conduct](CODE_OF_CONDUCT.md) |
| Understand the project background | [Project Proposal](docs/PROJECT-PROPOSAL.md), [Requirements Specification](docs/REQUIREMENTS-SPECIFICATION.md), [Team Policies](docs/TEAM-POLICIES.md) |

## What RAMServer-Core provides

- **Authoritative gameplay:** the server validates actions and owns the canonical game state.
- **Extensible rulesets:** games implement a shared Go interface and provide game-specific action validation and state views.
- **Language-independent clients:** clients communicate using Protocol Buffers over a documented, versioned protocol.
- **Session management:** the server coordinates player identity, session membership, readiness, matches, reconnection, and state updates.
- **Persistent match data:** completed matches and their actions can be stored and retrieved through the configured persistence backend.
- **Operational controls:** administrators can inspect and manage sessions, connections, logs, and server metrics through a separate authenticated API.

The server is authoritative. Clients should render the state they receive and treat local predictions only as presentation; they must not assume that a locally calculated action is legal or has been accepted.

## Architecture

A client connects and authenticates, joins a game session, and exchanges requests with the server. The server associates each connection with an identity, checks membership and turn constraints, and delegates game-specific validation and state transitions to the selected ruleset. It then sends each participant the state view that the ruleset permits that participant to see.

The public game extension point is `server/game.Game`. Client implementations use the separate wire protocol and do not need to be written in Go.

The server supports WebSocket connections for its HTTP-based service and an optional raw TCP listener through the embeddable server facade. Both transports use the same application protocol and message framing.

See the [architecture diagrams](docs/diagrams/01_architecture_components.puml) for a visual overview.

## Included games

The server registers the following rulesets:

| Game ID | Description | Ruleset documentation |
|---|---|---|
| `chess` | Standard chess | [Chess](server/rulesets/chess/README.md) |
| `tictactoe` | Standard 3×3 tic-tac-toe | [Tic-tac-toe](server/rulesets/tictactoe/README.md) |
| `gofish` | Go Fish card game | [Go Fish](server/rulesets/gofish/README.md) |
| `ultimate_tictactoe` | Ultimate tic-tac-toe | [Ultimate Tic-tac-toe](server/rulesets/ultimatetictactoe/README.md) |
| `stub` | Test ruleset for development and protocol testing | Enabled with `RAMSERVER_STUB_GAME` |

Each ruleset defines its own player roles, start conditions, action encoding, state representation, validation, and match-ending behavior. See the corresponding ruleset README when implementing a client or contributing a game.

## Hosted server

The project-hosted service is available at:

| Service | Address |
|---|---|
| Website and health check | [https://ramserver-core.cloud.run/](https://ramserver-core.cloud.run/) |
| Gameplay WebSocket | `wss://ramserver-core.cloud.run/connect` |
| Administrator API | `https://ramserver-core.cloud.run/v1/` |

Clients should use the WebSocket endpoint for gameplay. The root HTTP endpoint returns a health response and can be used to check whether the service is responding.

See [WebSocket Transport](docs/WEBSOCKET.md) for connection, origin, and framing details.

## Quick start

The server can run through Docker Compose or directly with Go. Both methods use the same HTTP and WebSocket service and the same configuration system.

### Prerequisites

**Docker**

- [Docker Desktop](https://www.docker.com/products/docker-desktop/) with Docker Compose.

**Native Go**

- [Go 1.24 or later](https://go.dev/doc/install) ([downloads](https://go.dev/dl/)).
- Git.
- [Buf](https://buf.build/) for regenerating Protocol Buffers code.

### 1. Clone the repository

```sh
git clone https://github.com/stevenlagoy/ramserver-core.git
cd ramserver-core
```

### 2. Start with Docker Compose

From the repository root:

```sh
docker compose up --build
```

The server is available locally at:

- HTTP health endpoint: `http://127.0.0.1:8080/`
- Gameplay WebSocket: `ws://127.0.0.1:8080/connect`

Stop the server with `Ctrl+C`. To stop and remove the Compose containers:

```sh
docker compose down
```

Docker Compose is the simplest way to run the server without installing the Go toolchain.

### 3. Or run natively with Go

Native execution is useful when developing the server. It allows you to rebuild quickly, use Go debugging tools directly, run tests, and launch the other server programs against your local instance.

From the repository root:

```sh
cd server
go run ./cmd/ramserver
```

The default local address is `127.0.0.1:8080`. Configure the listening address through the environment:

Linux or macOS:

```sh
RAMSERVER_ADDR=127.0.0.1:8080 go run ./cmd/ramserver
```

Windows PowerShell:

```powershell
$env:RAMSERVER_ADDR = "127.0.0.1:8080"
go run ./cmd/ramserver
```

The local gameplay endpoint is:

```text
ws://127.0.0.1:8080/connect
```

Browser-based clients can connect from localhost development servers on any local development port. The server's origin policy permits local development origins without requiring an individual allowlist entry for each client. For deployed clients, configure the server's allowed origins through its configuration.

### 4. Connect a client

The included `leanclient` supports raw TCP addresses and WebSocket URLs. Use WebSocket to exercise the same transport used by the hosted service.

From the `server/` directory:

```sh
go run ./cmd/leanclient -addr ws://127.0.0.1:8080/connect -name Alice
```

To connect to the hosted server:

```sh
go run ./cmd/leanclient -addr wss://ramserver-core.cloud.run/connect -name Alice
```

For a test session using the optional stub game, start the server with `RAMSERVER_STUB_GAME` set, then enter `play stub` in the client.

## Configuration

RAMServer-Core uses a centralized, typed configuration system. Settings are loaded from environment variables, validated at startup, and passed to the relevant server components.

Configuration is organized by subsystem, including:

- **Transport:** listen address, connection timeouts, heartbeat interval, and outbound queue size.
- **Connection limits:** maximum concurrent connections and per-IP connection limits.
- **Sessions:** reconnect grace periods, session timeouts, and query timeouts.
- **Persistence:** backend selection, SQLite paths, Firestore project, and persistence retry behavior.
- **Administration:** listener address, token file, access policy, and operational limits.
- **WebSocket origins:** allowed browser origins and local development access.
- **Games:** optional ruleset configuration, including the test-only stub game.

The same environment-based configuration is used for local execution, Docker Compose, and Cloud Run. Deployment-specific differences are expressed through configuration values rather than separate server implementations.

To inspect the effective configuration, use:

```sh
go run ./cmd/ramserver -print-config
```

Sensitive values are redacted in the displayed configuration.

See [Configuration](docs/CONFIGURATION.md) for the complete setting reference, defaults, and deployment examples.

## Programs in `server/cmd/`

The repository includes four command-line programs:

| Program | Purpose |
|---|---|
| `ramserver` | Runs the HTTP and WebSocket game server. |
| `ramadmin` | Connects to the authenticated administrator API to inspect and manage sessions, connections, logs, and metrics. |
| `leanclient` | Interactive manual-testing client for connecting, authenticating, joining sessions, and sending protocol messages. |
| `loadtest` | Runs a bounded WebSocket load test against a local server and writes a JSON results report. |

Run a program from the `server/` directory with `go run ./cmd/<program>`. Each program provides its own help output where applicable.

## Embedding the server

External developers can embed RAMServer-Core in their own Go applications through the public `server/ramserver` package.

The facade exposes the server configuration, game registry integration, persistence setup, HTTP/WebSocket handler, and raw TCP serving interface. Applications can register their own rulesets and use the same server internals as the standalone executable.

See [Server Development](server/README.md) for package organization and embedding examples.

## Repository layout

| Path | Contents |
|---|---|
| `server/` | Go server module, public game API, rulesets, internal packages, and command-line programs |
| `proto/` | Protocol Buffer source definitions |
| `docs/` | Protocol, transport, development, operations, and project documentation |
| `scripts/` | Development and multi-client helper scripts |
| `clients/` | Client implementations maintained separately from the server module |

## Development scripts

The repository includes equivalent development scripts for Bash and PowerShell.

From the repository root:

| Command | Purpose |
|---|---|
| `scripts/dev.sh generate` / `scripts/dev.ps1 generate` | Regenerate Protocol Buffers code with Buf |
| `scripts/dev.sh lint` / `scripts/dev.ps1 lint` | Run Buf lint and `go vet` |
| `scripts/dev.sh test` / `scripts/dev.ps1 test` | Run Go tests with the race detector |
| `scripts/dev.sh build` / `scripts/dev.ps1 build` | Build the Go packages |
| `scripts/dev.sh up` / `scripts/dev.ps1 up` | Build and start Docker Compose |
| `scripts/dev.sh down` / `scripts/dev.ps1 down` | Stop Docker Compose |

For multi-client testing, `scripts/leanclients.sh`, `scripts/leanclients.ps1`, and `scripts/leanclients.bat` launch multiple `leanclient` instances. The Bash script uses `tmux`.

## Tests and Protocol Buffers

Run the complete Go test suite from the repository root:

```sh
cd server
go test -race ./...
```

Run Buf lint from the repository root:

```sh
buf lint
```

Regenerate Protocol Buffers code after changing files under `proto/`:

```sh
buf generate
```

Generated code is kept in the server module and client-specific generated-code locations defined by the schema.

## Persistence

RAMServer-Core supports persistent match history and recovery of pending matches. Local deployments use SQLite, while the hosted deployment uses Firestore. The persistence layer is shared by the server's transports and rulesets.

See [Persistence](docs/PERSISTENCE.md) and [Configuration](docs/CONFIGURATION.md) for backend setup, storage paths, recovery behavior, and deployment configuration.

## Contributing

Contributions are welcome through the project's issue and pull-request process. Open an issue before beginning substantial work, especially for changes to the protocol, server architecture, or public APIs.

- New rulesets have dedicated [game contribution requirements](docs/GAME-CONTRIBUTION.md).
- Client implementations follow the [client development guide](docs/CLIENT-DEVELOPMENT.md).
- Security issues should be reported according to [Security](docs/SECURITY.md).

See [Contributing](CONTRIBUTING.md) for the review process and expected checks.

## License, notices, and branding

RAMServer-Core is distributed under the [Apache License, Version 2.0](LICENSE).

When redistributing the project or derivative works, comply with the license requirements, including providing a copy of the license, retaining applicable copyright and attribution notices, and marking modified files with notices describing changes. Applicable notices in `NOTICE` must also be retained.

Third-party dependency notices are collected in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

The project name and logos are separate from the source-code license. Apache 2.0 does not grant general permission to use project trademarks or imply endorsement. See [Branding](docs/branding/README.md) for the project name and logo usage terms.

# RAMServer Core

A Reusable Authoritative Multiplayer game server core. Game-agnostic server owns the game state and clients submit actions as requests.

**Project:** Reusable Authoritative Multiplayer Server Core (RAMServer)

**Course:** CS 56000 Software Engineering

**Term:** Fall 2026

#### Team:
- Heffelmire, Jacob : [heffjl03@pfw.edu](mailto:heffjl03@pfw.edu) / [jlheffelmire@gmail.com](mailto:jlheffelmire@gmail.com)
- Jones, Hayden : [jonehm05@pfw.edu](mailto:jonehm05@pfw.edu) / [jonehayhayd@gmail.com](mailto:jonehayhayd@gmail.com)
- LaGoy, Steven : [lagosm01@pfw.edu](mailto:lagosm01@pfw.edu) / [stevenlagoy@gmail.com](mailto:stevenlagoy@gmail.com)
- Mao, Aidan : [maoal01@pfw.edu](mailto:maoal01@pfw.edu) / [aidanmao2005@gmail.com](mailto:aidanmao2005@gmail.com)

## Repository Layout

| Path                                | Contents                                                             |
|-------------------------------------|----------------------------------------------------------------------|
| `proto/`                            | Wire protocol definitions (source of truth)                          |
| `server/cmd/ramserver/`             | Primary server entry point. Run with `go run ./...`                  |
| `server/cmd/leanclient/`            | Lightweight test client implementation. Run with `go run ./...`      |
| `server/internal/`                  | Go server code (`github.com/stevenlagoy/ramserver-core/server`)      |
| `server/game/`                      | Game interface for any ruleset running on RAMServer-Core             |
| `server/rulesets/`                  | Implementations of the Game interface                                |
| `server/rulesets/chess/`            | Ruleset for chess implementing the Game interface                    |
| `clients/chess/compiled_client/`    | Compiled-language chess client implementation in Java and Kotlin     |
| `clients/chess/interpreted_client/` | Interpreted-language chess client implementation in Python           |
| `clients/gofish/systems_client/`    | Systems-language Go Fish client implementation in C and C++          |
| `clients/gofish/web_client/`        | Web-based Go Fish client implementation in JavaScript and TypeScript |
| `clients/tictactoe/client/`         | Tic-Tac-Toe client implementation by an LLM                          |
| `docs/`                             | Team documentation for project management and communication          |
| `scripts/`                          | Developer convenience scripts                                        |

## Prerequisites

Install these before doing anything else

| Tool           | Version | Needed for            |
|----------------|---------|-----------------------|
| Go             | 1.24+   | Server                |
| Docker Desktop | current | Running the server    |
| Git            | 2.40+   | Everything            |
| buf            | 1.4x    | Regenerating protobuf |

Install `buf` (works on all three platforms, requires Go):

```
go install github.com/bufbuild/buf/cmd/buf@latest
```

If `buf` is not found afterward, add Go's bin directory to your Path:

- **Linux / macOS**: `export PATH="$PATH:$(go env GOPATH)/bin"` in your shell profile
- **Windows**: add `%USERPROFILE%\go\bin` to your PATH environment variable

## Getting started

### 1. Clone and enter the repository

**Linux / macOS (bash)**
```bash
git clone https://github.com/stevenlagoy/ramserver-core.git
cd ramserver-core
```

### 2. Generate protobuf code

Generated code is not committed. Run this after cloning and after any change to files under `proto/`. The command is identical on all platforms:

```
buf generate
```

### 3. Run the server

Identical on all platforms:

```
docker compose up --build
```

The server listens on `localhost:8080`. Stop it with `Ctrl+C` and remove the container with `docker compose down`.

### 4. Run the server without Docker (faster iteration)

**Linux / macOS (bash)**
```bash
cd server
go run ./cmd/ramserver
```

**Windows (cmd)**
```cmd
cd server
go run .\cmd\ramserver
```

### 5. Run the tests

**Linux / macOS (bash)**
```bash
cd server
go test -race ./...
```

**Windows (PowerShell / cmd)**
```cmd
cd server
go test -race ./...
```

`-race` requires a C toolchain on Windows. If it fails, drop the flag locally; CI runs the race detector on every pull request regardless.

## SQLite match persistence

The local TCP server creates an embedded SQLite database automatically when it
starts. No separate database server or manual schema installation is needed.
When launched from `server/`, the default file is `data/ramserver.sqlite`;
completed matches and their actions are stored there. Pending recovery records
are kept in `data/pending/` by default.

See the [SQLite persistence guide](docs/persistence.md) for configuration,
queries, Docker volume testing, failure recovery, and Firestore-backed Cloud Run deployment.

## Convenience scripts

**Linux / macOS (bash)**
```bash
./scripts/dev.sh generate # regenerate protobuf
./scripts/dev.sh test     # run server tests
./scripts/dev.sh up       # build and start the server in Docker
./scripts/leanclients.sh 3 # open 3 leanclients in one tmux window (needs tmux)
```

`leanclients.sh [count] [leanclient flags...]` opens one pane per client, named Player1 to PlayerN, and passes any extra flags (such as `-addr`) to every client. Close them all with `tmux kill-session -t leanclients`. The server allows 4 connections per IP address by default (`MaxConnectionsOneIP`), so more than 4 local clients are refused.

**Windows (PowerShell)**
```powershell
.\scripts\dev.ps1 generate # regenerate protobuf
.\scripts\dev.ps1 test     # run server tests
.\scripts\dev.ps1 up       # build and start the server in Docker
.\scripts\leanclients.ps1  # open 3 leanclients in one Windows Terminal window (needs wt.exe)
```

If PowerShell blocks any script, run:
`Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass`

`leanclients.ps1 [count] [leanclient flags...]` opens one pane per client, named Player1 to PlayerN, and passes any extra flags (such as `-addr`) to every client. The server allows 4 connections per IP address by default (`MaxConnectionsOneIP`), so more than 4 local clients are refused.

## Branches

| Branch     | Owners   | Scope                           |
|------------|----------|---------------------------------|
| `main`     | All four | Protected; requires 4 approvals |
| `server`   | All four | `server/`, `proto/`             |
| `client-1` | Pair TBD | `clients/client-1/`             |
| `client-2` | Pair TBD | `clients/client-2/`             |

Rebase your branch onto `main` before opening a pull request.

## Documentation

- [Wire protocol specification](proto/README.md)
- [Contributing guidelines](CONTRIBUTING.md)
- [Project Proposal](docs/PROJECT-PROPOSAL.md)
- [Team Policies](docs/TEAM-POLICIES.md)
- [Requirements Specification](docs/REQUIREMENTS-SPECIFICATION.md)
- [Chess Ruleset](server/rulesets/chess/README.md)

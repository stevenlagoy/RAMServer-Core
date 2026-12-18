# Configuration

RAMServer-Core reads operator-controlled settings from environment variables through the centralized `server/config` package. Configuration is grouped by deployment mode, server limits, sessions, persistence, administration, browser origins, and game registration.

The server loads and validates configuration at startup. Invalid values cause configuration loading to return an error rather than silently accepting an invalid setting.

## Deployment modes

`RAMSERVER_DEPLOYMENT_MODE` selects the deployment environment:

| Value | Default persistence backend | Listen address |
|---|---|---|
| `local` | SQLite | `127.0.0.1:8080`, unless overridden |
| `cloud` | Firestore | `:<PORT>`; `PORT` is required |

The default mode is `local`.

Cloud mode requires the hosting platform to provide `PORT`. The server listens on all interfaces at that port. In cloud mode, `RAMSERVER_ADDR` is not used.

In local mode, the listen address is selected in this order:

1. `RAMSERVER_ADDR`, if set.
2. `:<PORT>`, if `PORT` is set.
3. `127.0.0.1:8080`.

## Environment variable reference

Unset or empty variables use their documented defaults unless otherwise noted. String values are trimmed before use.

### Deployment and server

| Variable | Default | Description |
|---|---:|---|
| `RAMSERVER_DEPLOYMENT_MODE` | `local` | Deployment mode: `local` or `cloud`. |
| `RAMSERVER_ADDR` | `127.0.0.1:8080` | Local-mode HTTP/WebSocket listen address. Ignored in cloud mode. |
| `PORT` | Unset | Platform-provided port. Required in cloud mode; overrides the default local address when `RAMSERVER_ADDR` is unset. |
| `RAMSERVER_MAX_CONNECTIONS` | `16` | Maximum concurrent connections. |
| `RAMSERVER_MAX_CONNECTIONS_PER_IP` | `4` | Maximum concurrent connections from one IP address. |
| `RAMSERVER_READ_TIMEOUT` | `30s` | Maximum interval between received frames, including heartbeats. |
| `RAMSERVER_FIRST_MESSAGE_TIMEOUT` | `5s` | Time allowed for a new connection to send its first frame. |
| `RAMSERVER_WRITE_TIMEOUT` | `10s` | Write timeout for connection output. |
| `RAMSERVER_CLOSE_TIMEOUT` | `10s` | Time allowed for queued replies to flush before a connection closes. |
| `RAMSERVER_PING_INTERVAL` | `10s` | Interval for server heartbeat pings. Must be shorter than the read timeout. |
| `RAMSERVER_OUT_QUEUE_SIZE` | `32` | Maximum queued messages per client before a slow client is dropped. |
| `RAMSERVER_HTTP_READ_HEADER_TIMEOUT` | `10s` | HTTP request-header read timeout. |
| `RAMSERVER_SHUTDOWN_TIMEOUT` | `10s` | Graceful HTTP server shutdown timeout. |

Connection limits should account for the expected number of simultaneous players, spectators, and administrative headroom. The per-IP limit can affect users sharing a public IP address, such as players behind the same NAT gateway.

### Sessions

| Variable | Default | Description |
|---|---:|---|
| `RAMSERVER_RECONNECT_GRACE` | `15s` | Time a disconnected player retains their seat while reconnecting. |

The reconnect grace period must be greater than zero. Reconnect credentials are separate from session join tokens.

### Persistence

| Variable | Default | Description |
|---|---|---|
| `RAMSERVER_PERSISTENCE_BACKEND` | `sqlite` locally; `firestore` in cloud mode | Selects `sqlite` or `firestore`. |
| `RAMSERVER_DB_PATH` | `data/ramserver.sqlite` | SQLite database file path. |
| `RAMSERVER_PENDING_DIR` | `pending/` beside the SQLite database | Directory for SQLite pending-match recovery files. |
| `FIRESTORE_PROJECT_ID` | Value of `GOOGLE_CLOUD_PROJECT`, if set | Google Cloud project used by Firestore. |
| `GOOGLE_CLOUD_PROJECT` | Unset | Fallback project ID when `FIRESTORE_PROJECT_ID` is unset. |
| `RAMSERVER_RECOVERY_TIMEOUT` | `30s` | Maximum time allowed to replay pending matches during startup. |

The default backend depends on deployment mode. Setting `RAMSERVER_PERSISTENCE_BACKEND` explicitly overrides that default.

Firestore requires a project ID from `FIRESTORE_PROJECT_ID` or `GOOGLE_CLOUD_PROJECT`. SQLite path settings are relevant when SQLite is selected.

The pending directory defaults to a directory named `pending` beside the configured database file. Relative paths resolve from the server process's working directory.

See [Persistence](persistence.md) for database layout, recovery behavior, backups, and Firestore deployment requirements.

### Administration

| Variable | Default | Description |
|---|---|---|
| `RAMSERVER_ADMIN_ADDR` | Empty (disabled) | Address for the optional administration HTTP listener. |
| `RAMSERVER_ADMIN_TOKENS_FILE` | Empty | Path to the administrator token-hash file. |
| `RAMSERVER_ADMIN_ALLOW_NONLOOPBACK` | `false` | Allows the admin listener to bind to a non-loopback address when set to `1` or `true`. |
| `RAMSERVER_ADMIN_LOG_LINES` | `2000` | Number of recent log lines retained in memory for the administration API. |

The administration listener is disabled when `RAMSERVER_ADMIN_ADDR` is empty. Keep it private and do not expose it directly to the public internet.

`RAMSERVER_ADMIN_ALLOW_NONLOOPBACK` accepts `1` or `true`, case-insensitively. Other values are treated as false.

The token file contains administrator names and token hashes, not personal bearer tokens. Keep it outside source control and restrict filesystem permissions.

See [Administration Tools](administration.md) for token management, listener setup, and API usage.

### Browser origins and game registration

| Variable | Default | Description |
|---|---|---|
| `RAMSERVER_ALLOWED_ORIGINS` | Empty | Comma-separated list of additional browser origins allowed to open WebSocket connections. |
| `RAMSERVER_STUB_GAME` | Empty | Registers the test-only `stub` game when set to any non-empty value. |

Origin entries are comma-separated and whitespace around entries is removed. Empty entries are ignored.

Use explicit trusted origins in production. The supported Origin policy and its security implications are documented in [Security](../security/implementation.md).

The stub game is intended for testing and development, not ordinary production use.

## Parsing and validation

Configuration values are parsed according to their type:

- **Strings:** trimmed; an empty value uses the default.
- **Integers:** parsed as base-10 integers.
- **Durations:** parsed using Go duration syntax, such as `500ms`, `15s`, or `2m`.
- **Boolean flags:** true only for `1` or `true` (case-insensitive); other values are false.
- **Lists:** comma-separated strings with surrounding whitespace removed and empty entries discarded.

The following validation rules apply:

- Deployment mode must be `local` or `cloud`.
- Persistence backend must be `sqlite` or `firestore`.
- Firestore requires a project ID.
- Maximum connections, maximum connections per IP, outbound queue size, and retained admin log lines must each be at least `1`.
- Read, first-message, write, close, ping, HTTP header, shutdown, reconnect grace, and recovery timeouts must be greater than zero.
- `RAMSERVER_PING_INTERVAL` must be shorter than `RAMSERVER_READ_TIMEOUT`.
- Cloud mode requires `PORT`.

Invalid integers and durations produce configuration errors. The server reports configuration errors at startup; correct the environment variables before restarting it.

## Local development

The default configuration is intended for local development:

```sh
cd server
go run ./cmd/ramserver
```

Defaults:

```text
RAMSERVER_DEPLOYMENT_MODE=local
RAMSERVER_ADDR=127.0.0.1:8080
RAMSERVER_PERSISTENCE_BACKEND=sqlite
RAMSERVER_DB_PATH=data/ramserver.sqlite
RAMSERVER_PENDING_DIR=data/pending
```

To override selected values in a Unix-like shell:

```sh
export RAMSERVER_ADDR=127.0.0.1:9000
export RAMSERVER_MAX_CONNECTIONS=32
export RAMSERVER_ALLOWED_ORIGINS=http://localhost:3000,http://127.0.0.1:3000

cd server
go run ./cmd/ramserver
```

PowerShell equivalent:

```powershell
$env:RAMSERVER_ADDR = "127.0.0.1:9000"
$env:RAMSERVER_MAX_CONNECTIONS = "32"
$env:RAMSERVER_ALLOWED_ORIGINS = "http://localhost:3000,http://127.0.0.1:3000"

cd server
go run ./cmd/ramserver
```

## Docker Compose

The repository's Docker Compose deployment uses SQLite and a named volume for persistent data. The service listens on container port `8080`.

The Compose configuration supplies the container listen address:

```yaml
environment:
  RAMSERVER_DEPLOYMENT_MODE: local
  RAMSERVER_ADDR: ":8080"
  RAMSERVER_PERSISTENCE_BACKEND: sqlite
```

The named `ramserver-data` volume is mounted at `/app/data`. With the default database and pending paths, the resulting locations are:

```text
/app/data/ramserver.sqlite
/app/data/pending/
```

Start the service from the repository root:

```sh
docker compose up --build -d
docker compose logs --tail=80 server
```

To override settings, add them to the Compose service environment or provide them through the Compose environment file. Ensure the container user can write to both the database and pending directories.

Do not remove the named volume when restarting or recreating the service if its match records must be preserved.

See [Server Operators](operations.md) and [Persistence](persistence.md) for deployment and storage guidance.

## Google Cloud Run

Cloud Run should use cloud deployment mode and Firestore. Cloud Run supplies the `PORT` environment variable.

Example service environment:

```yaml
env:
  - name: RAMSERVER_DEPLOYMENT_MODE
    value: cloud
  - name: RAMSERVER_PERSISTENCE_BACKEND
    value: firestore
  - name: FIRESTORE_PROJECT_ID
    value: YOUR_PROJECT_ID
```

The server listens on `:<PORT>`. Do not set `RAMSERVER_ADDR` to override the Cloud Run port.

The Cloud Run runtime service account must have permission to access the Firestore database. Use the platform-provided service account credentials rather than packaging service-account key files in the container.

The Cloud Run deployment should keep a single maximum instance while active sessions and connections remain in process memory. Firestore persistence makes completed match records durable; it does not make live sessions shared between instances.

For the deployed service, also configure the appropriate administrator secret and browser-origin policy. Avoid embedding credentials or secret values in the service definition or repository.

See [Server Operators](operations.md), [Persistence](persistence.md), and [Security](../security/implementation.md) for the related deployment requirements.

## Related documentation

- [Server Operators](operations.md) — deployment, operations, and recovery.
- [Persistence](persistence.md) — SQLite, Firestore, match records, and recovery.
- [Administration Tools](administration.md) — administrator access and API.
- [Security](../security/implementation.md) — Origin policy, authentication, and security responsibilities.
- [WebSocket Transport](../protocol/websocket.md) — connection and transport behavior.

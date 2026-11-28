# SQLite match persistence

RAMServer's **local TCP mode** stores terminated matches in an embedded SQLite
file using the pure-Go `modernc.org/sqlite` driver. No separate SQLite server,
credentials, or manual schema setup are required. Starting the TCP server
creates the database as needed and applies its schema migration.

**Cloud Run limitation:** when the `PORT` environment variable is set,
`cmd/ramserver/main.go` starts an HTTP/WebSocket server using
`server.NewWebSocketHandler(...)` and returns **before initializing SQLite**.
Consequently, the Cloud Run mode in this branch does **not** save matches in
this database. Even after wiring it in, Cloud Run's ephemeral instance storage
is not a durable SQLite database location; a durable storage design would still
be required. Do not interpret a successful Cloud Run deployment as proof of
persisted match history.

## Quick start (local TCP)

With Go 1.24+ and generated protobuf code available, from the repository root:

```sh
buf generate
cd server
go run ./cmd/ramserver
```

`buf generate` runs from the repository root and is required on a fresh checkout
because generated protobuf code is not committed. The default TCP listen
address is `127.0.0.1:8080` (not a database port). When running from
`server/`, the default SQLite file is `data/ramserver.sqlite`; match rows
appear only once a supported terminal match has been saved.

Paths can be configured with environment variables:

| Variable | Default in local TCP mode | Meaning |
| --- | --- | --- |
| `RAMSERVER_DB_PATH` | `data/ramserver.sqlite` | SQLite file |
| `RAMSERVER_PENDING_DIR` | `data/pending` | Disk-backed match recovery files |
| `RAMSERVER_ADDR` | `127.0.0.1:8080` | TCP listen address |

`RAMSERVER_PENDING_DIR` actually defaults to a `pending/` directory **next to**
the configured DB file, so moving `RAMSERVER_DB_PATH` moves the default pending
directory too. Relative paths resolve from the server process's **working
directory**. Ensure both paths are writable and survive restarts.

## Database layout and inspection

The key tables are `client`, `session`, `match`, `match_participant`, and
`action_log`; `schema_migration` tracks applied migrations. `match` rows have
an ID unique across the database and a `(session_id, match_number)` pair
unique within a session. `match_participant` associates players with matches;
`action_log` retains recorded actions with sequence, outcome, payload,
timestamp, and state version. A nullable `seed` column is prepared for future
ruleset integration but seeds are not yet supplied automatically.

Open `server/data/ramserver.sqlite` with DB Browser for SQLite or `sqlite3`,
when using the default local path. Example queries:

```sql
SELECT match_id, session_id, match_number, game_id,
       action_count, termination_reason, is_draw, ended_at
FROM "match"
ORDER BY match_id DESC;

SELECT seq, client_id, outcome, state_version,
       CAST(payload AS TEXT) AS action_text
FROM action_log
WHERE match_id = 1
ORDER BY seq;
```

The text conversion is convenient for UCI chess moves. Payloads from other
games may be binary and not human-readable. Only actions recorded by the
session's match-action pipeline are included; early request-validation
rejections may not appear in `action_log`.

## Transactional saving, retries, and recovery

A session collects participants and actions while the game is active. On a
supported match termination, it builds a `MatchRecord`. The recoverable store:

1. Writes a JSON recovery file to the pending directory, syncs it, then
   publishes it via same-directory rename.
2. Attempts one SQLite transaction for the match, participants, and actions.
3. Retries SQLite `BUSY` / `LOCKED` errors with bounded delays and the caller's
   deadline. Identical repeated saves are idempotent; conflicting data is not.
4. Deletes the recovery file only after SQLite confirms success. If saving
   fails, the file is retained and logged.

On startup, the TCP server tries to recover pending records before it begins
accepting connections. Incomplete recovery is logged and startup continues;
there is no periodic retry worker. Pending files are **not** backups and
should not be deleted until their successful recovery is confirmed. Full
crash/power-loss immunity is not guaranteed, nor is restoration of matches that
were still in progress when the process stopped.

Historical match records are not currently deleted automatically. The database
supports retrieving a saved match by ID from Go, but client-facing lookup and
replay of persisted match history remain separate work. Forfeit and disconnect
policy belong to session/ruleset logic; not every possible abnormal termination
is currently connected to persistence.

## Local Docker Compose

Run from the **repository root**:

```sh
docker compose up --build -d
docker compose logs --tail=80 server
docker compose exec server sh -c 'id; ls -ld /app/data; test -w /app/data && echo writable'
```

Compose maps host port **8080** to container port **8080** and sets
`RAMSERVER_ADDR=:8080`. The named volume `ramserver-data` mounts at `/app/data`.
Compose explicitly sets `RAMSERVER_DB_PATH=/app/data/ramserver.sqlite` and
`RAMSERVER_PENDING_DIR=/app/data/pending` by default; both are retained in the
same volume. Set these via environment overrides only if the replacement paths
also use durable, writable storage.

The image uses a non-root `ramserver` user (UID 10001). Its Dockerfile prepares
`/app/data` as writable for **new** named volumes, but previously created
volumes may have different ownership and must be checked. To verify persistence,
finish a match, confirm it is in SQLite, restart the container **without
removing the named volume**, and confirm that the **same record** still exists:

```sh
docker compose restart server
docker compose cp server:/app/data/ramserver.sqlite ./verify.sqlite
```

Open `verify.sqlite` in a SQLite viewer and query `"match"`. For a consistent
snapshot of an actively written database, prefer SQLite's backup API rather
than relying on a live file copy. Avoid `docker compose down -v`: `-v` deletes
named volumes and their databases. The repository's test clients and automated
smoke tests can create a completed chess match before this check.

## Cloud deployment and operations

The repository includes a Cloud Build / Cloud Run deployment workflow. Its
HTTP/WebSocket startup path does **not** currently open or pass the SQLite
store, so it does not provide the same persistence behavior as local TCP or
Compose. Cloud Run's per-instance filesystem is ephemeral and multiple
instances may run concurrently; adding a local SQLite file there would not
provide durable, shared match history. Do not use an object-storage FUSE mount
as a drop-in SQLite file store without verifying required locking semantics.
A durable VM/container host with an attached persistent volume is a simpler
fit for this SQLite design; otherwise, a remote database backend would need
separate implementation.

Keep the SQLite database and pending recovery directory backed up using a
consistent strategy; SQLite's backup API is preferable for online backups.
The DB and recovery paths must be excluded from Git. Monitor startup logs for
unrecovered files, and plan schema migrations and any retention policy changes
explicitly before deployment.

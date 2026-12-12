# Match Persistence

RAMServer persists terminated match records using either an embedded SQLite database or Google Cloud Firestore. The persistence backend is selected through server configuration.

- **SQLite** is the default for local development and Docker Compose deployments.
- **Firestore** is used for Cloud Run deployments.
- Both backends implement the same persistence store interface.

Persistence covers completed or otherwise terminated matches. It does not provide durable storage for live sessions or unfinished game state.

For the complete list of environment variables, defaults, and deployment settings, see [Configuration](CONFIGURATION.md).

## Local SQLite

RAMServer uses the pure-Go `modernc.org/sqlite` driver. No separate database server, credentials, or manual schema setup are required. The server creates the database and applies schema migrations when it starts.

### Quick start

With Go 1.24+ and generated protobuf code available, run from the repository root:

```sh
buf generate
cd server
go run ./cmd/ramserver
```

The default listen address is `127.0.0.1:8080`. The default SQLite database path is `data/ramserver.sqlite`, relative to the server process's working directory.

A match record is written when a match terminates and persistence is enabled.

### SQLite configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `RAMSERVER_PERSISTENCE_BACKEND` | `sqlite` | Selects the persistence backend. |
| `RAMSERVER_DB_PATH` | `data/ramserver.sqlite` | SQLite database file. |
| `RAMSERVER_PENDING_DIR` | `pending/` next to the database file | Disk-backed recovery files for pending match records. |

`RAMSERVER_PENDING_DIR` defaults to a directory next to the configured database file. Changing `RAMSERVER_DB_PATH` therefore also changes the default pending directory.

Relative paths resolve from the server process's working directory. Ensure both locations are writable and stored on durable storage.

### Database layout

The principal tables are:

- `client`
- `session`
- `match`
- `match_participant`
- `action_log`
- `schema_migration`

The `match` table stores completed match metadata, including its database ID, session ID, match number, game ID, action count, termination reason, draw status, and timestamps.

`match_participant` associates players with matches and records participant information. `action_log` stores recorded actions, including sequence, client ID, outcome, payload, timestamp, and state version.

The schema includes a nullable `seed` column, but the current session persistence path does not populate it. Match seeds are retained in in-memory session history and included in client-facing `MatchResult` messages; they are not currently stored in SQLite or Firestore match records.

### Inspecting SQLite

With the default path, open `server/data/ramserver.sqlite` using DB Browser for SQLite or the `sqlite3` command-line tool.

Example queries:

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

The payload conversion is useful for text-based actions. Binary payloads from other games may not be human-readable.

The action log records actions that reach the session's match-action pipeline. Requests rejected before that point may not appear in the log.

## Transactional saving and recovery

When a match terminates, the session constructs a `MatchRecord` containing its metadata, participants, and recorded actions.

The local recoverable store follows this process:

1. Writes a JSON recovery file to the pending directory.
2. Syncs the file and publishes it using a same-directory rename.
3. Attempts to save the match, participants, and actions in one SQLite transaction.
4. Retries SQLite `BUSY` and `LOCKED` errors with bounded delays and the caller's deadline.
5. Deletes the recovery file only after SQLite confirms the save.

Identical repeated saves are idempotent; conflicting records are not accepted.

On startup, the server attempts to recover pending records before accepting connections. Incomplete recovery is logged, but startup continues. There is no periodic retry worker.

Pending files are recovery records, not backups. Do not delete them until successful recovery has been confirmed.

This mechanism improves recovery from interrupted writes, but does not guarantee immunity to every crash or power-loss scenario. It also does not restore matches that were still in progress when the process stopped.

## Docker Compose

The repository's Docker Compose configuration uses SQLite and mounts the database and pending directory in the named `ramserver-data` volume.

Run from the repository root:

```sh
docker compose up --build -d
docker compose logs --tail=80 server
docker compose exec server sh -c 'id; ls -ld /app/data; test -w /app/data && echo writable'
```

The service listens on container port `8080`, with `RAMSERVER_ADDR=:8080`. The volume mounts at `/app/data`; the default database and pending paths are:

```text
/app/data/ramserver.sqlite
/app/data/pending
```

The image runs as the non-root `ramserver` user (UID 10001). New named volumes are prepared with writable permissions, but previously created volumes may have different ownership. Verify permissions when migrating or reusing a volume.

To verify persistence:

1. Complete a match.
2. Confirm its record exists in SQLite.
3. Restart the server without removing the named volume.
4. Confirm the same record remains.

```sh
docker compose restart server
docker compose cp server:/app/data/ramserver.sqlite ./verify.sqlite
```

Inspect `verify.sqlite` with a SQLite viewer. For a consistent snapshot of an actively written database, prefer SQLite's backup API over a live file copy.

Avoid `docker compose down -v` when you want to preserve the database. The `-v` option removes named volumes.

## Google Cloud Run and Firestore

Cloud Run uses Google Cloud Firestore for durable match records. The Firestore adapter implements the same persistence store interface as SQLite.

The backend is configured with:

| Variable | Purpose |
| --- | --- |
| `RAMSERVER_PERSISTENCE_BACKEND=firestore` | Selects Firestore. |
| `FIRESTORE_PROJECT_ID` | Identifies the Google Cloud project. |

The Firestore adapter writes:

- Match documents to `ramserver_matches`.
- Session identity records to `ramserver_sessions`.

Each match document contains an encoded `MatchRecord`, including participants, actions, timestamps, and state versions.

Firestore transactions preserve unique `(session_id, match_number)` semantics. Identical retries succeed; conflicting duplicates fail. Match IDs on this backend are deterministic positive 63-bit identifiers, rather than SQLite autoincrement IDs.

### Deployment requirements

The `(default)` Firestore database must use Native mode. The Cloud Run service account needs appropriate Firestore permissions, such as `roles/datastore.user`.

Enable the Firestore API if necessary:

```sh
gcloud services enable firestore.googleapis.com --project=ramserver-core
```

Check whether a database already exists:

```sh
gcloud firestore databases list --project=ramserver-core
```

Create the default database only if it does not already exist:

```sh
gcloud firestore databases create --project=ramserver-core \
  --database='(default)' --location=us-east5 \
  --type=firestore-native --edition=standard
```

Choose the database location carefully; changing it later is not trivial.

Use a dedicated service account with least-privilege access. Do not package service-account key files in the container. Cloud Run's attached service account provides credentials to the Firestore SDK.

The deployment configuration must set the Firestore backend and project ID. See [Configuration](CONFIGURATION.md) and the repository's Cloud Build configuration for the deployed environment.

### Instance limitations

Firestore makes completed match records durable across Cloud Run instances. It does not make active sessions shared between instances or revisions.

The current server keeps lobby and active match state in process memory. The hosted deployment therefore uses a maximum of one instance. Increasing the instance count without shared session state would allow clients connected to different instances to observe different session state.

### Firestore limitations and retries

Firestore documents are limited to 1 MiB. The adapter caps serialized match records at 800 KiB to reserve room for document overhead. Larger records require a different storage layout, such as action subcollections or Cloud Storage.

Unlike local SQLite, Cloud Run does not have a durable local pending-record directory. The Firestore adapter relies on remote transactional writes, the SDK's transaction conflict retries, and additional bounded retries for transient gRPC failures:

- `UNAVAILABLE`
- `DEADLINE_EXCEEDED`
- `ABORTED`

Permanent failures, such as `PERMISSION_DENIED`, are not retried.

If all attempts fail, the session logs the persistence error but still finishes the match. The record may be lost if the instance stops. These retries improve availability; they do not guarantee durability during a prolonged outage. Stronger delivery guarantees require a separate durable queue or journal.

## Match history and random seeds

RAMServer maintains two distinct forms of match information.

### In-memory session history

While a session exists, it retains completed match results in memory. This history includes:

- Match result and termination reason.
- Turn count.
- Random seed.
- Original roster order and roles.
- Accepted actions.

The `MatchHistoryRequest` protocol operation retrieves this session history. The seed is also included in the client-facing `MatchResult` message when a match ends.

This history is not durable. It disappears when the session is removed or the server process stops.

### Persisted match records

SQLite and Firestore store terminated match records, including participant and action information. The current persistence path does not store the match seed.

Although the database schema contains a nullable seed column, it is not currently populated by session persistence.

Persisted records can be retrieved by match ID through the Go persistence interface. Client-facing history lookup and replay of persisted records are not currently provided by the protocol.

Local SQLite records are not automatically copied to Firestore.

## Development with the Firestore emulator

The Firestore emulator can test the cloud adapter without modifying production data.

Start the emulator in another terminal:

```sh
gcloud emulators firestore start --host-port=127.0.0.1:8085
```

Then, from the `server/` directory, run:

```sh
FIRESTORE_EMULATOR_HOST=127.0.0.1:8085 \
  go test ./internal/persistence \
  -run '^TestFirestoreEmulatorRoundTrip$' -count=1 -v
```

The emulator must be running, and the generated protobuf code and Go dependencies must be available.

Regular local development and Docker Compose should continue to use SQLite unless you specifically need to test Firestore behavior.

## Operational guidance

- Back up SQLite databases and pending recovery directories together.
- Prefer SQLite's backup API for online backups.
- Verify that database and pending-directory paths are writable and durable.
- Monitor startup logs for pending records that could not be recovered.
- Monitor Firestore quota, transaction failures, and write errors in Cloud Run logs.
- Define a retention policy for completed match records.
- Do not point SQLite at a Cloud Storage FUSE mount. It does not provide the locking and file-system semantics SQLite expects.

For environment variables, deployment modes, and backend selection, see [Configuration](CONFIGURATION.md).

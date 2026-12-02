# SQLite match persistence

RAMServer's **local TCP mode** stores terminated matches in an embedded SQLite
file using the pure-Go `modernc.org/sqlite` driver. No separate SQLite server,
credentials, or manual schema setup are required. Starting the TCP server
creates the database as needed and applies its schema migration.

**Cloud deployment:** local TCP and Docker Compose continue using SQLite.
When `PORT` is set, the HTTP/WebSocket service instead uses Google Cloud
Firestore for durable match records; this must be explicitly configured with
`RAMSERVER_PERSISTENCE_BACKEND=firestore` and `FIRESTORE_PROJECT_ID`. Cloud
Run's local disk is temporary and cannot safely host the shared SQLite file.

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

## Google Cloud Run persistence (Firestore)

Cloud Run uses the **same `persistence.Store` interface** as the local SQLite
implementation. It writes one Firestore document per completed match into
`ramserver_matches` and stores a separate `ramserver_sessions` identity record.
Each match document contains an encoded `MatchRecord` (including participants,
actions, timestamps, and state versions). Firestore transactions preserve
unique `(session_id, match_number)` semantics: identical retries succeed and
conflicting duplicates fail. Match IDs on this backend are deterministic,
positive 63-bit identifiers, **not** sequential SQLite autoincrement IDs.

**Data limitations:** Firestore documents are limited to 1 MiB. This adapter
caps serialized match records at 800 KiB to reserve overhead. Larger histories
will require moving actions into subcollections or Cloud Storage. Firestore
stores terminated matches, **not live game sessions**. `GetMatch` works through
the Go interface; persisted match history is not yet exposed via the client
protocol. SQLite records from local development are not copied to Firestore.

### One-time Google Cloud setup

Use the existing Google Cloud project in the repository's `cloudbuild.yaml`.
The project currently deploys `ramserver-core` in `us-east5`. You need the
Google Cloud SDK and permission to create a Firestore database and assign IAM
roles. The `(default)` database must be Firestore **Native mode**.

```sh
gcloud services enable firestore.googleapis.com --project=ramserver-core
# Check whether a Firestore database already exists before creating one.
gcloud firestore databases list --project=ramserver-core
gcloud firestore databases create --project=ramserver-core \
  --database='(default)' --location=us-east5 --type=firestore-native --edition=standard
```

The create command is required **only if the default database does not exist**.
Choose the location intentionally; changing a database location afterward is
not trivial. Google Cloud billing and quotas apply. Firestore offers a free
daily allowance for eligible standard databases, but usage beyond it is billed.

Create a dedicated service account and grant it least-privilege access to
Firestore. Do not ship service account key files in the container.

```sh
gcloud iam service-accounts create ramserver-persistence --project=ramserver-core \
  --display-name='RAMServer Firestore access'
gcloud projects add-iam-policy-binding ramserver-core \
  --member='serviceAccount:ramserver-persistence@ramserver-core.iam.gserviceaccount.com' \
  --role='roles/datastore.user'
gcloud run services update ramserver-core --region=us-east5 \
  --service-account=ramserver-persistence@ramserver-core.iam.gserviceaccount.com \
  --max-instances=1 \
  --update-env-vars=RAMSERVER_PERSISTENCE_BACKEND=firestore,FIRESTORE_PROJECT_ID=ramserver-core
```

`cloudbuild.yaml` also configures the Firestore backend environment variables
and a maximum of one instance for each deployment. The one-instance limit is
necessary **for now** because the server keeps active lobby and game state
in each process. Firestore makes completed matches durable but does not make
live sessions shared across instances or revisions.

To verify, deploy the updated image, connect two real WebSocket clients to
`wss://<cloud-run-service-url>/connect`, complete a match, then inspect
Firestore's `ramserver_matches` collection. Deploy or restart the service and
confirm the same match document still exists. Also test an unfinished match
interrupted by an orderly shutdown; Cloud Run can terminate abruptly, so
an in-flight match cannot be guaranteed durable unless the save completes.

**Failure-recovery difference:** local SQLite uses a *durable pending-record
directory* and disk-backed replay. Cloud Run does not have persistent local
storage, so the Firestore adapter relies on remote transactional writes,
the SDK's built-in transaction conflict retries, and three additional bounded
retries for transient gRPC failures (UNAVAILABLE, DEADLINE_EXCEEDED, ABORTED).
Permanent failures such as PERMISSION_DENIED are not retried. It does **not**
have the local disk-based pending-write recovery guarantee. When all attempts
fail, the session logs the error but still finishes the match; the record may
be lost if the Cloud Run instance stops. These retries improve availability,
**not guaranteed durability** during a prolonged outage. Stronger delivery
requires a separate durable queue or journal.

### Development with the Firestore emulator

A local Firestore emulator can test the cloud adapter without affecting
production data:

```sh
# Start the emulator in another terminal (requires gcloud emulator setup).
gcloud emulators firestore start --host-port=127.0.0.1:8085
# From server/, after `buf generate` and `go mod tidy`:
FIRESTORE_EMULATOR_HOST=127.0.0.1:8085 go test ./internal/persistence -run '^TestFirestoreEmulatorRoundTrip$' -count=1 -v
```

Regular local Docker Compose should remain on SQLite. Cloud Run's automatic
service account credentials are used by the Go Firestore SDK; no database
password or separate connection string is required.

## Operations and remaining limitations

Keep local SQLite databases and recovery directories backed up using a
consistent strategy; SQLite's backup API is preferable for online backups.
Monitor startup logs for unrecovered local files, monitor Firestore quota and
write failures in cloud logs, and plan retention explicitly. Do not attempt to
mount Google Cloud Storage FUSE and point SQLite at it: that mount does not
provide the locking and patching semantics expected by SQLite.

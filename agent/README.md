# RAMServer Agent

RAMServer Agent is a Python service that integrates the RAMServer-Core repository with a GitHub App. It receives GitHub webhooks, verifies their signatures, records delivery state, and retrieves issue or pull request metadata through the GitHub API. It can also post issue and pull request conversation comments through the GitHub API.

The agent is maintained separately from the Go server. Its deployment and production operations are managed separately from this repository's server deployment.

## Current capabilities

- GitHub App authentication using an RS256 application JWT and installation access tokens.
- Per-installation access-token caching.
- Authenticated GitHub API operations for retrieving issues and pull requests and creating conversation comments.
- Webhook signature verification using `X-Hub-Signature-256` and HMAC-SHA256.
- Webhook handling for the `issues`, `issue_comment`, and `pull_request` event types.
- Delivery deduplication and retry-aware processing using either an in-memory store or Firestore.
- Health endpoint at `GET /healthz`.

The current event handlers retrieve and log relevant GitHub metadata. They do not yet implement conversational agent behavior or automatic replies to comments.

## Requirements

- Python 3.12 or newer
- Git
- Node.js and npm only if using the optional Smee webhook relay client
- Google Cloud CLI only if running the Firestore emulator

## Local setup

Run the following commands from the `agent/` directory.

### 1. Create a virtual environment

PowerShell:

```powershell
py -3 -m venv .venv
.\.venv\Scripts\Activate.ps1
```

Install the project and development dependencies:

```powershell
python -m pip install --upgrade pip
python -m pip install -e ".[dev]"
```

### 2. Configure environment variables

Create a local environment file:

```powershell
Copy-Item .env.example .env
```

Set the required GitHub App values in `.env`:

| Variable | Required | Description |
|---|---:|---|
| `GITHUB_APP_ID` | For GitHub API access | Numeric GitHub App ID. |
| `GITHUB_PRIVATE_KEY` | For GitHub API access | Contents of the GitHub App private-key PEM file. The value must include the PEM header and footer and preserve its newlines. |
| `GITHUB_WEBHOOK_SECRET` | For webhook handling | Shared secret configured in the GitHub App webhook settings. It must match the value configured on GitHub. |
| `FIRESTORE_PROJECT_ID` | No | Google Cloud project ID. When set, the agent uses the `github_deliveries` Firestore collection. When omitted, it uses in-memory delivery storage. |

The following application settings are also supported:

| Variable | Default | Description |
|---|---|---|
| `APP_NAME` | `RAMServer Agent` | Application name. |
| `APP_VERSION` | `0.1.0` | Application version. |
| `ENVIRONMENT` | `development` | Environment label returned by the health endpoint. |
| `DEBUG` | `false` | FastAPI debug setting. |
| `LOG_LEVEL` | `INFO` | Logging verbosity. |

Environment variables take precedence over values in `.env`. In particular, a `GITHUB_PRIVATE_KEY` already set in the PowerShell process overrides the value in `.env`. After changing credentials, update any existing process-level environment variable and restart the application.

**Never commit `.env` files, private-key files, or webhook secrets.** The `.gitignore` excludes `.env` and `*.pem` files.

### 3. Start the application

```powershell
python -m uvicorn app.main:app --host 127.0.0.1 --port 8000 --reload
```

The local service is available at `http://127.0.0.1:8000`.

## GitHub App configuration

Install the GitHub App on the repository it should access. The current implementation requires these repository permissions:

| Permission | Access | Purpose |
|---|---|---|
| Metadata | Read-only | Repository metadata and installation access. |
| Issues | Read and write | Read issue metadata and create issue or pull request conversation comments. |
| Pull requests | Read-only | Read pull request metadata. |

Subscribe to these webhook events:

- Issues
- Issue comment
- Pull request

The webhook URL must point to the publicly reachable webhook endpoint:

```text
https://<public-host>/github/webhook
```

The local webhook route is `POST /github/webhook`. Configure the same webhook secret in the GitHub App settings and `GITHUB_WEBHOOK_SECRET`.

GitHub's `issue_comment` event covers conversation comments on both issues and pull requests. The implementation uses the Issues API endpoint for conversation comments on either kind of item.

## Local webhook testing with Smee

GitHub cannot send webhooks directly to a machine's `localhost` address. Smee can relay GitHub's public webhook requests to a locally running service for development and testing.

1. Create a channel at [smee.io](https://smee.io/).
2. Set the GitHub App webhook URL to the Smee channel URL and configure the webhook secret.
3. Start the local application on port `8000`.
4. Install the Smee client if necessary:

   ```powershell
   npm install --global smee-client
   ```

5. In another terminal, forward the channel to the local webhook route:

   ```powershell
   smee --url https://smee.io/<channel-id> --target http://127.0.0.1:8000/github/webhook
   ```

Keep both the application and Smee client running while testing. Smee is intended for development; keep the channel URL private and avoid sending sensitive payloads through a third-party relay.

## Firestore delivery storage

When `FIRESTORE_PROJECT_ID` is set, the application creates a Firestore async client using the runtime's Google credentials and stores webhook delivery records in the `github_deliveries` collection. On Google Cloud, use the service account attached to the runtime and grant it the required Firestore permissions; do not embed a service-account key in the application.

For local integration tests, start the Firestore emulator in a separate terminal:

```powershell
gcloud emulators firestore start --host-port=127.0.0.1:8085
```

Set the emulator variable in the terminal used to run the tests:

```powershell
$env:FIRESTORE_EMULATOR_HOST = "127.0.0.1:8085"
```

Run the Firestore integration tests:

```powershell
python -m pytest tests/github/test_firestore_deliveries.py -v
```

Without `FIRESTORE_EMULATOR_HOST`, those integration tests are skipped. The emulator setting is for local testing; it is not a production Firestore endpoint.

## API endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/healthz` | Returns the service health status and configured environment name. |
| `POST` | `/github/webhook` | Receives and verifies GitHub webhook deliveries. |
| `GET` | `/docs` | FastAPI interactive API documentation. |

Webhook requests are signature-verified before event processing. A valid GitHub `ping` event is acknowledged with HTTP `202`. Supported event deliveries are tracked by their GitHub delivery ID. Completed duplicate deliveries are acknowledged without being dispatched again. A delivery currently being processed receives a retryable response, and processing failures return HTTP `503` so GitHub can retry.

## Tests

Run the complete test suite:

```powershell
python -m pytest
```

Run a specific test module:

```powershell
python -m pytest tests/github/test_router.py -v
```

Firestore integration tests require the emulator as described above.

## Code quality

Run Ruff lint checks:

```powershell
python -m ruff check app tests
```

Check formatting:

```powershell
python -m ruff format --check app tests
```

Apply formatting:

```powershell
python -m ruff format app tests
```

## Project structure

```text
agent/
├── app/
│   ├── github/
│   │   ├── app_auth.py       # GitHub App JWT authentication
│   │   ├── client.py         # Authenticated GitHub REST API client
│   │   ├── deliveries.py     # In-memory and Firestore delivery stores
│   │   ├── dispatcher.py     # Event-to-handler dispatch
│   │   ├── events.py         # GitHub webhook event parsing
│   │   ├── handlers.py       # Issue, comment, and PR event handlers
│   │   ├── installation.py   # Installation access-token management
│   │   ├── router.py         # FastAPI webhook route
│   │   ├── service.py        # GitHub service facade
│   │   └── webhook.py        # Webhook signature verification
│   ├── config.py             # Environment-based settings
│   ├── logging_config.py     # Application logging configuration
│   └── main.py               # FastAPI application and lifespan
├── tests/                    # Unit and Firestore integration tests
├── .env.example
├── .gitignore
├── pyproject.toml
└── README.md
```

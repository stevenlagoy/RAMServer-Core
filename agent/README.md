# RAMServer Agent

The RAMServer Agent is a Python-based development assistant for the RAMServer-Core repository. It provides GitHub-integrated assistance for issue management, repository research, pull requests, and requirements traceability.

The agent is developed and deployed independently of the Go server.

## Requirements

- Python 3.12 or newer
- pip
- Git

## Local development

From the `agent/` directory, create and activate a virtual environment:

```powershell
py -3 -m venv .venv
.\.venv\Scripts\Activate.ps1
```

Install the project and development dependencies:

```powershell
python -m pip install --upgrade pip
python -m pip install -e ".[dev]"
```

Copy the example environment configuration:

```powershell
Copy-Item .env.example .env
```

Run the application:

```powershell
python -m uvicorn app.main:app --reload
```

The development server listens on `http://127.0.0.1:8000`.

## Endpoints

| Endpoint | Purpose |
|---|---|
| `GET /healthz` | Application health check |
| `GET /docs` | Interactive API documentation |

## Testing

Run the automated tests:

```powershell
python -m pytest
```

## Code quality

Run Ruff linting:

```powershell
python -m ruff check .
```

Check formatting:

```powershell
python -m ruff format --check .
```

Apply formatting:

```powershell
python -m ruff format .
```

## Configuration

Configuration is loaded from environment variables or an optional `.env` file.

| Variable | Default | Description |
|---|---|---|
| `APP_NAME` | `RAMServer Agent` | Application name |
| `APP_VERSION` | `0.1.0` | Application version |
| `ENVIRONMENT` | `development` | Execution environment |
| `DEBUG` | `false` | Enable FastAPI debug mode |
| `LOG_LEVEL` | `INFO` | Logging verbosity |

Environment variables take precedence over `.env` values.

Do not commit `.env` files or credentials.

## Project structure

```text
agent/
├── app/
│   ├── __init__.py
│   ├── config.py
│   ├── logging_config.py
│   └── main.py
├── tests/
│   ├── __init__.py
│   ├── test_config.py
│   ├── test_health.py
│   └── test_logging_config.py
├── .env.example
├── .gitignore
├── pyproject.toml
└── README.md
```

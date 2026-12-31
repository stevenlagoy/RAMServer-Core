
import hashlib
import hmac

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.github import router as github_router
from app.github.deliveries import InMemoryDeliveryStore
from app.main import app

client = TestClient(app)

SECRET = "test-webhook-secret"
PAYLOAD = (
    b'{"action":"opened",'
    b'"repository":{"full_name":"stevenlagoy/RAMServer-Core"},'
    b'"installation":{"id":67890},'
    b'"issue":{"number":42}}'
)

dispatched: list[str] = []


class MockGitHubHandlers:
    async def handle_issue(self, event):
        dispatched.append(event.delivery_id)

    async def handle_issue_comment(self, event):
        dispatched.append(event.delivery_id)

    async def handle_pull_request(self, event):
        dispatched.append(event.delivery_id)


def make_signature(payload: bytes = PAYLOAD) -> str:
    digest = hmac.new(
        SECRET.encode("utf-8"),
        payload,
        hashlib.sha256,
    ).hexdigest()
    return f"sha256={digest}"


@pytest.fixture
def configured_settings(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        github_router,
        "get_settings",
        lambda: Settings(
            github_webhook_secret=SECRET,
            _env_file=None,
        ),
    )


@pytest.fixture
def delivery_store(monkeypatch: pytest.MonkeyPatch) -> InMemoryDeliveryStore:
    store = InMemoryDeliveryStore()
    monkeypatch.setattr(
        app.state,
        "delivery_store",
        store,
        raising=False,
    )
    return store


@pytest.fixture
def mock_github_handlers(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        app.state,
        "github_service",
        None,
        raising=False,
    )
    monkeypatch.setattr(
        github_router,
        "get_github_handlers",
        lambda service: MockGitHubHandlers(),
    )


def webhook_headers(
    delivery_id: str = "test-delivery-123",
    event_type: str = "issues",
    payload: bytes = PAYLOAD,
) -> dict[str, str]:
    return {
        "X-Hub-Signature-256": make_signature(payload),
        "X-GitHub-Event": event_type,
        "X-GitHub-Delivery": delivery_id,
    }


def test_valid_webhook(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
    mock_github_handlers: None,
) -> None:
    dispatched.clear()

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=webhook_headers(),
    )

    assert response.status_code == 202
    assert dispatched == ["test-delivery-123"]


def test_invalid_signature(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    headers = webhook_headers()
    headers["X-Hub-Signature-256"] = "sha256=invalid"

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=headers,
    )

    assert response.status_code == 401


def test_unconfigured_webhook(
    monkeypatch: pytest.MonkeyPatch,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    monkeypatch.setattr(
        github_router,
        "get_settings",
        lambda: Settings(_env_file=None),
    )

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
    )

    assert response.status_code == 503


def test_missing_event_headers(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers={
            "X-Hub-Signature-256": make_signature(),
        },
    )

    assert response.status_code == 400


def test_duplicate_webhook_is_ignored(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
    mock_github_handlers: None,
) -> None:
    dispatched.clear()
    headers = webhook_headers("duplicate-test-delivery")

    first = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=headers,
    )
    second = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=headers,
    )

    assert first.status_code == 202
    assert second.status_code == 202
    assert dispatched == ["duplicate-test-delivery"]


def test_ping_event(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    ping_payload = b'{"zen":"Keep it logically awesome."}'

    response = client.post(
        "/github/webhook",
        content=ping_payload,
        headers=webhook_headers(
            "ping-test-delivery",
            "ping",
            ping_payload,
        ),
    )

    assert response.status_code == 202


def test_invalid_json_payload(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    payload = b'{"action":'

    response = client.post(
        "/github/webhook",
        content=payload,
        headers=webhook_headers(
            "invalid-json-delivery",
            payload=payload,
        ),
    )

    assert response.status_code == 400
    assert response.json()["detail"] == "Invalid JSON payload"


def test_non_object_json_payload(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    payload = b'["not", "an", "object"]'

    response = client.post(
        "/github/webhook",
        content=payload,
        headers=webhook_headers(
            "non-object-delivery",
            payload=payload,
        ),
    )

    assert response.status_code == 400
    assert response.json()["detail"] == (
        "Webhook payload must be a JSON object"
    )


def test_unsupported_event(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
) -> None:
    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=webhook_headers(
            "unsupported-event-delivery",
            "star",
        ),
    )

    assert response.status_code == 400
    assert "Unsupported GitHub event" in response.json()["detail"]


def test_failed_webhook_can_be_retried(
    configured_settings: None,
    delivery_store: InMemoryDeliveryStore,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    dispatched.clear()
    attempts = 0

    class FailingHandlers:
        async def handle_issue(self, event):
            nonlocal attempts
            attempts += 1
            if attempts == 1:
                raise RuntimeError("Temporary handler failure")

        async def handle_issue_comment(self, event):
            pass

        async def handle_pull_request(self, event):
            pass

    monkeypatch.setattr(
        github_router,
        "get_github_handlers",
        lambda service: FailingHandlers(),
    )

    headers = webhook_headers("retry-test-delivery")

    first = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=headers,
    )
    second = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=headers,
    )

    assert first.status_code == 503
    assert second.status_code == 202
    assert attempts == 2

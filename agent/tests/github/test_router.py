
import hashlib
import hmac

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.github import router as github_router
from app.github.deliveries import DeliveryStore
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


def make_signature() -> str:
    digest = hmac.new(
        SECRET.encode("utf-8"),
        PAYLOAD,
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


def test_valid_webhook(
    configured_settings: None,
    mock_github_handlers: None,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(github_router, "delivery_store", DeliveryStore())
    dispatched.clear()

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers={
            "X-Hub-Signature-256": make_signature(),
            "X-GitHub-Event": "issues",
            "X-GitHub-Delivery": "test-delivery-123",
        },
    )

    assert response.status_code == 202
    assert dispatched == ["test-delivery-123"]


def test_invalid_signature(
    configured_settings: None,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(github_router, "delivery_store", DeliveryStore())

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers={
            "X-Hub-Signature-256": "sha256=invalid",
            "X-GitHub-Event": "issues",
            "X-GitHub-Delivery": "invalid-signature-delivery",
        },
    )

    assert response.status_code == 401


def test_unconfigured_webhook(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        github_router,
        "get_settings",
        lambda: Settings(_env_file=None),
    )
    monkeypatch.setattr(github_router, "delivery_store", DeliveryStore())

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
    )

    assert response.status_code == 503


def test_missing_event_headers(
    configured_settings: None,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(github_router, "delivery_store", DeliveryStore())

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
    mock_github_handlers: None,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(github_router, "delivery_store", DeliveryStore())
    dispatched.clear()

    headers = {
        "X-Hub-Signature-256": make_signature(),
        "X-GitHub-Event": "issues",
        "X-GitHub-Delivery": "duplicate-test-delivery",
    }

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
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(github_router, "delivery_store", DeliveryStore())

    ping_payload = b'{"zen":"Keep it logically awesome."}'
    digest = hmac.new(
        SECRET.encode("utf-8"),
        ping_payload,
        hashlib.sha256,
    ).hexdigest()

    response = client.post(
        "/github/webhook",
        content=ping_payload,
        headers={
            "X-Hub-Signature-256": f"sha256={digest}",
            "X-GitHub-Event": "ping",
            "X-GitHub-Delivery": "ping-test-delivery",
        },
    )

    assert response.status_code == 202


def test_invalid_json_payload(
    configured_settings: None,
) -> None:
    payload = b'{"action":'

    digest = hmac.new(
        SECRET.encode("utf-8"),
        payload,
        hashlib.sha256,
    ).hexdigest()

    response = client.post(
        "/github/webhook",
        content=payload,
        headers={
            "X-Hub-Signature-256": f"sha256={digest}",
            "X-GitHub-Event": "issues",
            "X-GitHub-Delivery": "invalid-json-delivery",
        },
    )

    assert response.status_code == 400
    assert response.json()["detail"] == "Invalid JSON payload"


def test_non_object_json_payload(
    configured_settings: None,
) -> None:
    payload = b'["not", "an", "object"]'

    digest = hmac.new(
        SECRET.encode("utf-8"),
        payload,
        hashlib.sha256,
    ).hexdigest()

    response = client.post(
        "/github/webhook",
        content=payload,
        headers={
            "X-Hub-Signature-256": f"sha256={digest}",
            "X-GitHub-Event": "issues",
            "X-GitHub-Delivery": "non-object-delivery",
        },
    )

    assert response.status_code == 400
    assert response.json()["detail"] == (
        "Webhook payload must be a JSON object"
    )


def test_unsupported_event(
    configured_settings: None,
) -> None:
    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers={
            "X-Hub-Signature-256": make_signature(),
            "X-GitHub-Event": "star",
            "X-GitHub-Delivery": "unsupported-event-delivery",
        },
    )

    assert response.status_code == 400
    assert "Unsupported GitHub event" in response.json()["detail"]


def test_failed_webhook_can_be_retried(
    configured_settings: None,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        app.state,
        "github_service",
        None,
        raising=False,
    )

    store = DeliveryStore()
    monkeypatch.setattr(github_router, "delivery_store", store)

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

    headers = {
        "X-Hub-Signature-256": make_signature(),
        "X-GitHub-Event": "issues",
        "X-GitHub-Delivery": "retry-test-delivery",
    }

    with pytest.raises(RuntimeError, match="Temporary handler failure"):
        client.post(
            "/github/webhook",
            content=PAYLOAD,
            headers=headers,
        )

    response = client.post(
        "/github/webhook",
        content=PAYLOAD,
        headers=headers,
    )

    assert response.status_code == 202
    assert attempts == 2

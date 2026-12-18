import pytest

from app.github.events import parse_github_event


PAYLOAD = {
    "action": "opened",
    "repository": {"full_name": "stevenlagoy/RAMServer-Core"},
    "installation": {"id": 67890},
}


def test_parse_issue_event() -> None:
    event = parse_github_event("issues", "delivery-123", PAYLOAD)

    assert event.event_type == "issues"
    assert event.action == "opened"
    assert event.delivery_id == "delivery-123"
    assert event.repository == "stevenlagoy/RAMServer-Core"
    assert event.payload == PAYLOAD


@pytest.mark.parametrize(
    "event_type",
    ["issues", "issue_comment", "pull_request"],
)
def test_supported_event_types(event_type: str) -> None:
    event = parse_github_event(event_type, "delivery-123", PAYLOAD)

    assert event.event_type == event_type


def test_unsupported_event_type() -> None:
    with pytest.raises(ValueError, match="Unsupported GitHub event"):
        parse_github_event("push", "delivery-123", PAYLOAD)


def test_missing_action() -> None:
    with pytest.raises(ValueError, match="action"):
        parse_github_event(
            "issues",
            "delivery-123",
            {"repository": PAYLOAD["repository"]},
        )


def test_missing_repository() -> None:
    with pytest.raises(ValueError, match="repository"):
        parse_github_event(
            "issues",
            "delivery-123",
            {"action": "opened"},
        )


def test_missing_repository_name() -> None:
    with pytest.raises(ValueError, match="full_name"):
        parse_github_event(
            "issues",
            "delivery-123",
            {"action": "opened", "repository": {}},
        )


def test_missing_installation() -> None:
    with pytest.raises(ValueError, match="installation"):
        parse_github_event(
            "issues",
            "delivery-123",
            {
                "action": "opened",
                "repository": PAYLOAD["repository"],
            },
        )


def test_invalid_installation_id() -> None:
    with pytest.raises(ValueError, match="installation ID"):
        parse_github_event(
            "issues",
            "delivery-123",
            {
                **PAYLOAD,
                "installation": {"id": "67890"},
            },
        )
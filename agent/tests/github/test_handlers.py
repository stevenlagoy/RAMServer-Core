import asyncio
from unittest.mock import AsyncMock

import pytest

from app.github.events import GitHubEvent
from app.github.handlers import GitHubEventHandlers


@pytest.fixture
def service():
    mock = AsyncMock()
    mock.get_issue.return_value = {
        "number": 42,
        "title": "Test issue",
    }
    mock.get_pull_request.return_value = {
        "number": 17,
        "title": "Test pull request",
    }
    return mock


@pytest.fixture
def handlers(service):
    return GitHubEventHandlers(service)


def make_event(
    event_type: str,
    payload: dict,
) -> GitHubEvent:
    return GitHubEvent(
        event_type=event_type,
        action="opened",
        delivery_id="test-delivery",
        repository="stevenlagoy/RAMServer-Core",
        installation_id=67890,
        payload=payload,
    )


# Issue events

def test_handle_issue_retrieves_metadata(handlers, service):
    event = make_event(
        "issues",
        {"issue": {"number": 42}},
    )

    asyncio.run(handlers.handle_issue(event))

    service.get_issue.assert_awaited_once_with(
        67890,
        "stevenlagoy",
        "RAMServer-Core",
        42,
    )


@pytest.mark.parametrize(
    "issue",
    [
        None,
        "invalid",
        [],
    ],
)
def test_handle_issue_rejects_missing_or_invalid_issue(
    handlers,
    service,
    issue,
):
    event = make_event("issues", {"issue": issue})

    asyncio.run(handlers.handle_issue(event))

    service.get_issue.assert_not_awaited()


@pytest.mark.parametrize("number", [None, "42", True, 0.5])
def test_handle_issue_rejects_invalid_issue_number(
    handlers,
    service,
    number,
):
    event = make_event(
        "issues",
        {"issue": {"number": number}},
    )

    asyncio.run(handlers.handle_issue(event))

    service.get_issue.assert_not_awaited()


# Pull request events

def test_handle_pull_request_retrieves_metadata(handlers, service):
    event = make_event(
        "pull_request",
        {"pull_request": {"number": 17}},
    )

    asyncio.run(handlers.handle_pull_request(event))

    service.get_pull_request.assert_awaited_once_with(
        67890,
        "stevenlagoy",
        "RAMServer-Core",
        17,
    )


@pytest.mark.parametrize(
    "pull_request",
    [
        None,
        "invalid",
        [],
    ],
)
def test_handle_pull_request_rejects_invalid_payload(
    handlers,
    service,
    pull_request,
):
    event = make_event(
        "pull_request",
        {"pull_request": pull_request},
    )

    asyncio.run(handlers.handle_pull_request(event))

    service.get_pull_request.assert_not_awaited()


@pytest.mark.parametrize("number", [None, "17", True, 0.5])
def test_handle_pull_request_rejects_invalid_number(
    handlers,
    service,
    number,
):
    event = make_event(
        "pull_request",
        {"pull_request": {"number": number}},
    )

    asyncio.run(handlers.handle_pull_request(event))

    service.get_pull_request.assert_not_awaited()


# Issue comment events

def test_handle_issue_comment_retrieves_issue_context(
    handlers,
    service,
):
    event = make_event(
        "issue_comment",
        {
            "issue": {"number": 42},
            "comment": {
                "id": 12345,
                "body": "This is a test comment",
            },
        },
    )

    asyncio.run(handlers.handle_issue_comment(event))

    service.get_issue.assert_awaited_once_with(
        67890,
        "stevenlagoy",
        "RAMServer-Core",
        42,
    )


@pytest.mark.parametrize(
    "issue",
    [
        None,
        "invalid",
        [],
    ],
)
def test_handle_issue_comment_rejects_invalid_issue(
    handlers,
    service,
    issue,
):
    event = make_event(
        "issue_comment",
        {
            "issue": issue,
            "comment": {"id": 12345},
        },
    )

    asyncio.run(handlers.handle_issue_comment(event))

    service.get_issue.assert_not_awaited()


@pytest.mark.parametrize("number", [None, "42", True, 0.5])
def test_handle_issue_comment_rejects_invalid_number(
    handlers,
    service,
    number,
):
    event = make_event(
        "issue_comment",
        {
            "issue": {"number": number},
            "comment": {"id": 12345},
        },
    )

    asyncio.run(handlers.handle_issue_comment(event))

    service.get_issue.assert_not_awaited()


# API failure propagation

def test_issue_api_failure_propagates(handlers, service):
    service.get_issue.side_effect = RuntimeError("GitHub API failure")

    event = make_event(
        "issues",
        {"issue": {"number": 42}},
    )

    with pytest.raises(RuntimeError, match="GitHub API failure"):
        asyncio.run(handlers.handle_issue(event))


def test_pull_request_api_failure_propagates(handlers, service):
    service.get_pull_request.side_effect = RuntimeError(
        "GitHub API failure"
    )

    event = make_event(
        "pull_request",
        {"pull_request": {"number": 17}},
    )

    with pytest.raises(RuntimeError, match="GitHub API failure"):
        asyncio.run(handlers.handle_pull_request(event))


def test_issue_comment_api_failure_propagates(handlers, service):
    service.get_issue.side_effect = RuntimeError("GitHub API failure")

    event = make_event(
        "issue_comment",
        {
            "issue": {"number": 42},
            "comment": {"id": 12345},
        },
    )

    with pytest.raises(RuntimeError, match="GitHub API failure"):
        asyncio.run(handlers.handle_issue_comment(event))
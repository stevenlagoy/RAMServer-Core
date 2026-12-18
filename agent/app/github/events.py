from dataclasses import dataclass
from typing import Any, Literal


GitHubEventType = Literal["issues", "issue_comment", "pull_request"]

SUPPORTED_EVENTS = {
    "issues",
    "issue_comment",
    "pull_request",
}


@dataclass(frozen=True)
class GitHubEvent:
    event_type: GitHubEventType
    action: str
    delivery_id: str
    repository: str
    installation_id: int
    payload: dict[str, Any]


def parse_github_event(
    event_type: str,
    delivery_id: str,
    payload: dict[str, Any],
) -> GitHubEvent:
    if event_type not in SUPPORTED_EVENTS:
        raise ValueError(f"Unsupported GitHub event: {event_type}")

    action = payload.get("action")
    repository = payload.get("repository")

    if not isinstance(action, str) or not action:
        raise ValueError("GitHub event is missing a valid action")

    if not isinstance(repository, dict):
        raise ValueError("GitHub event is missing repository information")

    full_name = repository.get("full_name")

    if not isinstance(full_name, str) or not full_name:
        raise ValueError("GitHub event is missing repository full_name")

    if not delivery_id:
        raise ValueError("GitHub event is missing delivery ID")

    installation = payload.get("installation")

    if not isinstance(installation, dict):
        raise ValueError("GitHub event is missing installation information")

    installation_id = installation.get("id")

    if not isinstance(installation_id, int) or isinstance(installation_id, bool):
        raise ValueError("GitHub event is missing a valid installation ID")

    return GitHubEvent(
        event_type=event_type,
        action=action,
        delivery_id=delivery_id,
        repository=full_name,
        installation_id=installation_id,
        payload=payload,
    )
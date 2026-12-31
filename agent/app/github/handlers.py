import logging
from typing import Any

from app.github.events import GitHubEvent
from app.github.service import GitHubService

logger = logging.getLogger(__name__)


class GitHubEventHandlers:
    def __init__(self, service: GitHubService) -> None:
        self.service = service

    async def handle_issue(self, event: GitHubEvent) -> None:
        issue = event.payload.get("issue")

        if not isinstance(issue, dict):
            logger.warning("Issue event has no issue object")
            return

        issue_number = issue.get("number")

        if not isinstance(issue_number, int) or isinstance(issue_number, bool):
            logger.warning("Issue event has an invalid issue number")
            return

        owner, repository = event.repository.split("/", maxsplit=1)

        metadata = await self.service.get_issue(
            event.installation_id,
            owner,
            repository,
            issue_number,
        )

        logger.info(
            "Retrieved issue metadata: repository=%s issue=%s title=%s",
            event.repository,
            issue_number,
            metadata.get("title"),
        )

    async def handle_pull_request(self, event: GitHubEvent) -> None:
        pull_request = event.payload.get("pull_request")

        if not isinstance(pull_request, dict):
            logger.warning("Pull request event has no pull_request object")
            return

        pull_number = pull_request.get("number")

        if not isinstance(pull_number, int) or isinstance(pull_number, bool):
            logger.warning("Pull request event has an invalid number")
            return

        owner, repository = event.repository.split("/", maxsplit=1)

        metadata: dict[str, Any] = await self.service.get_pull_request(
            event.installation_id,
            owner,
            repository,
            pull_number,
        )

        logger.info(
            "Retrieved pull request metadata: repository=%s pull=%s title=%s",
            event.repository,
            pull_number,
            metadata.get("title"),
        )

    async def handle_issue_comment(self, event: GitHubEvent) -> None:
        issue = event.payload.get("issue")

        if not isinstance(issue, dict):
            logger.warning("Issue comment event has no issue object")
            return

        issue_number = issue.get("number")

        if not isinstance(issue_number, int) or isinstance(issue_number, bool):
            logger.warning("Issue comment event has an invalid issue number")
            return

        owner, repository = event.repository.split("/", maxsplit=1)

        metadata = await self.service.get_issue(
            event.installation_id,
            owner,
            repository,
            issue_number,
        )

        comment = event.payload.get("comment")
        comment_id = comment.get("id") if isinstance(comment, dict) else None

        logger.info(
            "Retrieved issue comment context: repository=%s issue=%s "
            "comment=%s title=%s",
            event.repository,
            issue_number,
            comment_id,
            metadata.get("title"),
        )
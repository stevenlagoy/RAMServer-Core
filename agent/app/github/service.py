from typing import Any

import httpx

from app.github.client import GitHubClient
from app.github.installation import GitHubAppAuthenticator


class GitHubService:
    def __init__(
        self,
        app_id: int,
        private_key: str,
        http_client: httpx.AsyncClient,
    ) -> None:
        self.authenticator = GitHubAppAuthenticator(
            app_id,
            private_key,
            http_client,
        )
        self.http_client = http_client

    async def _client_for_installation(
        self,
        installation_id: int,
    ) -> GitHubClient:
        token = await self.authenticator.get_installation_token(
            installation_id
        )
        return GitHubClient(token, self.http_client)

    async def get_issue(
        self,
        installation_id: int,
        owner: str,
        repository: str,
        issue_number: int,
    ) -> dict[str, Any]:
        client = await self._client_for_installation(installation_id)
        return await client.get_issue(owner, repository, issue_number)

    async def get_pull_request(
        self,
        installation_id: int,
        owner: str,
        repository: str,
        pull_number: int,
    ) -> dict[str, Any]:
        client = await self._client_for_installation(installation_id)
        return await client.get_pull_request(owner, repository, pull_number)

    async def create_comment(
        self,
        installation_id: int,
        owner: str,
        repository: str,
        issue_number: int,
        body: str,
    ) -> dict[str, Any]:
        client = await self._client_for_installation(installation_id)
        return await client.create_comment(
            owner,
            repository,
            issue_number,
            body,
        )
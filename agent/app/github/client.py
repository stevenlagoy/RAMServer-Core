from typing import Any
from urllib.parse import quote

import httpx

from app.github.installation import GITHUB_API_URL, GITHUB_API_VERSION


class GitHubClient:
    def __init__(
        self,
        access_token: str,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        if not access_token.strip():
            raise ValueError("GitHub access token must not be empty")

        self.access_token = access_token
        self.client = client

    def _headers(self) -> dict[str, str]:
        return {
            "Accept": "application/vnd.github+json",
            "Authorization": f"Bearer {self.access_token}",
            "X-GitHub-Api-Version": GITHUB_API_VERSION,
        }

    async def _request(
        self,
        method: str,
        path: str,
        **kwargs: Any,
    ) -> Any:
        url = f"{GITHUB_API_URL}{path}"
        headers = {**self._headers(), **kwargs.pop("headers", {})}

        if self.client is not None:
            response = await self.client.request(
                method,
                url,
                headers=headers,
                **kwargs,
            )
        else:
            async with httpx.AsyncClient(timeout=10.0) as client:
                response = await client.request(
                    method,
                    url,
                    headers=headers,
                    **kwargs,
                )

        response.raise_for_status()
        return response.json()

    async def get_issue(
        self,
        owner: str,
        repository: str,
        issue_number: int,
    ) -> dict[str, Any]:
        repository_path = (
           f"/repos/{quote(owner, safe='')}/{quote(repository, safe='')}"
        )
        data = await self._request(
            "GET",
            f"{repository_path}/issues/{issue_number}",
        )

        if not isinstance(data, dict):
            raise ValueError("GitHub returned an invalid issue response")

        return data

    async def get_pull_request(
        self,
        owner: str,
        repository: str,
        pull_number: int,
    ) -> dict[str, Any]:
        repository_path = (
           f"/repos/{quote(owner, safe='')}/{quote(repository, safe='')}"
        )
        data = await self._request(
            "GET",
            f"{repository_path}/pulls/{pull_number}",
        )

        if not isinstance(data, dict):
            raise ValueError("GitHub returned an invalid pull request response")

        return data

    async def create_comment(
        self,
        owner: str,
        repository: str,
        issue_number: int,
        body: str,
    ) -> dict[str, Any]:
        if not body.strip():
            raise ValueError("Comment body must not be empty")

        repository_path = (
           f"/repos/{quote(owner, safe='')}/{quote(repository, safe='')}"
        )
        data = await self._request(
            "POST",
            f"{repository_path}/issues/{issue_number}/comments",
            json={"body": body},
        )

        if not isinstance(data, dict):
            raise ValueError("GitHub returned an invalid comment response")

        return data
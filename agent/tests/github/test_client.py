import asyncio

import httpx
import pytest

from app.github.client import GitHubClient


TOKEN = "ghs_test_installation_token"


def test_get_issue() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.method == "GET"
        assert request.url.path == "/repos/stevenlagoy/RAMServer-Core/issues/42"
        assert request.headers["Authorization"] == f"Bearer {TOKEN}"

        return httpx.Response(
            200,
            json={
                "number": 42,
                "title": "Test issue",
                "state": "open",
            },
        )

    async def run() -> dict:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as http_client:
            client = GitHubClient(TOKEN, http_client)
            return await client.get_issue(
                "stevenlagoy",
                "RAMServer-Core",
                42,
            )

    issue = asyncio.run(run())

    assert issue["number"] == 42
    assert issue["title"] == "Test issue"


def test_get_pull_request() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.method == "GET"
        assert request.url.path == "/repos/stevenlagoy/RAMServer-Core/pulls/15"

        return httpx.Response(
            200,
            json={
                "number": 15,
                "title": "Test pull request",
                "state": "open",
                "merged": False,
            },
        )

    async def run() -> dict:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as http_client:
            client = GitHubClient(TOKEN, http_client)
            return await client.get_pull_request(
                "stevenlagoy",
                "RAMServer-Core",
                15,
            )

    pull_request = asyncio.run(run())

    assert pull_request["number"] == 15
    assert pull_request["title"] == "Test pull request"


def test_create_comment() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.method == "POST"
        assert request.url.path == (
            "/repos/stevenlagoy/RAMServer-Core/issues/42/comments"
        )
        assert request.read() == b'{"body":"Agent test comment"}'

        return httpx.Response(
            201,
            json={
                "id": 123456,
                "body": "Agent test comment",
            },
        )

    async def run() -> dict:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as http_client:
            client = GitHubClient(TOKEN, http_client)
            return await client.create_comment(
                "stevenlagoy",
                "RAMServer-Core",
                42,
                "Agent test comment",
            )

    comment = asyncio.run(run())

    assert comment["id"] == 123456
    assert comment["body"] == "Agent test comment"


def test_empty_access_token_rejected() -> None:
    with pytest.raises(ValueError, match="access token"):
        GitHubClient("  ")


def test_empty_comment_rejected() -> None:
    client = GitHubClient(TOKEN)

    with pytest.raises(ValueError, match="Comment body"):
        asyncio.run(
            client.create_comment(
                "stevenlagoy",
                "RAMServer-Core",
                42,
                "  ",
            )
        )
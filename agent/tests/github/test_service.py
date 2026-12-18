import asyncio

import httpx
import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import rsa
from datetime import datetime, timedelta, timezone

from app.github.service import GitHubService


@pytest.fixture
def private_key() -> str:
    key = rsa.generate_private_key(
        public_exponent=65537,
        key_size=2048,
    )

    return key.private_bytes(
        encoding=serialization.Encoding.PEM,
        format=serialization.PrivateFormat.PKCS8,
        encryption_algorithm=serialization.NoEncryption(),
    ).decode("utf-8")


def test_service_retrieves_issue(private_key: str) -> None:
    requests: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        requests.append(request)

        if request.url.path == "/app/installations/67890/access_tokens":
            return httpx.Response(
                201,
                json={
                    "token": "ghs_test_token",
                    "expires_at": (
                        datetime.now(timezone.utc) + timedelta(hours=1)
                    ).isoformat(),
                },
            )

        if request.url.path == "/repos/stevenlagoy/RAMServer-Core/issues/42":
            return httpx.Response(
                200,
                json={"number": 42, "title": "Test issue"},
            )

        return httpx.Response(404)

    async def run() -> dict:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as client:
            service = GitHubService(12345, private_key, client)
            return await service.get_issue(
                67890,
                "stevenlagoy",
                "RAMServer-Core",
                42,
            )

    issue = asyncio.run(run())

    assert issue["number"] == 42
    assert issue["title"] == "Test issue"
    assert len(requests) == 2
    assert requests[0].method == "POST"
    assert requests[1].method == "GET"
    assert requests[1].headers["Authorization"] == "Bearer ghs_test_token"


def test_service_creates_comment(private_key: str) -> None:
    requests: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        requests.append(request)

        if request.url.path == "/app/installations/67890/access_tokens":
            return httpx.Response(
                201,
                json={
                    "token": "ghs_test_token",
                    "expires_at": (
                        datetime.now(timezone.utc) + timedelta(hours=1)
                    ).isoformat(),
                },
            )

        if request.url.path.endswith("/issues/42/comments"):
            return httpx.Response(
                201,
                json={"id": 123, "body": "Agent comment"},
            )

        return httpx.Response(404)

    async def run() -> dict:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as client:
            service = GitHubService(12345, private_key, client)
            return await service.create_comment(
                67890,
                "stevenlagoy",
                "RAMServer-Core",
                42,
                "Agent comment",
            )

    comment = asyncio.run(run())

    assert comment["id"] == 123
    assert comment["body"] == "Agent comment"
    assert len(requests) == 2


def test_service_propagates_authentication_failure(
    private_key: str,
) -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(401, json={"message": "Bad credentials"})

    async def run() -> None:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as client:
            service = GitHubService(12345, private_key, client)
            await service.get_issue(
                67890,
                "stevenlagoy",
                "RAMServer-Core",
                42,
            )

    with pytest.raises(httpx.HTTPStatusError):
        asyncio.run(run())
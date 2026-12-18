import asyncio

import httpx
import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import rsa
from datetime import datetime, timedelta, timezone

from app.github.installation import GitHubAppAuthenticator


@pytest.fixture
def rsa_keys() -> tuple[str, str]:
    private_key = rsa.generate_private_key(
        public_exponent=65537,
        key_size=2048,
    )

    private_pem = private_key.private_bytes(
        encoding=serialization.Encoding.PEM,
        format=serialization.PrivateFormat.PKCS8,
        encryption_algorithm=serialization.NoEncryption(),
    ).decode("utf-8")

    public_pem = private_key.public_key().public_bytes(
        encoding=serialization.Encoding.PEM,
        format=serialization.PublicFormat.SubjectPublicKeyInfo,
    ).decode("utf-8")

    return private_pem, public_pem


def test_get_installation_token(rsa_keys: tuple[str, str]) -> None:
    private_key, _ = rsa_keys
    requests: list[httpx.Request] = []

    def handler(request: httpx.Request) -> httpx.Response:
        requests.append(request)
        return httpx.Response(
            201,
            json={
                "token": "ghs_test_installation_token",
                "expires_at": (
                    datetime.now(timezone.utc) + timedelta(hours=1)
                ).isoformat(),
            },
        )

    async def run() -> str:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as client:
            authenticator = GitHubAppAuthenticator(
                12345,
                private_key,
                client,
            )
            return await authenticator.get_installation_token(67890)

    token = asyncio.run(run())

    assert token == "ghs_test_installation_token"
    assert len(requests) == 1
    assert requests[0].method == "POST"
    assert requests[0].url.path == "/app/installations/67890/access_tokens"
    assert requests[0].headers["Authorization"].startswith("Bearer ")
    assert requests[0].headers["X-GitHub-Api-Version"] == "2022-11-28"


def test_invalid_installation_id(rsa_keys: tuple[str, str]) -> None:
    private_key, _ = rsa_keys
    authenticator = GitHubAppAuthenticator(12345, private_key)

    with pytest.raises(ValueError, match="Installation ID"):
        asyncio.run(authenticator.get_installation_token(0))


def test_missing_token_in_response(rsa_keys: tuple[str, str]) -> None:
    private_key, _ = rsa_keys

    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(201, json={"expires_at": "2026-12-18T13:00:00Z"})

    async def run() -> None:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as client:
            authenticator = GitHubAppAuthenticator(12345, private_key, client)
            await authenticator.get_installation_token(67890)

    with pytest.raises(ValueError, match="access token"):
        asyncio.run(run())


def test_github_api_error(rsa_keys: tuple[str, str]) -> None:
    private_key, _ = rsa_keys

    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(401, json={"message": "Bad credentials"})

    async def run() -> None:
        async with httpx.AsyncClient(
            transport=httpx.MockTransport(handler),
        ) as client:
            authenticator = GitHubAppAuthenticator(12345, private_key, client)
            await authenticator.get_installation_token(67890)

    with pytest.raises(httpx.HTTPStatusError):
        asyncio.run(run())
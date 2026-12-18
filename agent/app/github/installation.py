import asyncio
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from typing import Any

import httpx

from app.github.app_auth import create_app_jwt


GITHUB_API_URL = "https://api.github.com"
GITHUB_API_VERSION = "2022-11-28"

TOKEN_REFRESH_SKEW = timedelta(minutes=5)


@dataclass(frozen=True)
class InstallationToken:
    value: str
    expires_at: datetime


class GitHubAppAuthenticator:
    def __init__(
        self,
        app_id: int,
        private_key: str,
        client: httpx.AsyncClient | None = None,
    ) -> None:
        self.app_id = app_id
        self.private_key = private_key
        self.client = client

        self._token_cache: dict[int, InstallationToken] = {}
        self._locks: dict[int, asyncio.Lock] = {}

    @staticmethod
    def _now() -> datetime:
        return datetime.now(timezone.utc)

    def _get_lock(self, installation_id: int) -> asyncio.Lock:
        if installation_id not in self._locks:
            self._locks[installation_id] = asyncio.Lock()

        return self._locks[installation_id]

    def _get_cached_token(
        self,
        installation_id: int,
    ) -> str | None:
        cached = self._token_cache.get(installation_id)

        if cached is None:
            return None

        if cached.expires_at <= self._now() + TOKEN_REFRESH_SKEW:
            self._token_cache.pop(installation_id, None)
            return None

        return cached.value

    @staticmethod
    def _parse_expiration(value: Any) -> datetime:
        if not isinstance(value, str) or not value:
            raise ValueError("GitHub response is missing token expiration")

        try:
            expires_at = datetime.fromisoformat(
                value.replace("Z", "+00:00")
            )
        except ValueError:
            raise ValueError(
                "GitHub returned an invalid token expiration"
            ) from None

        if expires_at.tzinfo is None or expires_at.utcoffset() is None:
            raise ValueError(
                "GitHub returned a timezone-naive token expiration"
            )

        return expires_at.astimezone(timezone.utc)

    async def get_installation_token(
        self,
        installation_id: int,
    ) -> str:
        if installation_id <= 0:
            raise ValueError("Installation ID must be positive")

        cached_token = self._get_cached_token(installation_id)
        if cached_token is not None:
            return cached_token

        async with self._get_lock(installation_id):
            # Another coroutine may have refreshed the token while
            # this coroutine was waiting for the lock.
            cached_token = self._get_cached_token(installation_id)
            if cached_token is not None:
                return cached_token

            token = await self._request_installation_token(
                installation_id
            )

            self._token_cache[installation_id] = token
            return token.value

    async def _request_installation_token(
        self,
        installation_id: int,
    ) -> InstallationToken:
        jwt_token = create_app_jwt(self.app_id, self.private_key)

        headers = {
            "Accept": "application/vnd.github+json",
            "Authorization": f"Bearer {jwt_token}",
            "X-GitHub-Api-Version": GITHUB_API_VERSION,
        }

        url = (
            f"{GITHUB_API_URL}/app/installations/"
            f"{installation_id}/access_tokens"
        )

        if self.client is not None:
            response = await self.client.post(url, headers=headers)
        else:
            async with httpx.AsyncClient(timeout=10.0) as client:
                response = await client.post(url, headers=headers)

        response.raise_for_status()

        data: Any = response.json()
        if not isinstance(data, dict):
            raise ValueError("GitHub returned an invalid token response")

        token = data.get("token")
        if not isinstance(token, str) or not token:
            raise ValueError("GitHub response is missing an access token")

        expires_at = self._parse_expiration(data.get("expires_at"))

        if expires_at <= self._now() + TOKEN_REFRESH_SKEW:
            raise ValueError("GitHub returned an expired or near-expiry token")

        return InstallationToken(
            value=token,
            expires_at=expires_at,
        )
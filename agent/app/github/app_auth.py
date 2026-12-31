from datetime import UTC, datetime, timedelta

import jwt


def create_app_jwt(
    app_id: int,
    private_key: str,
    now: datetime | None = None,
) -> str:
    """Create a short-lived JWT for GitHub App authentication."""
    if app_id <= 0:
        raise ValueError("GitHub App ID must be positive")

    if not private_key.strip():
        raise ValueError("GitHub App private key must not be empty")

    current_time = now or datetime.now(UTC)

    if current_time.tzinfo is None:
        raise ValueError("Current time must be timezone-aware")

    issued_at = int(current_time.timestamp()) - 60
    expires_at = int((current_time + timedelta(minutes=9)).timestamp())

    payload = {
        "iat": issued_at,
        "exp": expires_at,
        "iss": str(app_id),
    }

    private_key = private_key.replace("\\n", "\n")
    return jwt.encode(payload, private_key, algorithm="RS256")

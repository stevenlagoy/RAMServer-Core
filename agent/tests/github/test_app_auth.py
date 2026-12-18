from datetime import datetime, timezone

import jwt
import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import rsa

from app.github.app_auth import create_app_jwt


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


def test_create_app_jwt(rsa_keys: tuple[str, str]) -> None:
    private_key, public_key = rsa_keys
    now = datetime(2026, 12, 18, 12, 0, tzinfo=timezone.utc)

    token = create_app_jwt(12345, private_key, now)

    claims = jwt.decode(
        token,
        public_key,
        algorithms=["RS256"],
        options={
            "verify_iat": False,
            "verify_exp": False,
        },
    )

    assert claims["iss"] == "12345"
    assert claims["iat"] == int(now.timestamp()) - 60
    assert claims["exp"] == int(now.timestamp()) + 9 * 60


def test_invalid_app_id(rsa_keys: tuple[str, str]) -> None:
    private_key, _ = rsa_keys

    with pytest.raises(ValueError, match="App ID"):
        create_app_jwt(0, private_key)


def test_empty_private_key() -> None:
    with pytest.raises(ValueError, match="private key"):
        create_app_jwt(12345, "  ")


def test_naive_datetime_rejected(rsa_keys: tuple[str, str]) -> None:
    private_key, _ = rsa_keys
    naive_time = datetime(2026, 12, 18, 12, 0)

    with pytest.raises(ValueError, match="timezone-aware"):
        create_app_jwt(12345, private_key, naive_time)
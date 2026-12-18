import hashlib
import hmac

from app.github.webhook import verify_webhook_signature


SECRET = "test-webhook-secret"
PAYLOAD = b'{"action":"opened","issue":{"number":42}}'


def make_signature(payload: bytes, secret: str = SECRET) -> str:
    digest = hmac.new(
        secret.encode("utf-8"),
        payload,
        hashlib.sha256,
    ).hexdigest()
    return f"sha256={digest}"


def test_valid_signature() -> None:
    signature = make_signature(PAYLOAD)

    assert verify_webhook_signature(PAYLOAD, signature, SECRET)


def test_invalid_signature() -> None:
    assert not verify_webhook_signature(PAYLOAD, "sha256=invalid", SECRET)


def test_missing_signature() -> None:
    assert not verify_webhook_signature(PAYLOAD, None, SECRET)


def test_wrong_algorithm_prefix() -> None:
    signature = make_signature(PAYLOAD).replace("sha256=", "sha1=")

    assert not verify_webhook_signature(PAYLOAD, signature, SECRET)


def test_tampered_payload() -> None:
    signature = make_signature(PAYLOAD)
    tampered_payload = b'{"action":"closed","issue":{"number":42}}'

    assert not verify_webhook_signature(tampered_payload, signature, SECRET)


def test_empty_secret() -> None:
    signature = make_signature(PAYLOAD, "")

    assert not verify_webhook_signature(PAYLOAD, signature, "")
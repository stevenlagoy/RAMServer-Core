from app.config import Settings


def test_default_settings() -> None:
    settings = Settings(_env_file=None)

    assert settings.app_name == "RAMServer Agent"
    assert settings.environment == "development"
    assert settings.debug is False
    assert settings.github_app_id is None
    assert settings.github_private_key is None
    assert settings.github_webhook_secret is None


def test_custom_settings() -> None:
    settings = Settings(
        app_name="Test Agent",
        environment="testing",
        debug=True,
        _env_file=None,
    )

    assert settings.app_name == "Test Agent"
    assert settings.environment == "testing"
    assert settings.debug is True


def test_github_settings() -> None:
    settings = Settings(
        github_app_id=12345,
        github_private_key="test-private-key",
        github_webhook_secret="test-secret",
        _env_file=None,
    )

    assert settings.github_app_id == 12345
    assert settings.github_private_key == "test-private-key"
    assert settings.github_webhook_secret == "test-secret"
from app.config import Settings


def test_default_settings() -> None:
    settings = Settings(_env_file=None)

    assert settings.app_name == "RAMServer Agent"
    assert settings.environment == "development"
    assert settings.debug is False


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

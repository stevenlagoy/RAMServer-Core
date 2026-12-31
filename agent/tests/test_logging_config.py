import logging

from app.logging_config import configure_logging


def test_configure_logging() -> None:
    configure_logging()

    root_logger = logging.getLogger()

    assert root_logger.level == logging.INFO
    assert len(root_logger.handlers) > 0

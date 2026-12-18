# RAMServer-Core/agent/app/github/dispatcher.py

import logging
from collections.abc import Awaitable, Callable

from app.github.events import GitHubEvent

logger = logging.getLogger(__name__)

EventHandler = Callable[[GitHubEvent], Awaitable[None]]


async def log_unimplemented_event(event: GitHubEvent) -> None:
    logger.info(
        "Received GitHub event without an implementation: "
        "event=%s action=%s repository=%s delivery=%s",
        event.event_type,
        event.action,
        event.repository,
        event.delivery_id,
    )


class EventDispatcher:
    def __init__(self) -> None:
        self._handlers: dict[str, EventHandler] = {}

    def register(self, event_type: str, handler: EventHandler) -> None:
        self._handlers[event_type] = handler

    async def dispatch(self, event: GitHubEvent) -> None:
        handler = self._handlers.get(event.event_type)

        if handler is None:
            logger.warning(
                "No handler registered: event=%s delivery=%s",
                event.event_type,
                event.delivery_id,
            )
            return

        await handler(event)
import asyncio

from app.github.dispatcher import EventDispatcher
from app.github.events import GitHubEvent


def test_dispatch_calls_registered_handler() -> None:
    dispatcher = EventDispatcher()
    received: list[GitHubEvent] = []

    async def handler(event):
        received.append(event)

    dispatcher.register("issues", handler)

    event = GitHubEvent(
        event_type="issues",
        action="opened",
        delivery_id="delivery-123",
        repository="stevenlagoy/RAMServer-Core",
        installation_id=67890,
        payload={},
    )

    asyncio.run(dispatcher.dispatch(event))

    assert received == [event]


def test_dispatch_without_handler_does_not_raise() -> None:
    dispatcher = EventDispatcher()

    event = GitHubEvent(
        event_type="pull_request",
        action="opened",
        delivery_id="delivery-123",
        repository="stevenlagoy/RAMServer-Core",
        installation_id=67890,
        payload={},
    )

    asyncio.run(dispatcher.dispatch(event))
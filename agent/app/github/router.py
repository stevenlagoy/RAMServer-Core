import json
import logging

from fastapi import APIRouter, HTTPException, Request, Response, status

from app.config import get_settings
from app.github.webhook import verify_webhook_signature
from app.github.events import parse_github_event
from app.github.deliveries import DeliveryStore
from app.github.dispatcher import EventDispatcher
from app.github.handlers import GitHubEventHandlers
from app.github.service import GitHubService

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/github", tags=["GitHub"])

delivery_store = DeliveryStore()


def get_github_handlers(
    service: GitHubService | None,
) -> GitHubEventHandlers:
    if service is None:
        raise HTTPException(
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            detail="GitHub App authentication is not configured",
        )

    return GitHubEventHandlers(service)


def create_event_dispatcher(
    handlers: GitHubEventHandlers,
) -> EventDispatcher:
    event_dispatcher = EventDispatcher()

    event_dispatcher.register("issues", handlers.handle_issue)
    event_dispatcher.register("issue_comment", handlers.handle_issue_comment)
    event_dispatcher.register("pull_request", handlers.handle_pull_request)

    return event_dispatcher


@router.post("/webhook", status_code=status.HTTP_202_ACCEPTED)
async def receive_webhook(request: Request) -> Response:
    settings = get_settings()

    if not settings.github_webhook_secret:
        raise HTTPException(
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            detail="GitHub webhook is not configured",
        )

    payload = await request.body()
    signature = request.headers.get("X-Hub-Signature-256")

    if not verify_webhook_signature(
        payload,
        signature,
        settings.github_webhook_secret,
    ):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Invalid webhook signature",
        )

    event_type = request.headers.get("X-GitHub-Event")
    delivery_id = request.headers.get("X-GitHub-Delivery")

    if not event_type or not delivery_id:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Missing GitHub event headers",
        )

    try:
        payload_data = json.loads(payload)
    except (json.JSONDecodeError, UnicodeDecodeError):
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Invalid JSON payload",
        ) from None

    if not isinstance(payload_data, dict):
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail="Webhook payload must be a JSON object",
        )

    if event_type == "ping":
        logger.info("Received GitHub webhook ping")
        return Response(status_code=status.HTTP_202_ACCEPTED)

    try:
        event = parse_github_event(event_type, delivery_id, payload_data)
    except ValueError as exc:
        raise HTTPException(
            status_code=status.HTTP_400_BAD_REQUEST,
            detail=str(exc),
        ) from exc

    if not delivery_store.claim(delivery_id):
        logger.info("Ignoring duplicate GitHub delivery: %s", delivery_id)
        return Response(status_code=status.HTTP_202_ACCEPTED)

    try:
        service = request.app.state.github_service
        handlers = get_github_handlers(service)
        event_dispatcher = create_event_dispatcher(handlers)

        await event_dispatcher.dispatch(event)

    except Exception:
        delivery_store.release(delivery_id)
        raise

    return Response(status_code=status.HTTP_202_ACCEPTED)
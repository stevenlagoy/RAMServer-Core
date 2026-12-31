
import logging
from contextlib import asynccontextmanager

import httpx
from fastapi import FastAPI
from google.cloud import firestore

from app.config import get_settings
from app.github.deliveries import (
    FirestoreDeliveryStore,
    InMemoryDeliveryStore,
)
from app.github.router import router as github_router
from app.github.service import GitHubService
from app.logging_config import configure_logging

settings = get_settings()


@asynccontextmanager
async def lifespan(app: FastAPI):
    configure_logging()

    logger = logging.getLogger(__name__)
    logger.info("Starting %s v%s", settings.app_name, settings.app_version)

    firestore_client = None

    if settings.firestore_project_id:
        firestore_client = firestore.AsyncClient(
            project=settings.firestore_project_id
        )
        app.state.delivery_store = FirestoreDeliveryStore(firestore_client)
        logger.info(
            "Using Firestore delivery storage in project %s",
            settings.firestore_project_id,
        )
    else:
        app.state.delivery_store = InMemoryDeliveryStore()
        logger.warning(
            "FIRESTORE_PROJECT_ID is not configured; "
            "using in-memory delivery storage"
        )

    try:
        async with httpx.AsyncClient(timeout=10.0) as client:
            app.state.github_http_client = client

            if settings.github_app_id and settings.github_private_key:
                app.state.github_service = GitHubService(
                    settings.github_app_id,
                    settings.github_private_key,
                    client,
                )
                logger.info("GitHub App integration initialized")
            else:
                app.state.github_service = None
                logger.warning("GitHub App authentication is not configured")

            yield
    finally:
        if firestore_client is not None:
            await firestore_client.close()

    logger.info("Shutting down %s", settings.app_name)


app = FastAPI(
    title=settings.app_name,
    description="GitHub development assistant for RAMServer-Core",
    version=settings.app_version,
    debug=settings.debug,
    lifespan=lifespan,
)

app.include_router(github_router)


@app.get("/healthz")
async def health_check() -> dict[str, str]:
    return {
        "status": "ok",
        "environment": settings.environment,
    }

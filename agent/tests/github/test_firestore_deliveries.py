import asyncio
import os
from datetime import timedelta
from uuid import uuid4

import pytest
from google.cloud import firestore

from app.github.deliveries import (
    DeliveryClaimResult,
    FirestoreDeliveryStore,
)

pytestmark = [
    pytest.mark.anyio,
    pytest.mark.skipif(
        not os.getenv("FIRESTORE_EMULATOR_HOST"),
        reason="Firestore emulator is not running",
    ),
]


@pytest.fixture
def anyio_backend() -> str:
    return "asyncio"


@pytest.fixture
async def store():
    client = firestore.AsyncClient(project="ramserver-test")

    # Isolate each test in its own collection.
    collection_name = f"github_deliveries_test_{uuid4().hex}"
    delivery_store = FirestoreDeliveryStore(
        client,
        collection_name=collection_name,
    )

    yield delivery_store

    client.close()


async def test_receive_and_claim_delivery(store) -> None:
    await store.receive("delivery-123", "issues")

    assert (
        await store.claim("delivery-123")
        == DeliveryClaimResult.CLAIMED
    )


async def test_duplicate_delivery_is_not_recreated(store) -> None:
    await store.receive("delivery-123", "issues")
    await store.claim("delivery-123")
    await store.complete("delivery-123")

    # Receiving the same delivery again must not reset its status.
    await store.receive("delivery-123", "issues")

    assert (
        await store.claim("delivery-123")
        == DeliveryClaimResult.COMPLETED
    )


async def test_failed_delivery_can_be_retried(store) -> None:
    await store.receive("delivery-123", "issues")
    await store.claim("delivery-123")
    await store.fail("delivery-123", "Temporary failure")

    assert (
        await store.claim("delivery-123")
        == DeliveryClaimResult.CLAIMED
    )


async def test_concurrent_claims_only_allow_one_claim(store) -> None:
    await store.receive("delivery-123", "issues")

    results = await asyncio.gather(
        store.claim("delivery-123"),
        store.claim("delivery-123"),
    )

    assert results.count(DeliveryClaimResult.CLAIMED) == 1
    assert results.count(DeliveryClaimResult.BUSY) == 1
    

async def test_expired_lease_allows_retry() -> None:
    client = firestore.AsyncClient(project="ramserver-test")
    delivery_store = FirestoreDeliveryStore(
        client,
        collection_name=f"github_deliveries_test_{uuid4().hex}",
        lease_duration=timedelta(seconds=-1),
    )

    try:
        await delivery_store.receive("delivery-123", "issues")

        assert (
            await delivery_store.claim("delivery-123")
            == DeliveryClaimResult.CLAIMED
        )
        assert (
            await delivery_store.claim("delivery-123")
            == DeliveryClaimResult.CLAIMED
        )
    finally:
        client.close()


async def test_unknown_delivery_cannot_be_claimed(store) -> None:
    with pytest.raises(KeyError, match="Unknown delivery"):
        await store.claim("missing-delivery")
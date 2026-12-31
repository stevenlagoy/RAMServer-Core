
import asyncio
from datetime import timedelta

import pytest

from app.github.deliveries import (
    DeliveryClaimResult,
    InMemoryDeliveryStore,
)


@pytest.fixture
def anyio_backend() -> str:
    return "asyncio"


@pytest.mark.anyio
async def test_claim_new_delivery() -> None:
    store = InMemoryDeliveryStore()

    await store.receive("delivery-123", "issues")

    assert await store.claim("delivery-123") == DeliveryClaimResult.CLAIMED


@pytest.mark.anyio
async def test_reject_duplicate_delivery_while_processing() -> None:
    store = InMemoryDeliveryStore()

    await store.receive("delivery-123", "issues")

    assert await store.claim("delivery-123") == DeliveryClaimResult.CLAIMED
    assert await store.claim("delivery-123") == DeliveryClaimResult.BUSY


@pytest.mark.anyio
async def test_completed_delivery_is_not_claimed_again() -> None:
    store = InMemoryDeliveryStore()

    await store.receive("delivery-123", "issues")
    await store.claim("delivery-123")
    await store.complete("delivery-123")

    assert (
        await store.claim("delivery-123")
        == DeliveryClaimResult.COMPLETED
    )


@pytest.mark.anyio
async def test_failed_delivery_can_be_retried() -> None:
    store = InMemoryDeliveryStore()

    await store.receive("delivery-123", "issues")
    await store.claim("delivery-123")
    await store.fail("delivery-123", "Temporary failure")

    assert await store.claim("delivery-123") == DeliveryClaimResult.CLAIMED


@pytest.mark.anyio
async def test_different_deliveries_are_independent() -> None:
    store = InMemoryDeliveryStore()

    await store.receive("delivery-123", "issues")
    await store.receive("delivery-456", "pull_request")

    assert await store.claim("delivery-123") == DeliveryClaimResult.CLAIMED
    assert await store.claim("delivery-456") == DeliveryClaimResult.CLAIMED


@pytest.mark.anyio
async def test_concurrent_claims_only_allow_one_claim() -> None:
    store = InMemoryDeliveryStore()

    await store.receive("delivery-123", "issues")

    results = await asyncio.gather(
        *(store.claim("delivery-123") for _ in range(10))
    )

    assert results.count(DeliveryClaimResult.CLAIMED) == 1
    assert results.count(DeliveryClaimResult.BUSY) == 9


@pytest.mark.anyio
async def test_expired_processing_lease_allows_retry() -> None:
    store = InMemoryDeliveryStore(
        lease_duration=timedelta(seconds=-1)
    )

    await store.receive("delivery-123", "issues")

    assert await store.claim("delivery-123") == DeliveryClaimResult.CLAIMED
    assert await store.claim("delivery-123") == DeliveryClaimResult.CLAIMED


@pytest.mark.anyio
async def test_unknown_delivery_cannot_be_claimed() -> None:
    store = InMemoryDeliveryStore()

    with pytest.raises(KeyError, match="Unknown delivery"):
        await store.claim("missing-delivery")

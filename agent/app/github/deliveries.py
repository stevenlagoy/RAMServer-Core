
from datetime import UTC, datetime, timedelta
from enum import StrEnum
from typing import Protocol

from google.cloud import firestore

COLLECTION_NAME = "github_deliveries"
PROCESSING_LEASE = timedelta(minutes=5)


class DeliveryClaimResult(StrEnum):
    CLAIMED = "claimed"
    COMPLETED = "completed"
    BUSY = "busy"


class DeliveryRepository(Protocol):
    async def receive(self, delivery_id: str, event_type: str) -> None: ...

    async def claim(self, delivery_id: str) -> DeliveryClaimResult: ...

    async def complete(self, delivery_id: str) -> None: ...

    async def fail(self, delivery_id: str, error: str) -> None: ...


class InMemoryDeliveryStore:
    """Async in-memory delivery repository for tests and local development."""

    def __init__(
        self,
        lease_duration: timedelta = PROCESSING_LEASE,
    ) -> None:
        import asyncio

        self._records: dict[str, dict] = {}
        self._lock = asyncio.Lock()
        self._lease_duration = lease_duration

    async def receive(self, delivery_id: str, event_type: str) -> None:
        async with self._lock:
            now = datetime.now(UTC)
            self._records.setdefault(
                delivery_id,
                {
                    "event_type": event_type,
                    "status": "pending",
                    "attempt_count": 0,
                    "created_at": now,
                    "updated_at": now,
                    "lease_expires_at": None,
                    "last_error": None,
                },
            )

    async def claim(self, delivery_id: str) -> DeliveryClaimResult:
        async with self._lock:
            record = self._records.get(delivery_id)
            if record is None:
                raise KeyError(f"Unknown delivery: {delivery_id}")

            if record["status"] == "completed":
                return DeliveryClaimResult.COMPLETED

            now = datetime.now(UTC)
            lease_expires_at = record["lease_expires_at"]

            if (
                record["status"] == "processing"
                and lease_expires_at is not None
                and lease_expires_at > now
            ):
                return DeliveryClaimResult.BUSY

            record.update(
                {
                    "status": "processing",
                    "attempt_count": record["attempt_count"] + 1,
                    "updated_at": now,
                    "lease_expires_at": now + self._lease_duration,
                    "last_error": None,
                }
            )
            return DeliveryClaimResult.CLAIMED

    async def complete(self, delivery_id: str) -> None:
        async with self._lock:
            record = self._records[delivery_id]
            now = datetime.now(UTC)
            record.update(
                {
                    "status": "completed",
                    "updated_at": now,
                    "completed_at": now,
                    "lease_expires_at": None,
                    "last_error": None,
                }
            )

    async def fail(self, delivery_id: str, error: str) -> None:
        async with self._lock:
            record = self._records[delivery_id]
            now = datetime.now(UTC)
            record.update(
                {
                    "status": "failed",
                    "updated_at": now,
                    "lease_expires_at": None,
                    "last_error": error[:2000],
                }
            )


class FirestoreDeliveryStore:
    """Firestore-backed delivery repository using transactional claims."""

    def __init__(
        self,
        client: firestore.AsyncClient,
        collection_name: str = COLLECTION_NAME,
        lease_duration: timedelta = PROCESSING_LEASE,
    ) -> None:
        self._client = client
        self._collection = client.collection(collection_name)
        self._lease_duration = lease_duration

    async def receive(self, delivery_id: str, event_type: str) -> None:
        reference = self._collection.document(delivery_id)

        @firestore.async_transactional
        async def create_if_missing(transaction):
            snapshot = await reference.get(transaction=transaction)
            if not snapshot.exists:
                now = datetime.now(UTC)
                transaction.create(
                    reference,
                    {
                        "event_type": event_type,
                        "status": "pending",
                        "attempt_count": 0,
                        "created_at": now,
                        "updated_at": now,
                        "lease_expires_at": None,
                        "last_error": None,
                    },
                )

        await create_if_missing(self._client.transaction())

    async def claim(self, delivery_id: str) -> DeliveryClaimResult:
        reference = self._collection.document(delivery_id)

        @firestore.async_transactional
        async def claim_in_transaction(transaction):
            snapshot = await reference.get(transaction=transaction)
            if not snapshot.exists:
                raise KeyError(f"Unknown delivery: {delivery_id}")

            record = snapshot.to_dict()
            if record["status"] == "completed":
                return DeliveryClaimResult.COMPLETED

            now = datetime.now(UTC)
            lease_expires_at = record.get("lease_expires_at")

            if lease_expires_at is not None and lease_expires_at.tzinfo is None:
                lease_expires_at = lease_expires_at.replace(tzinfo=UTC)

            if (
                record["status"] == "processing"
                and lease_expires_at is not None
                and lease_expires_at > now
            ):
                return DeliveryClaimResult.BUSY

            transaction.update(
                reference,
                {
                    "status": "processing",
                    "attempt_count": record.get("attempt_count", 0) + 1,
                    "updated_at": now,
                    "lease_expires_at": now + self._lease_duration,
                    "last_error": None,
                },
            )
            return DeliveryClaimResult.CLAIMED

        return await claim_in_transaction(self._client.transaction())

    async def complete(self, delivery_id: str) -> None:
        now = datetime.now(UTC)
        await self._collection.document(delivery_id).update(
            {
                "status": "completed",
                "updated_at": now,
                "completed_at": now,
                "lease_expires_at": None,
                "last_error": None,
            }
        )

    async def fail(self, delivery_id: str, error: str) -> None:
        await self._collection.document(delivery_id).update(
            {
                "status": "failed",
                "updated_at": datetime.now(UTC),
                "lease_expires_at": None,
                "last_error": error[:2000],
            }
        )

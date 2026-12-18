from threading import Lock


class DeliveryStore:
    """Thread-safe in-memory store of processed GitHub delivery IDs."""

    def __init__(self) -> None:
        self._processed: set[str] = set()
        self._lock = Lock()

    def claim(self, delivery_id: str) -> bool:
        """Return True if this delivery ID is new; otherwise False."""
        with self._lock:
            if delivery_id in self._processed:
                return False

            self._processed.add(delivery_id)
            return True

    def release(self, delivery_id: str) -> None:
        """Allow a failed delivery to be retried."""
        with self._lock:
            self._processed.discard(delivery_id)
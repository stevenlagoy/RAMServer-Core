from app.github.deliveries import DeliveryStore


def test_claim_new_delivery() -> None:
    store = DeliveryStore()

    assert store.claim("delivery-123")


def test_reject_duplicate_delivery() -> None:
    store = DeliveryStore()

    assert store.claim("delivery-123")
    assert not store.claim("delivery-123")


def test_release_allows_retry() -> None:
    store = DeliveryStore()

    assert store.claim("delivery-123")
    store.release("delivery-123")

    assert store.claim("delivery-123")


def test_different_deliveries_are_independent() -> None:
    store = DeliveryStore()

    assert store.claim("delivery-123")
    assert store.claim("delivery-456")
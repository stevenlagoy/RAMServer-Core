package persistence

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRetryTransientFirestoreWrite(t *testing.T) {
	attempts := 0
	err := retryTransientFirestoreWrite(context.Background(), func() error {
		attempts++
		if attempts <= 2 {
			return status.Error(codes.Unavailable, "temporary outage")
		}
		return nil
	})
	if err != nil || attempts != 3 {
		t.Fatalf("expected third attempt to succeed; attempts=%d err=%v", attempts, err)
	}
}

func TestRetryTransientFirestoreWritePermanentError(t *testing.T) {
	attempts := 0
	denied := status.Error(codes.PermissionDenied, "IAM denied")
	err := retryTransientFirestoreWrite(context.Background(), func() error {
		attempts++
		return denied
	})
	if !errors.Is(err, denied) || attempts != 1 {
		t.Fatalf("permission error must fail immediately; attempts=%d err=%v", attempts, err)
	}
}

func TestRetryTransientFirestoreWriteExhausted(t *testing.T) {
	attempts := 0
	err := retryTransientFirestoreWrite(context.Background(), func() error {
		attempts++
		return status.Error(codes.DeadlineExceeded, "temporary service deadline")
	})
	if status.Code(err) != codes.DeadlineExceeded || attempts != 4 {
		t.Fatalf("expected four total attempts then failure; attempts=%d err=%v", attempts, err)
	}
}

func TestRetryTransientFirestoreWriteCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	attempts := 0
	err := retryTransientFirestoreWrite(ctx, func() error {
		attempts++
		cancel()
		return status.Error(codes.Unavailable, "temporary outage")
	})
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatalf("cancellation must halt retries; attempts=%d err=%v", attempts, err)
	}
}

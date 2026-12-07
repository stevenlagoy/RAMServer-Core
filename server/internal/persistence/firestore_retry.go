package persistence

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// retryTransientFirestoreWrite retries a complete idempotent write transaction
// when Firestore reports a temporary outage or a transaction could not finish.
// It does not retry permanent failures such as PermissionDenied or InvalidArgument.
// The SDK already retries some transaction conflicts; these bounded outer retries
// only cover failures that escape the SDK.
func retryTransientFirestoreWrite(ctx context.Context, write func() error) error {
	delays := [...]time.Duration{100 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond}
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := write()
		if err == nil {
			return nil
		}
		if attempt == len(delays) || !isTransientFirestoreError(err) {
			return err
		}
		timer := time.NewTimer(delays[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func isTransientFirestoreError(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Aborted:
		return true
	default:
		return false
	}
}

package marketdata

import (
	"context"
	"errors"
)

var (
	ErrReplayConfiguration = errors.New("invalid subscription replay configuration")
	ErrReplayUnstable     = errors.New("subscription set did not stabilize during replay")
)

// SubscriptionApplier reconciles the remote connection's complete desired
// subscription state. It must be idempotent: replay may be repeated when the
// local desired set changes during a pass. It must not mark the feed ready.
type SubscriptionApplier func(context.Context, []Subscription) error

// ReconcileSubscriptions replays a deterministic snapshot until its revision
// remains unchanged for a complete pass. A bounded retry count prevents
// reconnect from spinning forever under continuous subscription churn. The
// returned revision is the stable revision observed at completion; callers
// must still compare it with SnapshotWithRevision before declaring transport
// readiness because changes can occur immediately after this function returns.
func ReconcileSubscriptions(ctx context.Context, desired *SubscriptionSet, apply SubscriptionApplier, maxPasses int) (uint64, error) {
	if ctx == nil || desired == nil || apply == nil || maxPasses < 1 || maxPasses > 32 {
		return 0, ErrReplayConfiguration
	}

	for pass := 0; pass < maxPasses; pass++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		topics, revision := desired.SnapshotWithRevision()
		if err := apply(ctx, topics); err != nil {
			return 0, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		_, after := desired.SnapshotWithRevision()
		if revision == after {
			return revision, nil
		}
	}
	return 0, ErrReplayUnstable
}

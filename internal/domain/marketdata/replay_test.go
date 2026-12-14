package marketdata

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestReconcileSubscriptionsRepeatsWhenDesiredSetChangesDuringReplay(t *testing.T) {
	set := NewSubscriptionSet(4)
	if err := set.Add(Subscription{Channel: "ticker", Symbol: "BTC"}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	var observed [][]Subscription
	revision, err := ReconcileSubscriptions(context.Background(), set, func(_ context.Context, topics []Subscription) error {
		calls++
		observed = append(observed, append([]Subscription(nil), topics...))
		if calls == 1 {
			if err := set.Add(Subscription{Channel: "orderbook", Symbol: "ETH"}); err != nil {
				return err
			}
		}
		return nil
	}, 3)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if calls != 2 || revision != 2 {
		t.Fatalf("calls=%d revision=%d, want calls=2 revision=2", calls, revision)
	}
	if len(observed[0]) != 1 || len(observed[1]) != 2 {
		t.Fatalf("replayed snapshots: %#v", observed)
	}
	_, current := set.SnapshotWithRevision()
	if revision != current {
		t.Fatalf("returned revision %d != current %d", revision, current)
	}
}

func TestReconcileSubscriptionsFailsClosedOnContinuousChurn(t *testing.T) {
	set := NewSubscriptionSet(8)
	calls := 0
	_, err := ReconcileSubscriptions(context.Background(), set, func(_ context.Context, _ []Subscription) error {
		calls++
		return set.Add(Subscription{Channel: "ticker", Symbol: string(rune('A' + calls))})
	}, 2)
	if !errors.Is(err, ErrReplayUnstable) || calls != 2 {
		t.Fatalf("err=%v calls=%d, want unstable after two passes", err, calls)
	}
}

func TestReconcileSubscriptionsPropagatesApplyErrorWithoutRetry(t *testing.T) {
	set := NewSubscriptionSet(2)
	want := errors.New("socket replay failed")
	calls := 0
	_, err := ReconcileSubscriptions(context.Background(), set, func(context.Context, []Subscription) error {
		calls++
		return want
	}, 4)
	if !errors.Is(err, want) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestReconcileSubscriptionsRejectsInvalidConfiguration(t *testing.T) {
	set := NewSubscriptionSet(1)
	apply := func(context.Context, []Subscription) error { return nil }
	cases := []struct {
		ctx    context.Context
		set    *SubscriptionSet
		apply  SubscriptionApplier
		passes int
	}{
		{nil, set, apply, 1},
		{context.Background(), nil, apply, 1},
		{context.Background(), set, nil, 1},
		{context.Background(), set, apply, 0},
		{context.Background(), set, apply, 33},
	}
	for _, tc := range cases {
		if _, err := ReconcileSubscriptions(tc.ctx, tc.set, tc.apply, tc.passes); !errors.Is(err, ErrReplayConfiguration) {
			t.Fatalf("configuration %#v: got %v", tc, err)
		}
	}
}

func TestReconcileSubscriptionsDoesNotMutateDesiredStateThroughSnapshot(t *testing.T) {
	set := NewSubscriptionSet(2)
	if err := set.Add(Subscription{Channel: "ticker", Symbol: "BTC"}); err != nil {
		t.Fatal(err)
	}
	_, err := ReconcileSubscriptions(context.Background(), set, func(_ context.Context, topics []Subscription) error {
		topics[0].Symbol = "CORRUPTED"
		return nil
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := set.Snapshot(); !reflect.DeepEqual(got, []Subscription{{Channel: "ticker", Symbol: "BTC"}}) {
		t.Fatalf("desired state mutated through replay copy: %#v", got)
	}
}

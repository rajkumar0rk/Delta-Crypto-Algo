package marketdata

import (
	"testing"
	"time"
)

func TestFreshnessRecovery(t *testing.T) {
	var f Freshness
	now := time.Unix(100, 0)
	age := time.Second
	if f.Begin(0) || !f.Begin(1) || f.Healthy(1, now, age) {
		t.Fatal("invalid initial state")
	}
	if !f.Observe(1, now) || !f.Healthy(1, now.Add(age-time.Nanosecond), age) {
		t.Fatal("fresh observation rejected")
	}
	if f.Observe(1, now.Add(-age)) || f.Healthy(1, now.Add(age), age) {
		t.Fatal("regression or expiry accepted")
	}
	if f.Observe(1, now.Add(age)) || f.Begin(1) || !f.Begin(2) {
		t.Fatal("expiry must require a new generation")
	}
	f.Disconnect(1)
	if f.Observe(1, now) || !f.Observe(2, now) || !f.Healthy(2, now, age) {
		t.Fatal("generation isolation failed")
	}
	if f.Healthy(2, now.Add(-age), age) || f.Observe(2, now) {
		t.Fatal("clock regression must invalidate generation")
	}
}

func TestFreshnessDisconnect(t *testing.T) {
	var f Freshness
	now := time.Unix(100, 0)
	f.Begin(1)
	if f.Observe(1, time.Time{}) || !f.Observe(1, now) || f.Healthy(1, now, 0) {
		t.Fatal("invalid observation or age accepted")
	}
	f.Disconnect(1)
	if f.Healthy(1, now, time.Second) || f.Observe(1, now) {
		t.Fatal("disconnected generation accepted")
	}
}

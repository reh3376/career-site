package ratelimit

import (
	"testing"
	"time"
)

// Exhausted is the peek the service-token authenticator asks before it
// looks anything up (FR-PMD-05): it must spend nothing, say no for a
// key it has never seen, and say yes only once Allow has been refused.
func TestExhaustedPeeksWithoutSpending(t *testing.T) {
	// Three failures allowed, refilling one an hour: nothing comes back
	// during the test.
	l := New(3, 1.0/3600)

	if out, _ := l.Exhausted("addr"); out {
		t.Fatal("a key never seen is exhausted")
	}
	for i := range 100 {
		if out, _ := l.Exhausted("addr"); out {
			t.Fatalf("asking spent the budget: exhausted after %d peeks", i)
		}
	}
	for i := range 3 {
		if out, _ := l.Exhausted("addr"); out {
			t.Fatalf("exhausted after %d of 3 failures", i)
		}
		if ok, _ := l.Allow("addr"); !ok {
			t.Fatalf("failure %d of 3 was not allowed", i+1)
		}
	}
	out, wait := l.Exhausted("addr")
	if !out {
		t.Fatal("not exhausted after the budget was spent")
	}
	// One an hour: the wait is about an hour, never zero or negative.
	if wait < 50*time.Minute || wait > 61*time.Minute {
		t.Errorf("wait = %s, want about an hour", wait)
	}
	// Another key is its own budget.
	if out, _ := l.Exhausted("other"); out {
		t.Error("one key's failures exhausted another")
	}
}

// And it comes back: a bucket that refills is not exhausted for good.
func TestExhaustedEndsWhenTheBucketRefills(t *testing.T) {
	l := New(1, 50) // one, refilling every 20 ms
	if ok, _ := l.Allow("addr"); !ok {
		t.Fatal("the first was not allowed")
	}
	if out, wait := l.Exhausted("addr"); !out || wait <= 0 || wait > time.Second {
		t.Fatalf("exhausted=%v wait=%s right after the budget was spent", out, wait)
	}
	time.Sleep(60 * time.Millisecond)
	if out, _ := l.Exhausted("addr"); out {
		t.Fatal("still exhausted after the bucket refilled")
	}
}

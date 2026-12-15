package handlers

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/turnstile"
)

// A synthetic run is not challenged, so it is capped per address
// instead; a real respondent is challenged and never counted. The
// handler here has no repository, so a run that gets past both gates
// is answered "not configured": that is how the test sees "allowed".
func TestSyntheticRunsAreCappedPerAddress(t *testing.T) {
	h := NewPmWorkflow(quietLog(), nil)
	run := func(ip string, synthetic bool) connect.Code {
		req := connect.NewRequest(&v1.SubmitPmWorkflowRequest{Synthetic: synthetic})
		req.Header().Set("X-Real-IP", ip)
		_, err := h.SubmitPmWorkflow(context.Background(), req)
		return connect.CodeOf(err)
	}
	for i := range pmwSyntheticPerHour {
		if c := run("198.51.100.1", true); c != connect.CodeUnavailable {
			t.Fatalf("synthetic run %d: got %v, want it allowed", i+1, c)
		}
	}
	if c := run("198.51.100.1", true); c != connect.CodeResourceExhausted {
		t.Fatalf("a synthetic run past the cap: got %v, want ResourceExhausted", c)
	}
	if c := run("198.51.100.2", true); c != connect.CodeUnavailable {
		t.Fatalf("another address was refused: %v", c)
	}
	if c := run("198.51.100.1", false); c != connect.CodeUnavailable {
		t.Fatalf("a real response from a capped address: got %v, want it allowed", c)
	}
}

// The survey's test link sends no token, so its runs are the capped,
// unchallenged ones. A test run that does carry a token is verified like
// any response, so the flag never excuses a failed check: a failing
// token is refused, and the verified runs use none of the cap. A run
// without a token never reaches the check.
func TestATestRunWithATokenIsVerifiedAndNotCapped(t *testing.T) {
	h := NewPmWorkflow(quietLog(), nil)
	v := &fakeVerifier{verdict: turnstile.Verdict{OK: false}}
	h.SetTurnstile(v)
	run := func(token string) connect.Code {
		req := connect.NewRequest(&v1.SubmitPmWorkflowRequest{Synthetic: true, TurnstileToken: token})
		req.Header().Set("X-Real-IP", "198.51.100.7")
		_, err := h.SubmitPmWorkflow(context.Background(), req)
		return connect.CodeOf(err)
	}
	if c := run("a-failing-token"); c != connect.CodeFailedPrecondition {
		t.Fatalf("a test run whose token fails: got %v, want FailedPrecondition", c)
	}
	if v.calls != 1 || v.gotTok != "a-failing-token" || v.gotIP != "198.51.100.7" {
		t.Fatalf("the token was not verified: calls %d token %q ip %q", v.calls, v.gotTok, v.gotIP)
	}
	v.verdict = turnstile.Verdict{OK: true}
	for i := range pmwSyntheticPerHour + 5 {
		if c := run("a-good-token"); c != connect.CodeUnavailable {
			t.Fatalf("verified test run %d: got %v, want it allowed and never capped", i+1, c)
		}
	}
	calls := v.calls
	if c := run(""); c != connect.CodeUnavailable {
		t.Fatalf("an agent's run from the same address: got %v; the verified runs should have used none of the cap", c)
	}
	if v.calls != calls {
		t.Fatal("a test run without a token was sent to the bot check")
	}
}

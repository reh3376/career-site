package handlers

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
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

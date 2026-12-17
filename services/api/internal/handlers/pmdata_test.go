package handlers

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The PM data API's handlers, for the two things that are easier to pin
// here than over HTTP. Everything a caller can observe is tested end to
// end in internal/server/pmdata_e2e_test.go.

// A handler reached with no token on the context refuses, in a bad
// token's own words. The interceptor makes this unreachable; this is
// what happens if a mount ever forgets the interceptor.
func TestPmDataRefusesACallWithNoTokenOnTheContext(t *testing.T) {
	h := NewPmData(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, NewServiceAuth(nil, nil, ServiceAuthConfig{}))
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"manifest": func() error {
			_, err := h.GetPmDataManifest(ctx, connect.NewRequest(&v1.GetPmDataManifestRequest{}))
			return err
		},
		"list": func() error {
			_, err := h.ListPmRespondents(ctx, connect.NewRequest(&v1.ListPmRespondentsRequest{}))
			return err
		},
		"get": func() error {
			_, err := h.GetPmRespondent(ctx, connect.NewRequest(&v1.GetPmRespondentRequest{RespondentId: "pmw_aaaaaaaaaaaa"}))
			return err
		},
		"export": func() error {
			_, err := h.ExportPmDataset(ctx, connect.NewRequest(&v1.ExportPmDatasetRequest{Dataset: "tasks"}))
			return err
		},
		"instrument": func() error {
			_, err := h.GetPmInstrument(ctx, connect.NewRequest(&v1.GetPmInstrumentRequest{}))
			return err
		},
		"removals": func() error {
			_, err := h.ListPmRemovals(ctx, connect.NewRequest(&v1.ListPmRemovalsRequest{}))
			return err
		},
		"codebook": func() error {
			_, err := h.GetPmCodebook(ctx, connect.NewRequest(&v1.GetPmCodebookRequest{}))
			return err
		},
	} {
		err := call()
		if connect.CodeOf(err) != connect.CodeUnauthenticated || !strings.Contains(err.Error(), "invalid service token") {
			t.Errorf("%s with no token on the context: %v", name, err)
		}
	}
}

// A response over the size cap is refused with what to do about it, not
// cut short: half a dataset that looks whole is worse than none.
func TestPmDataRefusesAResponseOverTheSizeCap(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is unset in CI: the database-backed tests would skip silently")
		}
		t.Skip("TEST_DATABASE_URL not set; skipping the database-backed path")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	repo := users.New(pool)

	in := pmworkflow.Current
	suffix, _ := pmworkflow.NewPublicID()
	in.FormVersion = "pmd-cap-" + strings.TrimPrefix(suffix, "pmw_")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_respondents WHERE form_version = $1`, in.FormVersion)
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_instruments WHERE form_version = $1`, in.FormVersion)
	})
	resp := pmworkflow.Response{
		Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
		Profile: pmworkflow.Profile{Company: "Northfield Builders", Role: "Project manager", FirmSize: "11-50"},
		Tasks:   []pmworkflow.TaskAnswer{{TaskID: "M01", KCR: "keep"}},
	}
	if err := in.Check(&resp); err != nil {
		t.Fatal(err)
	}
	id, err := repo.PMWInsert(ctx, &in, []byte(`{}`), &resp)
	if err != nil {
		t.Fatal(err)
	}

	h := NewPmData(slog.New(slog.NewTextHandler(io.Discard, nil)), repo, NewServiceAuth(nil, repo, ServiceAuthConfig{}))
	ctx = WithServiceCaller(ctx, &ServiceCaller{
		ID: "abcdefgh2345", Scopes: []string{servicetoken.ScopeCurated, servicetoken.ScopeUsable}, ExpiresAt: time.Now().Add(time.Hour),
	})
	list := connect.NewRequest(&v1.ListPmRespondentsRequest{Scope: "usable", FormVersion: in.FormVersion})
	export := connect.NewRequest(&v1.ExportPmDatasetRequest{Dataset: "tasks", Scope: "usable", RespondentIds: []string{id}})

	// Under the real cap both are served.
	if r, err := h.ListPmRespondents(ctx, list); err != nil || r.Msg.GetRowCount() != 1 {
		t.Fatalf("list under the cap: %v", err)
	}
	if r, err := h.ExportPmDataset(ctx, export); err != nil || r.Msg.GetRowCount() != 1 {
		t.Fatalf("export under the cap: %v", err)
	}
	h.maxBytes = 64
	_, err = h.ListPmRespondents(ctx, list)
	if connect.CodeOf(err) != connect.CodeResourceExhausted || !strings.Contains(err.Error(), "page_size") {
		t.Errorf("list over the cap: %v", err)
	}
	_, err = h.ExportPmDataset(ctx, export)
	if connect.CodeOf(err) != connect.CodeResourceExhausted || !strings.Contains(err.Error(), "respondent_ids") {
		t.Errorf("export over the cap: %v", err)
	}
}

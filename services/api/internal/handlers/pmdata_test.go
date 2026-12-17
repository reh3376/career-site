package handlers

import (
	"context"
	"fmt"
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
	h := NewPmData(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, NewServiceAuth(nil, nil, ServiceAuthConfig{}), []byte("test page secret"))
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
		"query": func() error {
			_, err := h.QueryPm(ctx, connect.NewRequest(&v1.QueryPmRequest{Dataset: "tasks"}))
			return err
		},
	} {
		err := call()
		if connect.CodeOf(err) != connect.CodeUnauthenticated || !strings.Contains(err.Error(), "invalid service token") {
			t.Errorf("%s with no token on the context: %v", name, err)
		}
	}
}

// A procedure that serves rows refuses a token that reads summaries
// only, itself, before it reads anything. The gate refuses such a token
// first, by the scope the contract gives the procedure; this is what
// happens if the contract or the gate is ever wrong about one of them.
// There is no store behind this handler, so a procedure that went on
// to read would fail another way, and be caught here.
func TestARowProcedureRefusesATokenThatReadsSummariesOnlyItself(t *testing.T) {
	h := NewPmData(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, NewServiceAuth(nil, nil, ServiceAuthConfig{}), []byte("test page secret"))
	for kind, token := range map[string]struct {
		scopes []string
		scope  string
	}{
		"summaries only": {[]string{servicetoken.ScopeAggregate}, ""},
		// Not a token that can be made. Were one made, it would hold the
		// scope this request asks for, and is refused all the same.
		"no scope that reads rows": {[]string{servicetoken.ScopeAggregate, servicetoken.ScopeUsable, servicetoken.ScopeTest, servicetoken.ScopeCompany}, "usable"},
	} {
		ctx := WithServiceCaller(context.Background(), &ServiceCaller{ID: "aaaaaaaaaaaa", Scopes: token.scopes})
		for name, call := range map[string]func() error{
			"list": func() error {
				_, err := h.ListPmRespondents(ctx, connect.NewRequest(&v1.ListPmRespondentsRequest{Scope: token.scope}))
				return err
			},
			"get": func() error {
				_, err := h.GetPmRespondent(ctx, connect.NewRequest(&v1.GetPmRespondentRequest{RespondentId: "pmw_aaaaaaaaaaaa"}))
				return err
			},
			"export": func() error {
				_, err := h.ExportPmDataset(ctx, connect.NewRequest(&v1.ExportPmDatasetRequest{Dataset: "tasks", Scope: token.scope}))
				return err
			},
			"instrument": func() error {
				_, err := h.GetPmInstrument(ctx, connect.NewRequest(&v1.GetPmInstrumentRequest{}))
				return err
			},
			"removals": func() error {
				_, err := h.ListPmRemovals(ctx, connect.NewRequest(&v1.ListPmRemovalsRequest{Scope: token.scope}))
				return err
			},
		} {
			err := func() (err error) {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("went on to read the store: %v", r)
					}
				}()
				return call()
			}()
			if connect.CodeOf(err) != connect.CodePermissionDenied || !strings.Contains(fmt.Sprint(err), "this token does not hold the scope pmw.read.curated") {
				t.Errorf("%s, with a token of %s: %v", name, kind, err)
			}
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

	h := NewPmData(slog.New(slog.NewTextHandler(io.Discard, nil)), repo, NewServiceAuth(nil, repo, ServiceAuthConfig{}), []byte("test page secret"))
	ctx = WithServiceCaller(ctx, &ServiceCaller{
		ID: "abcdefgh2345", Scopes: []string{servicetoken.ScopeCurated, servicetoken.ScopeUsable}, ExpiresAt: time.Now().Add(time.Hour),
	})
	list := connect.NewRequest(&v1.ListPmRespondentsRequest{Scope: "usable", FormVersion: in.FormVersion})
	export := connect.NewRequest(&v1.ExportPmDatasetRequest{Dataset: "tasks", Scope: "usable", RespondentIds: []string{id}})
	query := func() *connect.Request[v1.QueryPmRequest] {
		return connect.NewRequest(&v1.QueryPmRequest{Dataset: "respondents", Scope: "usable", FormVersion: in.FormVersion})
	}

	// Under the real cap both are served.
	if r, err := h.ListPmRespondents(ctx, list); err != nil || r.Msg.GetRowCount() != 1 {
		t.Fatalf("list under the cap: %v", err)
	}
	if r, err := h.ExportPmDataset(ctx, export); err != nil || r.Msg.GetRowCount() != 1 {
		t.Fatalf("export under the cap: %v", err)
	}
	if r, err := h.QueryPm(ctx, query()); err != nil || r.Msg.GetRowCount() != 1 {
		t.Fatalf("query under the cap: %v", err)
	}
	h.maxBytes = 64
	_, err = h.QueryPm(ctx, query())
	if connect.CodeOf(err) != connect.CodeResourceExhausted || !strings.Contains(err.Error(), "fewer rows with limit, or fewer columns with select") {
		t.Errorf("query over the cap: %v", err)
	}
	_, err = h.ListPmRespondents(ctx, list)
	if connect.CodeOf(err) != connect.CodeResourceExhausted || !strings.Contains(err.Error(), "page_size") {
		t.Errorf("list over the cap: %v", err)
	}
	_, err = h.ExportPmDataset(ctx, export)
	if connect.CodeOf(err) != connect.CodeResourceExhausted || !strings.Contains(err.Error(), "respondent_ids") {
		t.Errorf("export over the cap: %v", err)
	}
}

// A page token stops working an hour after its query's first page, by
// this server's clock and to the second.
func TestAQueryPageTokenLastsAnHour(t *testing.T) {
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
	in.FormVersion = "pmd-hour-" + strings.TrimPrefix(suffix, "pmw_")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_respondents WHERE form_version = $1`, in.FormVersion)
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_instruments WHERE form_version = $1`, in.FormVersion)
	})
	for range 3 {
		resp := pmworkflow.Response{
			Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
			Profile: pmworkflow.Profile{Company: "Northfield Builders"},
			Tasks:   []pmworkflow.TaskAnswer{{TaskID: "M01", KCR: "keep"}},
		}
		if err := in.Check(&resp); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.PMWInsert(ctx, &in, []byte(`{}`), &resp); err != nil {
			t.Fatal(err)
		}
	}
	h := NewPmData(slog.New(slog.NewTextHandler(io.Discard, nil)), repo, NewServiceAuth(nil, repo, ServiceAuthConfig{}), []byte("test page secret"))
	ctx = WithServiceCaller(ctx, &ServiceCaller{
		ID: "abcdefgh2345", Scopes: []string{servicetoken.ScopeCurated, servicetoken.ScopeUsable}, ExpiresAt: time.Now().Add(time.Hour),
	})
	ask := func(token string) (*v1.QueryPmResponse, error) {
		r, err := h.QueryPm(ctx, connect.NewRequest(&v1.QueryPmRequest{
			Dataset: "respondents", Scope: "usable", FormVersion: in.FormVersion, Limit: 1, PageToken: token,
		}))
		if err != nil {
			return nil, err
		}
		return r.Msg, nil
	}
	first, err := ask("")
	if err != nil || first.GetNextPageToken() == "" {
		t.Fatalf("the first page: %v", err)
	}
	asOf := first.GetAsOf().AsTime()

	h.now = func() time.Time { return asOf.Add(time.Hour) }
	second, err := ask(first.GetNextPageToken())
	if err != nil || second.GetRowCount() != 1 || !second.GetAsOf().AsTime().Equal(asOf) {
		t.Fatalf("at the hour exactly: %v", err)
	}
	h.now = func() time.Time { return asOf.Add(time.Hour + time.Second) }
	_, err = ask(first.GetNextPageToken())
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "page token has expired") {
		t.Errorf("a second past the hour: %v", err)
	}
	// The second page's token is as old as the first's: the hour is the
	// query's, not the page's.
	_, err = ask(second.GetNextPageToken())
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "page token has expired") {
		t.Errorf("the second page's token, a second past the hour: %v", err)
	}
}

// A condition nested past the limit is refused where the limit is
// passed, not walked to the bottom first: a request of ten thousand
// nested nots costs the server four steps.
func TestAConditionNestedPastTheLimitIsNotWalked(t *testing.T) {
	leaf := &v1.PmCondition{Col: "pain", Op: "is_null"}
	nest := func(n int) *v1.PmCondition {
		c := leaf
		for range n {
			c = &v1.PmCondition{Not: c}
		}
		return c
	}
	if c, err := condOf(nest(4), 1); err != nil || c.Not.Not.Not.Not.Col != "pain" {
		t.Fatalf("four deep: %v", err)
	}
	// Under the fifth level sits a condition that is no condition at
	// all. It is only reported if the walk reaches it.
	bad := leaf
	for range 3 {
		bad = &v1.PmCondition{And: []*v1.PmCondition{bad, nil}}
	}
	deep := bad
	for range 6 {
		deep = &v1.PmCondition{Not: deep}
	}
	_, err := condOf(deep, 1)
	if err == nil || !strings.Contains(err.Error(), "nest at most 4 deep") {
		t.Fatalf("past the limit: %v, want the nesting refusal and not what lies below it", err)
	}
	if _, err := condOf(&v1.PmCondition{Or: []*v1.PmCondition{leaf, nil}}, 1); err == nil || !strings.Contains(err.Error(), "a condition is missing") {
		t.Errorf("a missing condition within the limit: %v", err)
	}
}

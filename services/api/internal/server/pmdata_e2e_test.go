package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/auditpolicy"
	"github.com/reh3376/career-site/services/api/internal/auth"
	"github.com/reh3376/career-site/services/api/internal/authpolicy"
	"github.com/reh3376/career-site/services/api/internal/config"
	"github.com/reh3376/career-site/services/api/internal/events"
	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The PM data API, end to end (FSD §5.18, ADR 0034).
//
// Every test here sends real HTTP through the server as production
// builds it: routes(), the interceptors NewGuards wires, the real
// handlers and Postgres. Nothing is called directly, because each
// promise this API makes is a promise about the whole path: that a
// token opens eight procedures and no others, that a session opens none
// of them, that an excluded response cannot be reached by any request,
// and that every call leaves a row naming the token that made it.

const (
	pmdManifest    = "/career.v1.PmDataService/GetPmDataManifest"
	pmdList        = "/career.v1.PmDataService/ListPmRespondents"
	pmdGet         = "/career.v1.PmDataService/GetPmRespondent"
	pmdExport      = "/career.v1.PmDataService/ExportPmDataset"
	pmdInstrument  = "/career.v1.PmDataService/GetPmInstrument"
	pmdRemovals    = "/career.v1.PmDataService/ListPmRemovals"
	pmdCodebook    = "/career.v1.PmDataService/GetPmCodebook"
	pmdQuery       = "/career.v1.PmDataService/QueryPm"
	adminCreate    = "/career.v1.AdminService/CreateServiceToken"
	adminListToken = "/career.v1.AdminService/ListServiceTokens"
	adminRevoke    = "/career.v1.AdminService/RevokeServiceToken"
	adminUsage     = "/career.v1.AdminService/GetServiceTokenUsage"
	adminAudit     = "/career.v1.AdminService/GetAudit"
)

// Things a respondent or the owner typed that no token may ever read.
// Each is seeded into the place it lives and then looked for in every
// byte the API returns.
const (
	secretEmailPart = "followup-sentinel"
	secretNote      = "CURATOR-NOTE-SENTINEL-7Q"
	secretReviewer  = "reviewer-sentinel"
)

// anonymousInterceptor is the auth interceptor with no session behind
// any request, for the tests that only need the services mounted.
func anonymousInterceptor(t *testing.T, policy authpolicy.Map) *authpolicy.Interceptor {
	t.Helper()
	intc, err := authpolicy.NewInterceptor(policy,
		func(ctx context.Context, _ http.Header) (authpolicy.Caller, context.Context, error) {
			return authpolicy.Caller{}, ctx, nil
		}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("new interceptor: %v", err)
	}
	return intc
}

// openGate is a service gate that is switched on and never limits, for
// the same tests: the PM data API is mounted only when there is one.
func openGate(t *testing.T, policy authpolicy.Map) *authpolicy.ServiceGate {
	t.Helper()
	g, err := authpolicy.NewServiceGate(policy, authpolicy.ServiceGateConfig{
		Enabled: func() bool { return true },
		Caller:  func(context.Context) (authpolicy.ServiceCaller, bool) { return authpolicy.ServiceCaller{}, false },
		Allow:   func(string, string) (bool, time.Duration) { return true, 0 },
	})
	if err != nil {
		t.Fatalf("new service gate: %v", err)
	}
	return g
}

// pmdWorld is the server over the test database, an admin who is signed
// in, and a throwaway instrument version that marks this test's rows.
type pmdWorld struct {
	t       *testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	repo    *users.Repo
	handler http.Handler
	policy  authpolicy.Map

	adminID     int64
	adminCookie string
	// form is this world's form version. Other packages' tests write
	// survey rows to the same database at the same time, so every
	// assertion about "the rows" is about the rows under this version.
	form string
	// addr is the address this world's calls come from.
	addr   string
	tokens []string
	// rowless is the tokens made here that read summaries only, by
	// their plaintext: what such a token is told differs in places.
	rowless map[string]bool
}

// pmdPageSecret is the server secret the worlds here sign QueryPm's
// page tokens under. A test that needs a token of its own making (an
// expired one, another query's) signs it with the same.
var pmdPageSecret = []byte("pmd e2e page secret, not a real one")

// generous is a budget no test here runs into by accident.
var generous = handlers.ServiceAuthConfig{Enabled: true, PerMinute: 6000, ExportsPerMinute: 6000, Burst: 6000}

func newPmdWorld(t *testing.T, cfg handlers.ServiceAuthConfig) *pmdWorld {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		// A skip prints nothing without -v, so in CI it would read as a
		// pass while testing nothing at all.
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is unset in CI: the PM data API's tests would skip silently")
		}
		t.Skip("TEST_DATABASE_URL not set; skipping the database-backed path")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := users.New(pool)

	authPolicy, err := authpolicy.Build()
	if err != nil {
		t.Fatal(err)
	}
	auditPolicy, err := auditpolicy.Build()
	if err != nil {
		t.Fatal(err)
	}
	authHandler := handlers.NewAuth(log, repo, nil, nil, handlers.AuthConfig{})
	// Not Run: token use is then written inline, so a test can read
	// use_count the moment a call returns.
	serviceAuth := handlers.NewServiceAuth(log, repo, cfg)
	serviceAuth.SetEvents(events.New(pool, log, "pmd-test-salt"))
	guards, err := NewGuards(log, authPolicy, auditPolicy, authHandler, repo, serviceAuth)
	if err != nil {
		t.Fatalf("NewGuards: %v", err)
	}
	admin := handlers.NewAdmin(log, repo, authHandler, nil, nil, nil, nil, handlers.CorpusRoots{}, nil, 0)
	admin.SetServiceAPIEnabled(cfg.Enabled)

	w := &pmdWorld{t: t, ctx: ctx, pool: pool, repo: repo, policy: authPolicy}
	// Every service is mounted, the others as zero values: the
	// interceptor refuses before a handler runs, which is the point of
	// the tests that aim a token at them.
	w.handler = New(config.Config{Addr: ":0"}, log, Deps{
		AuthPolicy:       authPolicy,
		AuthInterceptor:  guards.Auth,
		AuditInterceptor: guards.Audit,
		ServiceGate:      guards.Gate,
		Auth:             authHandler,
		Admin:            admin,
		PmData:           handlers.NewPmData(log, repo, serviceAuth, pmdPageSecret),
		Member:           &handlers.Member{},
		Contact:          &handlers.Contact{},
		Activity:         &handlers.Activity{},
		Jd:               &handlers.Jd{},
		Meetings:         &handlers.Meetings{},
		Chat:             &handlers.Chat{},
		Events:           &handlers.Events{},
		DecisionTest:     &handlers.DecisionTest{},
		Pilot:            &handlers.Pilot{},
		// Real, so the company question can be driven from the form to
		// the data API (pmcompany_e2e_test.go).
		PmWorkflow: handlers.NewPmWorkflow(log, repo),
		Hiring:     &handlers.Hiring{},
	}).routes()

	suffix, err := pmworkflow.NewPublicID()
	if err != nil {
		t.Fatal(err)
	}
	suffix = strings.TrimPrefix(suffix, "pmw_")
	w.form = "pmd-test-" + suffix
	// A documentation address, different for every world, so one
	// test's failed attempts never count against another's.
	sum := sha256.Sum256([]byte(suffix))
	w.addr = fmt.Sprintf("203.0.113.%d", 1+int(sum[0])%250)

	if err := pool.QueryRow(ctx, `
    INSERT INTO users (email, name, status, role)
    VALUES ($1 || '-' || gen_random_uuid()::text || '@example.test', 'PMD Admin', 'active', 'admin')
    RETURNING id`, secretReviewer).Scan(&w.adminID); err != nil {
		t.Fatalf("make admin: %v", err)
	}
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateSession(ctx, w.adminID, hash, time.Hour, nil, "pmd-test"); err != nil {
		t.Fatalf("create session: %v", err)
	}
	w.adminCookie = handlers.SessionCookieName + "=" + token

	t.Cleanup(func() {
		// Audit rows first: they name the tokens and the admin.
		_, _ = pool.Exec(ctx, `DELETE FROM audit_log WHERE actor_service_token = ANY($1) OR actor_user_id = $2`, w.tokens, w.adminID)
		_, _ = pool.Exec(ctx, `DELETE FROM events WHERE name IN ('pmd.auth_failed', 'service_token.created', 'service_token.revoked') AND (props->>'token_id' = ANY($1) OR user_id = $2)`, w.tokens, w.adminID)
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_respondents WHERE form_version = $1`, w.form)
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_withdrawals WHERE form_version = $1`, w.form)
		_, _ = pool.Exec(ctx, `DELETE FROM pmw_instruments WHERE form_version = $1`, w.form)
		_, _ = pool.Exec(ctx, `DELETE FROM service_tokens WHERE id = ANY($1)`, w.tokens)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, w.adminID)
	})
	return w
}

// reply is one answer from the server.
type reply struct {
	status int
	body   []byte
	// code and message are Connect's error fields, empty on success.
	code, message string
	// json is the decoded body.
	json map[string]any
}

// call sends one Connect JSON request. headers are name, value pairs.
func (w *pmdWorld) call(procedure string, msg any, headers ...string) reply {
	w.t.Helper()
	body, err := json.Marshal(msg)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.send(http.MethodPost, "/api"+procedure, body, headers...)
}

func (w *pmdWorld) send(method, target string, body []byte, headers ...string) reply {
	w.t.Helper()
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("X-Real-IP", w.addr)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	out := reply{status: rec.Code, body: rec.Body.Bytes()}
	_ = json.Unmarshal(out.body, &out.json)
	if rec.Code != http.StatusOK {
		out.code, _ = out.json["code"].(string)
		out.message, _ = out.json["message"].(string)
	}
	return out
}

func bearer(token string) []string { return []string{"Authorization", "Bearer " + token} }

// token makes a service token through the console's own RPC, as the
// owner would, and returns its id and the plaintext shown once.
func (w *pmdWorld) token(scopes ...string) (id, plaintext string) {
	w.t.Helper()
	r := w.call(adminCreate, map[string]any{
		"name": "pmd-e2e", "scopes": scopes, "expiresInDays": 30, "reason": "end to end test",
	}, "Cookie", w.adminCookie)
	if r.status != http.StatusOK {
		w.t.Fatalf("create a token with %v: %d %s", scopes, r.status, r.body)
	}
	plaintext, _ = r.json["plaintext"].(string)
	tok, _ := r.json["token"].(map[string]any)
	id, _ = tok["id"].(string)
	if id == "" || plaintext == "" {
		w.t.Fatalf("create returned no id or no token: %s", r.body)
	}
	w.tokens = append(w.tokens, id)
	if !slices.Contains(scopes, servicetoken.ScopeCurated) {
		if w.rowless == nil {
			w.rowless = map[string]bool{}
		}
		w.rowless[plaintext] = true
	}
	return id, plaintext
}

// allScopes is every scope that reads rows. The company scope is not
// one of them: it adds columns, and the tests that need it ask for it.
var allScopes = []string{servicetoken.ScopeCurated, servicetoken.ScopeUsable, servicetoken.ScopeTest}

// submit stores one survey response under this world's form version,
// with a follow-up address that must never come back out.
func (w *pmdWorld) submit(test bool) string {
	w.t.Helper()
	in := pmworkflow.Current
	in.FormVersion = w.form
	def := []byte(`{"formVersion":"` + w.form + `","marker":"pmd-instrument"}`)
	hours, pain := 6.5, 5
	n := len(w.t.Name()) + int(time.Now().UnixNano()%1e6)
	resp := pmworkflow.Response{
		Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
		Profile: pmworkflow.Profile{Company: "Northfield Builders", Role: "Project manager", FirmSize: "11-50"},
		Tasks: []pmworkflow.TaskAnswer{
			{TaskID: "M01", KCR: "keep", Hours: &hours, Pain: &pain, Tools: "Spreadsheet"},
			{Added: true, SectionID: "daily", Text: "Badge in visitors", KCR: "keep"},
		},
		Tools:         []pmworkflow.ToolAnswer{{ToolID: "T05", Uses: "yes", Product: "Vista"}},
		TimeSplit:     []pmworkflow.SplitAnswer{{SplitID: "S1", Percent: 35}, {SplitID: "S3", Percent: 25}},
		Open:          []pmworkflow.OpenAnswer{{QuestionID: "Q5", Answer: "Cash position"}},
		ContactEmail:  fmt.Sprintf("%s-%d@example.test", secretEmailPart, n),
		WantsFollowup: true, Synthetic: test,
	}
	if err := in.Check(&resp); err != nil {
		w.t.Fatal(err)
	}
	id, err := w.repo.PMWInsert(w.ctx, &in, def, &resp)
	if err != nil {
		w.t.Fatal(err)
	}
	return id
}

// judge sets a response's review status, with a curator's note that
// must never come back out.
func (w *pmdWorld) judge(id, status string) {
	w.t.Helper()
	reason := ""
	if status == "excluded" {
		reason = "spam"
	}
	if err := w.repo.PMWSetReview(w.ctx, id, status, reason, secretNote, w.adminID); err != nil {
		w.t.Fatalf("judge %s %s: %v", id, status, err)
	}
}

// seeded is one response of each kind the scopes tell apart.
type seeded struct {
	accepted, hold, unreviewed, excluded string
	test, testExcluded, withdrawn        string
}

func (s seeded) all() []string {
	return []string{s.accepted, s.hold, s.unreviewed, s.excluded, s.test, s.testExcluded, s.withdrawn}
}

func (w *pmdWorld) seed() seeded {
	w.t.Helper()
	s := seeded{
		accepted: w.submit(false), hold: w.submit(false), unreviewed: w.submit(false),
		excluded: w.submit(false), test: w.submit(true), testExcluded: w.submit(true),
		withdrawn: w.submit(false),
	}
	w.judge(s.accepted, "accepted")
	w.judge(s.hold, "hold")
	w.judge(s.excluded, "excluded")
	w.judge(s.testExcluded, "excluded")
	// Accepted first, so it was once curated, then taken back out at
	// the respondent's request.
	w.judge(s.withdrawn, "accepted")
	if ok, err := w.repo.PMWWithdraw(w.ctx, s.withdrawn, secretNote, w.adminID); err != nil || !ok {
		w.t.Fatalf("withdraw: ok=%v err=%v", ok, err)
	}
	return s
}

// ids lists the user_id of every row in a rows array.
func ids(r reply) []string {
	rows, _ := r.json["rows"].([]any)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		m, _ := row.(map[string]any)
		id, _ := m["user_id"].(string)
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func sorted(in ...string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// leaks fails the test if a body carries anything no token may read.
func (w *pmdWorld) leaks(what string, body []byte) {
	w.t.Helper()
	for _, secret := range []string{secretEmailPart, secretNote, secretReviewer, "contact_email", "review_note", "reviewed_by"} {
		if bytes.Contains(body, []byte(secret)) {
			w.t.Errorf("%s carries %q, which no scope may read", what, secret)
		}
	}
}

// auditRows are the audit rows a token left, oldest first: the
// procedure and the recorded outcome of each.
func (w *pmdWorld) auditRows(tokenID string) []string {
	w.t.Helper()
	rows, err := w.pool.Query(w.ctx, `
    SELECT action, COALESCE(payload_json->>'outcome', ''), actor_user_id IS NULL
      FROM audit_log WHERE actor_service_token = $1 ORDER BY id`, tokenID)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var action, outcome string
		var noPerson bool
		if err := rows.Scan(&action, &outcome, &noPerson); err != nil {
			w.t.Fatal(err)
		}
		if !noPerson {
			w.t.Errorf("an audit row for token %s also names a person", tokenID)
		}
		out = append(out, strings.TrimPrefix(action, "/career.v1.PmDataService/")+" "+outcome)
	}
	return out
}

// ---- who gets in

// A token is what it says: the plaintext has the documented shape, only
// the secret's hash is stored, and the plaintext is in no audit row.
func TestACreatedTokenIsShownOnceAndStoredAsAHash(t *testing.T) {
	w := newPmdWorld(t, generous)
	id, plaintext := w.token(servicetoken.ScopeCurated)

	if !regexp.MustCompile(`^cst_[a-z2-7]{12}_[a-z2-7]{52}$`).MatchString(plaintext) {
		t.Fatalf("the token does not have the documented shape (length %d)", len(plaintext))
	}
	if !strings.HasPrefix(plaintext, "cst_"+id+"_") {
		t.Error("the token does not carry its own id")
	}
	secret := strings.TrimPrefix(plaintext, "cst_"+id+"_")
	var stored []byte
	var row string
	if err := w.pool.QueryRow(w.ctx, `SELECT secret_hash, t::text FROM service_tokens t WHERE id = $1`, id).Scan(&stored, &row); err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(secret))
	if !bytes.Equal(stored, want[:]) {
		t.Error("what is stored is not the SHA-256 of the secret")
	}
	if strings.Contains(row, secret) {
		t.Error("the token's row holds the secret in the clear")
	}
	var payload string
	if err := w.pool.QueryRow(w.ctx, `
    SELECT payload_json::text FROM audit_log WHERE action = $1 AND actor_user_id = $2 ORDER BY id DESC LIMIT 1`,
		adminCreate, w.adminID).Scan(&payload); err != nil {
		t.Fatalf("no audit row for the creation: %v", err)
	}
	if strings.Contains(payload, secret) || strings.Contains(payload, "cst_") {
		t.Errorf("the creation's audit row holds the token: %s", payload)
	}
	if !strings.Contains(payload, servicetoken.ScopeCurated) || !strings.Contains(payload, "end to end test") {
		t.Errorf("the creation's audit row does not say what was made and why: %s", payload)
	}

	// The list never shows it again.
	list := w.call(adminListToken, map[string]any{}, "Cookie", w.adminCookie)
	if list.status != http.StatusOK || !bytes.Contains(list.body, []byte(id)) {
		t.Fatalf("list: %d %s", list.status, list.body)
	}
	if bytes.Contains(list.body, []byte(secret)) {
		t.Error("the token list shows a secret")
	}
}

func TestCreateRefusesATokenThatCouldNotBeUsedOrIsNotInTheVocabulary(t *testing.T) {
	w := newPmdWorld(t, generous)
	for name, msg := range map[string]map[string]any{
		"no curated scope": {"name": "x", "scopes": []string{servicetoken.ScopeTest}},
		// The company scope adds columns to rows another scope reads: on
		// its own it reads nothing.
		"company alone":     {"name": "x", "scopes": []string{servicetoken.ScopeCompany}},
		"company and test":  {"name": "x", "scopes": []string{servicetoken.ScopeCompany, servicetoken.ScopeTest}},
		"no scope at all":   {"name": "x"},
		"an unknown scope":  {"name": "x", "scopes": []string{servicetoken.ScopeCurated, "pmw.write"}},
		"a wildcard":        {"name": "x", "scopes": []string{"*"}},
		"no name":           {"name": "  ", "scopes": []string{servicetoken.ScopeCurated}},
		"a name too long":   {"name": strings.Repeat("n", 81), "scopes": []string{servicetoken.ScopeCurated}},
		"a life of 2 years": {"name": "x", "scopes": []string{servicetoken.ScopeCurated}, "expiresInDays": 730},
		"a life of 1 day":   {"name": "x", "scopes": []string{servicetoken.ScopeCurated}, "expiresInDays": 1},
	} {
		r := w.call(adminCreate, msg, "Cookie", w.adminCookie)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
		if bytes.Contains(r.body, []byte("cst_")) {
			t.Errorf("%s: a refusal returned a token", name)
		}
	}
	// And only an admin makes one.
	if r := w.call(adminCreate, map[string]any{"name": "x", "scopes": []string{servicetoken.ScopeCurated}}); r.status != http.StatusUnauthorized {
		t.Errorf("an anonymous caller: %d %s", r.status, r.body)
	}
}

// A service token opens the PM data API and nothing else. Every ADMIN
// and MEMBER procedure the server mounts is asked with a valid token,
// one that holds every scope, and each refuses it as not signed in.
func TestAServiceTokenOpensNoAdminOrMemberProcedure(t *testing.T) {
	w := newPmdWorld(t, generous)
	_, token := w.token(allScopes...)
	if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusOK {
		t.Fatalf("the token does not work where it should, so the refusals below mean nothing: %d %s", r.status, r.body)
	}

	tried, streamed := 0, 0
	for procedure, p := range w.policy {
		if p.Level != v1.AuthLevel_AUTH_LEVEL_ADMIN && p.Level != v1.AuthLevel_AUTH_LEVEL_MEMBER {
			continue
		}
		if unmountedService(strings.Split(procedure, "/")[1]) {
			continue
		}
		tried++
		r := w.call(procedure, map[string]any{}, bearer(token)...)
		if r.status == http.StatusUnsupportedMediaType {
			// A streaming procedure does not take a unary request. Asked
			// in its own protocol it answers 200 and puts the refusal in
			// the stream's last frame.
			frame := append([]byte{0, 0, 0, 0, 2}, "{}"...)
			s := w.send(http.MethodPost, "/api"+procedure, frame,
				append(bearer(token), "Content-Type", "application/connect+json")...)
			if !bytes.Contains(s.body, []byte(`"code":"unauthenticated"`)) || !bytes.Contains(s.body, []byte("not signed in")) {
				t.Errorf("%s (%s, streaming) answered a service token with %d %q", procedure, p.Level, s.status, s.body)
			}
			streamed++
			continue
		}
		if r.status != http.StatusUnauthorized || r.code != "unauthenticated" || r.message != "not signed in" {
			t.Errorf("%s (%s) answered a service token with %d %s", procedure, p.Level, r.status, r.body)
		}
	}
	if streamed == 0 {
		t.Error("no streaming procedure was tried: ChatService.SendMessage is one, and a token must not open it")
	}
	// 120 ADMIN and 53 MEMBER, less the few on services nothing mounts.
	if tried < 160 {
		t.Fatalf("only %d procedures were tried: the loop is not covering the contract", tried)
	}
}

// And the other way: an admin's session opens no SERVICE procedure.
// Admins have the console; the API takes a token and nothing else.
func TestAnAdminSessionOpensNoServiceProcedure(t *testing.T) {
	w := newPmdWorld(t, generous)
	// The cookie is a real admin's: it opens an ADMIN procedure.
	if r := w.call(adminListToken, map[string]any{}, "Cookie", w.adminCookie); r.status != http.StatusOK {
		t.Fatalf("the admin cookie does not work, so the refusals below mean nothing: %d %s", r.status, r.body)
	}
	tried := 0
	for procedure, p := range w.policy {
		if p.Level != v1.AuthLevel_AUTH_LEVEL_SERVICE {
			continue
		}
		tried++
		r := w.call(procedure, map[string]any{}, "Cookie", w.adminCookie)
		if r.status != http.StatusUnauthorized || r.message != "invalid service token" {
			t.Errorf("%s answered an admin session with %d %s", procedure, r.status, r.body)
		}
	}
	if tried != 8 {
		t.Fatalf("%d SERVICE procedures tried, want 8", tried)
	}
}

// Every way a token can be unusable gets the same answer, byte for
// byte, so a caller guessing learns nothing about which it was. The
// reason is recorded for the owner instead.
func TestEveryUnusableTokenGetsTheIdenticalAnswer(t *testing.T) {
	w := newPmdWorld(t, generous)
	id, good := w.token(servicetoken.ScopeCurated)
	secret := strings.TrimPrefix(good, "cst_"+id+"_")

	expiredID, expired := w.token(servicetoken.ScopeCurated)
	if _, err := w.pool.Exec(w.ctx, `UPDATE service_tokens SET created_at = now() - interval '40 days', expires_at = now() - interval '1 minute' WHERE id = $1`, expiredID); err != nil {
		t.Fatal(err)
	}
	revokedID, revoked := w.token(servicetoken.ScopeCurated)
	if r := w.call(adminRevoke, map[string]any{"tokenId": revokedID, "reason": "test"}, "Cookie", w.adminCookie); r.status != http.StatusOK {
		t.Fatalf("revoke: %d %s", r.status, r.body)
	}
	wrongSecret := "cst_" + id + "_" + strings.Repeat("a", 52)
	unknownID := "cst_" + strings.Repeat("z", 12) + "_" + secret

	cases := []struct {
		name, reason string
		headers      []string
	}{
		{"no header", "missing", nil},
		{"an empty bearer", "missing", []string{"Authorization", "Bearer "}},
		{"basic auth", "missing", []string{"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte(good+":"))}},
		{"not a token", "malformed", bearer("hello")},
		{"a token cut short", "malformed", bearer(good[:len(good)-1])},
		{"upper case", "malformed", bearer(strings.ToUpper(good))},
		{"an unknown id", "unknown", bearer(unknownID)},
		{"a wrong secret", "wrong_secret", bearer(wrongSecret)},
		{"an expired token", "expired", bearer(expired)},
		{"a revoked token", "revoked", bearer(revoked)},
	}
	var first []byte
	for _, c := range cases {
		r := w.call(pmdManifest, map[string]any{}, c.headers...)
		if r.status != http.StatusUnauthorized || r.code != "unauthenticated" || r.message != "invalid service token" {
			t.Errorf("%s: %d %s", c.name, r.status, r.body)
			continue
		}
		if first == nil {
			first = r.body
		} else if !bytes.Equal(first, r.body) {
			t.Errorf("%s: the answer differs from the others: %s vs %s", c.name, r.body, first)
		}
	}

	// The reasons, each recorded once at least, for the owner.
	for _, c := range cases {
		var n int
		if err := w.pool.QueryRow(w.ctx, `
      SELECT count(*) FROM events WHERE name = 'pmd.auth_failed' AND props->>'reason' = $1
         AND occurred_at > now() - interval '5 minutes'`, c.reason).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Errorf("%s: no pmd.auth_failed event with reason %q", c.name, c.reason)
		}
	}
	// None of them was recorded as the good token's doing.
	if rows := w.auditRows(id); len(rows) != 0 {
		t.Errorf("refused attempts left audit rows against the real token: %v", rows)
	}
}

// The header is the only place a token is read from. The same valid
// token in the query string, a cookie or the body opens nothing.
func TestATokenIsReadFromTheAuthorizationHeaderAndNowhereElse(t *testing.T) {
	w := newPmdWorld(t, generous)
	_, token := w.token(servicetoken.ScopeCurated)

	for name, r := range map[string]reply{
		"in the query string": w.send(http.MethodPost, "/api"+pmdManifest+"?token="+token+"&access_token="+token+"&authorization="+token, []byte("{}")),
		"in a cookie":         w.call(pmdManifest, map[string]any{}, "Cookie", "token="+token+"; Authorization="+token+"; "+handlers.SessionCookieName+"="+token),
		"in the body":         w.call(pmdManifest, map[string]any{"token": token, "authorization": "Bearer " + token}),
		"in another header":   w.call(pmdManifest, map[string]any{}, "X-Api-Key", token, "X-Authorization", "Bearer "+token),
	} {
		// The body carries a field the message does not have, which
		// Connect may refuse as malformed; either way it is not let in.
		if r.status == http.StatusOK {
			t.Errorf("a token %s was accepted: %s", name, r.body)
		}
	}
	// A GET with the token in the address is not a way in either.
	if r := w.send(http.MethodGet, "/api"+pmdManifest+"?token="+token+"&message=%7B%7D&encoding=json", nil); r.status == http.StatusOK {
		t.Errorf("a GET with the token in the address was accepted: %s", r.body)
	}
	if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusOK {
		t.Fatalf("the same token in the header: %d %s", r.status, r.body)
	}
}

// ---- what a token reads

func TestEachScopeReadsItsOwnRowsAndNoOthers(t *testing.T) {
	w := newPmdWorld(t, generous)
	s := w.seed()
	_, token := w.token(allScopes...)

	for scope, want := range map[string][]string{
		"":          sorted(s.accepted),
		"curated":   sorted(s.accepted),
		"usable":    sorted(s.accepted, s.hold, s.unreviewed),
		"test":      sorted(s.test),
		"synthetic": sorted(s.test),
	} {
		r := w.call(pmdList, map[string]any{"scope": scope, "formVersion": w.form}, bearer(token)...)
		if r.status != http.StatusOK {
			t.Fatalf("list %q: %d %s", scope, r.status, r.body)
		}
		if got := ids(r); !same(got, want) {
			t.Errorf("scope %q lists %v, want %v", scope, got, want)
		}
		if n, _ := r.json["rowCount"].(float64); int(n) != len(want) {
			t.Errorf("scope %q: rowCount %v, want %d", scope, r.json["rowCount"], len(want))
		}
		w.leaks("list at "+scope, r.body)

		// The export of every dataset, asked for every seeded id at
		// once: only the scope's own come back.
		for _, dataset := range []string{"respondents", "tasks", "tools", "time_split", "open_answers", "answers", "all"} {
			for _, format := range []string{"csv", "json"} {
				if dataset == "all" && format == "csv" {
					continue
				}
				e := w.call(pmdExport, map[string]any{
					"dataset": dataset, "scope": scope, "format": format, "respondentIds": s.all(),
				}, bearer(token)...)
				if e.status != http.StatusOK {
					t.Fatalf("export %s %q %s: %d %s", dataset, scope, format, e.status, e.body)
				}
				raw, _ := e.json["data"].(string)
				data, err := base64.StdEncoding.DecodeString(raw)
				if err != nil {
					t.Fatalf("export %s: data is not base64: %v", dataset, err)
				}
				w.leaks(fmt.Sprintf("export %s at %q as %s", dataset, scope, format), data)
				for _, id := range s.all() {
					has := bytes.Contains(data, []byte(id))
					should := false
					for _, in := range want {
						should = should || in == id
					}
					if has != should {
						t.Errorf("export %s at %q as %s: holds %s = %v, want %v", dataset, scope, format, id, has, should)
					}
				}
			}
		}
	}
}

// "all" is one JSON document; asking for it as CSV is refused, since
// six tables do not fit in one.
func TestExportRefusesWhatItCannotServe(t *testing.T) {
	w := newPmdWorld(t, generous)
	_, token := w.token(allScopes...)
	tooMany := make([]string, 1001)
	for i := range tooMany {
		tooMany[i] = "pmw_aaaaaaaaaaaa"
	}
	for name, msg := range map[string]map[string]any{
		"an unknown dataset":   {"dataset": "contacts"},
		"no dataset":           {},
		"a table by its name":  {"dataset": "pmw_contacts"},
		"a view by its name":   {"dataset": "v_pmw_respondents"},
		"an unknown format":    {"dataset": "tasks", "format": "xml"},
		"an unknown scope":     {"dataset": "tasks", "scope": "everything"},
		"the excluded scope":   {"dataset": "tasks", "scope": "excluded"},
		"a malformed id":       {"dataset": "tasks", "respondentIds": []string{"pmw_aaaaaaaaaaaa", "1 OR 1=1"}},
		"over a thousand ids":  {"dataset": "tasks", "respondentIds": tooMany},
		"all six as one table": {"dataset": "all", "format": "csv"},
	} {
		r := w.call(pmdExport, msg, bearer(token)...)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
}

// One respondent, whole. A token reads an id only at a scope it holds,
// and every id it cannot read is the same not found: excluded,
// withdrawn, outside its scopes, mistyped or never there.
func TestGetPmRespondentAnswersNotFoundForEverythingOutOfReach(t *testing.T) {
	w := newPmdWorld(t, generous)
	s := w.seed()
	curatedID, curated := w.token(servicetoken.ScopeCurated)
	_, everything := w.token(allScopes...)

	get := func(token, id string) reply {
		return w.call(pmdGet, map[string]any{"respondentId": id}, bearer(token)...)
	}
	ok := get(curated, s.accepted)
	if ok.status != http.StatusOK {
		t.Fatalf("an accepted response: %d %s", ok.status, ok.body)
	}
	doc, _ := ok.json["respondent"].(map[string]any)
	if doc["user_id"] != s.accepted {
		t.Errorf("respondent.user_id = %v", doc["user_id"])
	}
	for _, part := range []string{"tasks", "tools", "time_split", "open_answers"} {
		if list, _ := doc[part].([]any); len(list) == 0 {
			t.Errorf("the respondent document has no %s: %s", part, ok.body)
		}
	}
	w.leaks("one respondent", ok.body)

	var notFound []byte
	refused := map[string]reply{
		"hold, curated token":           get(curated, s.hold),
		"unreviewed, curated token":     get(curated, s.unreviewed),
		"a test run, curated token":     get(curated, s.test),
		"excluded, curated token":       get(curated, s.excluded),
		"excluded, every scope":         get(everything, s.excluded),
		"an excluded test run":          get(everything, s.testExcluded),
		"withdrawn":                     get(everything, s.withdrawn),
		"never there":                   get(everything, "pmw_"+strings.Repeat("z", 12)),
		"not an id":                     get(everything, "1; DROP TABLE pmw_respondents"),
		"empty":                         get(everything, ""),
		"a database key, not a user id": get(everything, "1"),
	}
	for name, r := range refused {
		if r.status != http.StatusNotFound || r.code != "not_found" {
			t.Errorf("%s: %d %s", name, r.status, r.body)
			continue
		}
		if notFound == nil {
			notFound = r.body
		} else if !bytes.Equal(notFound, r.body) {
			t.Errorf("%s: its not found differs from the others: %s vs %s", name, r.body, notFound)
		}
	}
	// With the wider scopes the same ids are there.
	for name, id := range map[string]string{"hold": s.hold, "unreviewed": s.unreviewed, "a test run": s.test} {
		if r := get(everything, id); r.status != http.StatusOK {
			t.Errorf("%s with every scope: %d %s", name, r.status, r.body)
		}
	}
	// The one-respondent read names its respondent in the audit row,
	// found or not.
	var n int
	if err := w.pool.QueryRow(w.ctx, `
    SELECT count(*) FROM audit_log WHERE actor_service_token = $1 AND target_type = 'pmw_respondent' AND target_id = $2`,
		curatedID, s.excluded).Scan(&n); err != nil || n != 1 {
		t.Errorf("audit rows naming the excluded id that was asked for: %d (%v), want 1", n, err)
	}
}

// A token holding only the curated scope is refused the others, by
// name, on every method that takes a scope.
func TestATokenIsRefusedAScopeItDoesNotHold(t *testing.T) {
	w := newPmdWorld(t, generous)
	w.seed()
	id, token := w.token(servicetoken.ScopeCurated)

	for _, scope := range []string{"usable", "test", "synthetic"} {
		for name, r := range map[string]reply{
			"list":     w.call(pmdList, map[string]any{"scope": scope}, bearer(token)...),
			"export":   w.call(pmdExport, map[string]any{"dataset": "tasks", "scope": scope}, bearer(token)...),
			"removals": w.call(pmdRemovals, map[string]any{"scope": scope}, bearer(token)...),
			"codebook": w.call(pmdCodebook, map[string]any{"scope": scope}, bearer(token)...),
		} {
			if r.status != http.StatusForbidden || r.code != "permission_denied" {
				t.Errorf("%s at %s: %d %s", name, scope, r.status, r.body)
			}
			if bytes.Contains(r.body, []byte("pmw_")) {
				t.Errorf("%s at %s: a refusal carries a respondent id: %s", name, scope, r.body)
			}
		}
	}
	// Refused, and recorded as refused against the token.
	rows := w.auditRows(id)
	denied := 0
	for _, row := range rows {
		if strings.HasSuffix(row, " permission_denied") {
			denied++
		}
	}
	if denied != 12 {
		t.Errorf("%d refusals recorded, want 12: %v", denied, rows)
	}
	// Its own scope still works, and its manifest counts only that.
	m := w.call(pmdManifest, map[string]any{}, bearer(token)...)
	if m.status != http.StatusOK {
		t.Fatalf("manifest: %d %s", m.status, m.body)
	}
	counts, _ := m.json["counts"].([]any)
	for _, c := range counts {
		if scope := c.(map[string]any)["scope"]; scope != "curated" {
			t.Errorf("a curated-only token's manifest counts the %v scope", scope)
		}
	}
}

func TestTheManifestSaysWhatTheTokenCanRead(t *testing.T) {
	w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: true, PerMinute: 600, ExportsPerMinute: 30, Burst: 600})
	w.seed()
	id, token := w.token(allScopes...)

	r := w.call(pmdManifest, map[string]any{}, bearer(token)...)
	if r.status != http.StatusOK {
		t.Fatalf("manifest: %d %s", r.status, r.body)
	}
	tok, _ := r.json["token"].(map[string]any)
	if tok["id"] != id || tok["name"] != "pmd-e2e" || tok["expiresAt"] == nil {
		t.Errorf("token = %v", tok)
	}
	if got, _ := json.Marshal(tok["scopes"]); string(got) != `["pmw.read.curated","pmw.read.usable","pmw.read.test"]` {
		t.Errorf("scopes = %s", got)
	}
	if r.json["currentFormVersion"] != pmworkflow.Current.FormVersion || r.json["currentConsentVersion"] != pmworkflow.Current.ConsentVersion {
		t.Errorf("current versions = %v / %v", r.json["currentFormVersion"], r.json["currentConsentVersion"])
	}
	if forms, _ := json.Marshal(r.json["formVersions"]); !bytes.Contains(forms, []byte(w.form)) {
		t.Errorf("formVersions %s does not list this test's %s", forms, w.form)
	}
	if r.json["maxUpdatedAt"] == nil {
		t.Error("no maxUpdatedAt with rows in scope")
	}

	// Six datasets, each with the columns its export has, in order.
	datasets, _ := r.json["datasets"].([]any)
	if len(datasets) != 6 {
		t.Fatalf("%d datasets, want 6", len(datasets))
	}
	for _, d := range datasets {
		ds := d.(map[string]any)
		name, _ := ds["name"].(string)
		var cols []string
		for _, c := range ds["columns"].([]any) {
			cols = append(cols, c.(string))
		}
		e := w.call(pmdExport, map[string]any{"dataset": name, "scope": "usable", "format": "csv"}, bearer(token)...)
		data, _ := base64.StdEncoding.DecodeString(e.json["data"].(string))
		header, _, _ := strings.Cut(string(data), "\n")
		if strings.TrimRight(header, "\r") != strings.Join(cols, ",") {
			t.Errorf("%s: the manifest's columns are not the export's header:\n  %s\n  %s", name, strings.Join(cols, ","), header)
		}
		for _, banned := range []string{"contact_email", "email", "review_note", "reviewed_by", "ip_hash", "id"} {
			for _, c := range cols {
				if c == banned {
					t.Errorf("%s exposes a column named %s", name, banned)
				}
			}
		}
	}

	// Counts cover at least this test's rows at each scope. Other
	// tests write to the same tables, so these are floors.
	floor := map[string]int{"curated accepted": 1, "usable accepted": 1, "usable hold": 1, "usable unreviewed": 1, "test unreviewed": 1}
	seen := map[string]int{}
	for _, c := range r.json["counts"].([]any) {
		m := c.(map[string]any)
		n, _ := m["respondents"].(float64)
		seen[fmt.Sprint(m["scope"], " ", m["status"])] = int(n)
		if m["status"] == "excluded" {
			t.Errorf("the manifest counts excluded responses: %v", m)
		}
	}
	for k, min := range floor {
		if seen[k] < min {
			t.Errorf("counts[%s] = %d, want at least %d (%v)", k, seen[k], min, seen)
		}
	}
	if seen["curated hold"] != 0 || seen["curated unreviewed"] != 0 {
		t.Errorf("the curated scope counts rows that are not accepted: %v", seen)
	}

	limits, _ := r.json["limits"].(map[string]any)
	for k, want := range map[string]float64{
		"defaultPageSize": 100, "maxPageSize": 500, "requestsPerMinute": 600,
		"exportsPerMinute": 30, "maxRespondentIds": 1000, "maxResponseBytes": 8 << 20,
	} {
		if limits[k] != want {
			t.Errorf("limits.%s = %v, want %v", k, limits[k], want)
		}
	}
	w.leaks("the manifest", r.body)
}

// Pages are walked by token; every row is seen once, oldest change
// first, and updated_since returns only what changed after it.
func TestPagingSeesEveryRowOnceAndUpdatedSinceOnlyTheChanged(t *testing.T) {
	w := newPmdWorld(t, generous)
	_, token := w.token(allScopes...)
	var first []string
	for range 3 {
		first = append(first, w.submit(false))
	}
	// The database's clock, not this process's: they are not the same
	// machine everywhere this runs.
	var mark time.Time
	if err := w.pool.QueryRow(w.ctx, `SELECT clock_timestamp()`).Scan(&mark); err != nil {
		t.Fatal(err)
	}
	var later []string
	for range 2 {
		later = append(later, w.submit(false))
	}
	everything := append(append([]string(nil), first...), later...)

	var walked []string
	page := ""
	pages := 0
	for {
		r := w.call(pmdList, map[string]any{"scope": "usable", "formVersion": w.form, "pageSize": 2, "pageToken": page}, bearer(token)...)
		if r.status != http.StatusOK {
			t.Fatalf("page %d: %d %s", pages, r.status, r.body)
		}
		rows, _ := r.json["rows"].([]any)
		if len(rows) > 2 {
			t.Fatalf("a page of %d rows for pageSize 2", len(rows))
		}
		for _, row := range rows {
			walked = append(walked, row.(map[string]any)["user_id"].(string))
		}
		pages++
		page, _ = r.json["nextPageToken"].(string)
		if page == "" {
			break
		}
		if pages > 10 {
			t.Fatal("paging does not end")
		}
	}
	if pages != 3 {
		t.Errorf("%d pages for 5 rows at 2 a page, want 3", pages)
	}
	// In the order they were written, which is oldest change first.
	if !same(walked, everything) {
		t.Errorf("walked %v, want %v in that order", walked, everything)
	}

	since := w.call(pmdList, map[string]any{
		"scope": "usable", "formVersion": w.form, "updatedSince": mark.UTC().Format(time.RFC3339Nano),
	}, bearer(token)...)
	if got := ids(since); !same(got, sorted(later...)) {
		t.Errorf("updatedSince lists %v, want %v", got, sorted(later...))
	}
	// A judgement is a change: the row comes back, last.
	if err := w.pool.QueryRow(w.ctx, `SELECT clock_timestamp()`).Scan(&mark); err != nil {
		t.Fatal(err)
	}
	w.judge(first[0], "accepted")
	since = w.call(pmdList, map[string]any{
		"scope": "usable", "formVersion": w.form, "updatedSince": mark.UTC().Format(time.RFC3339Nano),
	}, bearer(token)...)
	if got := ids(since); !same(got, []string{first[0]}) {
		t.Errorf("after a judgement, updatedSince lists %v, want only %s", got, first[0])
	}
	row := since.json["rows"].([]any)[0].(map[string]any)
	if row["review_status"] != "accepted" || row["curated"] != true || row["updated_at"] == nil {
		t.Errorf("the changed row = %v", row)
	}

	for name, msg := range map[string]map[string]any{
		"a page over the cap":       {"pageSize": 501},
		"a negative page":           {"pageSize": -1},
		"a token this did not mint": {"pageToken": "not-a-token"},
		"a token with another's id": {"pageToken": base64.RawURLEncoding.EncodeToString([]byte(`{"t":"2026-01-01T00:00:00Z","i":"x' OR '1'='1"}`))},
		"a form version too long":   {"formVersion": strings.Repeat("v", 65)},
	} {
		if r := w.call(pmdList, msg, bearer(token)...); r.status != http.StatusBadRequest || r.code != "invalid_argument" {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
}

// Removals: the ids a holder of copies must drop, an id and a time and
// why, and nothing of the response.
func TestRemovalsListWhatLeftEachScope(t *testing.T) {
	w := newPmdWorld(t, generous)
	s := w.seed()
	_, token := w.token(allScopes...)
	var mark time.Time
	if err := w.pool.QueryRow(w.ctx, `SELECT clock_timestamp()`).Scan(&mark); err != nil {
		t.Fatal(err)
	}
	// Three more ways out, after the mark: an accepted response put on
	// hold leaves curated only; an accepted one excluded leaves both;
	// a real one marked as a test run leaves usable and enters test.
	demoted, thrownOut, becameTest := w.submit(false), w.submit(false), w.submit(false)
	for _, id := range []string{demoted, thrownOut} {
		w.judge(id, "accepted")
	}
	w.judge(demoted, "hold")
	w.judge(thrownOut, "excluded")
	if err := w.repo.PMWSetTest(w.ctx, becameTest, true, secretNote, w.adminID); err != nil {
		t.Fatal(err)
	}

	mine := map[string]bool{}
	for _, id := range append(s.all(), demoted, thrownOut, becameTest) {
		mine[id] = true
	}
	// removed is this test's ids among a scope's removals, with reasons.
	removed := func(scope string, since *time.Time) map[string]string {
		t.Helper()
		out := map[string]string{}
		page := ""
		for {
			msg := map[string]any{"scope": scope, "pageSize": 500, "pageToken": page}
			if since != nil {
				msg["since"] = since.UTC().Format(time.RFC3339Nano)
			}
			r := w.call(pmdRemovals, msg, bearer(token)...)
			if r.status != http.StatusOK {
				t.Fatalf("removals at %s: %d %s", scope, r.status, r.body)
			}
			w.leaks("removals at "+scope, r.body)
			rows, _ := r.json["rows"].([]any)
			for _, row := range rows {
				m := row.(map[string]any)
				if len(m) != 3 || m["removed_at"] == nil {
					t.Fatalf("a removal row is more than an id, a time and a reason: %v", m)
				}
				if id := m["user_id"].(string); mine[id] {
					out[id] = m["reason"].(string)
				}
			}
			if page, _ = r.json["nextPageToken"].(string); page == "" {
				return out
			}
		}
	}
	expect := func(scope string, since *time.Time, want map[string]string) {
		t.Helper()
		got := removed(scope, since)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("removals at %s (since %v):\n  got  %v\n  want %v", scope, since != nil, got, want)
		}
	}
	// An excluded response that was never accepted was never curated,
	// so it has not left curated; it was usable until it was excluded.
	expect("curated", nil, map[string]string{
		s.withdrawn: "withdrawn", demoted: "out_of_scope", thrownOut: "out_of_scope",
	})
	expect("usable", nil, map[string]string{
		s.withdrawn: "withdrawn", s.excluded: "out_of_scope", thrownOut: "out_of_scope", becameTest: "out_of_scope",
	})
	expect("test", nil, map[string]string{
		s.withdrawn: "withdrawn", s.testExcluded: "out_of_scope",
	})
	// since: only what left after the mark.
	expect("curated", &mark, map[string]string{demoted: "out_of_scope", thrownOut: "out_of_scope"})
	expect("usable", &mark, map[string]string{thrownOut: "out_of_scope", becameTest: "out_of_scope"})
	expect("test", &mark, map[string]string{})

	// What is still readable is not listed as gone.
	for scope, id := range map[string]string{"curated": s.accepted, "usable": s.hold, "test": s.test} {
		if _, gone := removed(scope, nil)[id]; gone {
			t.Errorf("%s is readable at %s and is listed among its removals", id, scope)
		}
	}
	// Put back, it is no longer listed.
	w.judge(demoted, "accepted")
	if _, gone := removed("curated", nil)[demoted]; gone {
		t.Error("a response accepted again is still listed as removed from curated")
	}
}

func TestTheInstrumentIsServedAsItWasStored(t *testing.T) {
	w := newPmdWorld(t, generous)
	w.submit(false)
	_, token := w.token(servicetoken.ScopeCurated)

	r := w.call(pmdInstrument, map[string]any{"formVersion": w.form}, bearer(token)...)
	if r.status != http.StatusOK {
		t.Fatalf("instrument: %d %s", r.status, r.body)
	}
	def, _ := r.json["definition"].(map[string]any)
	if r.json["formVersion"] != w.form || def["marker"] != "pmd-instrument" || r.json["firstServedAt"] == nil ||
		r.json["consentVersion"] != pmworkflow.Current.ConsentVersion {
		t.Errorf("instrument = %s", r.body)
	}
	// No version asks for the newest stored, which exists.
	if r := w.call(pmdInstrument, map[string]any{}, bearer(token)...); r.status != http.StatusOK || r.json["definition"] == nil {
		t.Errorf("the newest instrument: %d %s", r.status, r.body)
	}
	if r := w.call(pmdInstrument, map[string]any{"formVersion": "no-such-version"}, bearer(token)...); r.status != http.StatusNotFound {
		t.Errorf("an unknown version: %d %s", r.status, r.body)
	}
	if r := w.call(pmdInstrument, map[string]any{"formVersion": strings.Repeat("v", 65)}, bearer(token)...); r.status != http.StatusBadRequest {
		t.Errorf("a version too long: %d %s", r.status, r.body)
	}
}

// ---- what is recorded

// One audit row per call, success or refusal, naming the token and the
// Connect code, and holding what was asked for and how much came back.
func TestEveryCallLeavesOneAuditRowAgainstItsToken(t *testing.T) {
	w := newPmdWorld(t, generous)
	s := w.seed()
	id, token := w.token(servicetoken.ScopeCurated)

	w.call(pmdManifest, map[string]any{}, bearer(token)...)
	w.call(pmdList, map[string]any{"formVersion": w.form}, bearer(token)...)
	w.call(pmdGet, map[string]any{"respondentId": s.accepted}, bearer(token)...)
	w.call(pmdGet, map[string]any{"respondentId": s.excluded}, bearer(token)...)
	w.call(pmdExport, map[string]any{"dataset": "tasks", "format": "json", "respondentIds": []string{s.accepted, s.hold}}, bearer(token)...)
	w.call(pmdExport, map[string]any{"dataset": "tasks", "scope": "usable"}, bearer(token)...)
	w.call(pmdExport, map[string]any{"dataset": "nope"}, bearer(token)...)
	w.call(pmdInstrument, map[string]any{"formVersion": w.form}, bearer(token)...)
	w.call(pmdRemovals, map[string]any{}, bearer(token)...)
	w.call(pmdCodebook, map[string]any{"dataset": "tasks"}, bearer(token)...)
	w.call(pmdCodebook, map[string]any{"formVersion": "no-such-version"}, bearer(token)...)
	w.call(pmdQuery, map[string]any{"dataset": "tasks", "formVersion": w.form}, bearer(token)...)
	w.call(pmdQuery, map[string]any{"dataset": "tasks", "select": []string{"nope"}}, bearer(token)...)
	w.call(pmdQuery, map[string]any{"dataset": "tasks", "select": []string{"company_name"}}, bearer(token)...)

	want := []string{
		"GetPmDataManifest ok", "ListPmRespondents ok", "GetPmRespondent ok", "GetPmRespondent not_found",
		"ExportPmDataset ok", "ExportPmDataset permission_denied", "ExportPmDataset invalid_argument",
		"GetPmInstrument ok", "ListPmRemovals ok", "GetPmCodebook ok", "GetPmCodebook not_found",
		"QueryPm ok", "QueryPm invalid_argument", "QueryPm permission_denied",
	}
	if got := w.auditRows(id); !same(got, want) {
		t.Fatalf("audit rows:\n  got  %v\n  want %v", got, want)
	}

	// The export's row: what was asked, how many ids, how many rows,
	// and neither the ids nor the data.
	var payload string
	if err := w.pool.QueryRow(w.ctx, `
    SELECT payload_json::text FROM audit_log
     WHERE actor_service_token = $1 AND action = $2 AND payload_json->>'outcome' = 'ok'`, id, pmdExport).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	_ = json.Unmarshal([]byte(payload), &p)
	if p["dataset"] != "tasks" || p["format"] != "json" || p["respondent_ids_count"] != float64(2) || p["row_count"] != float64(2) {
		t.Errorf("the export's audit payload = %s", payload)
	}
	if strings.Contains(payload, "pmw_") || strings.Contains(payload, "Badge in visitors") {
		t.Errorf("the export's audit payload holds ids or answers: %s", payload)
	}

	// The token's use is counted, and the owner can read all of this.
	var uses int
	var lastUsed *time.Time
	if err := w.pool.QueryRow(w.ctx, `SELECT use_count, last_used_at FROM service_tokens WHERE id = $1`, id).Scan(&uses, &lastUsed); err != nil {
		t.Fatal(err)
	}
	if uses != len(want) || lastUsed == nil {
		t.Errorf("use_count = %d, last_used_at = %v; want %d and a time", uses, lastUsed, len(want))
	}
	usage := w.call(adminUsage, map[string]any{"tokenId": id}, "Cookie", w.adminCookie)
	if entries, _ := usage.json["entries"].([]any); usage.status != http.StatusOK || len(entries) != len(want) {
		t.Errorf("the console's usage view: %d with %d entries, want %d: %s", usage.status, len(entries), len(want), usage.body)
	}
	audit := w.call(adminAudit, map[string]any{"serviceTokenId": id}, "Cookie", w.adminCookie)
	if audit.status != http.StatusOK || !bytes.Contains(audit.body, []byte(`"actorServiceToken":"`+id+`"`)) ||
		!bytes.Contains(audit.body, []byte(`"actorTokenName":"pmd-e2e"`)) {
		t.Errorf("the audit page filtered by token: %d %s", audit.status, audit.body)
	}
}

// Revoking stops a token at once, is recorded, and cannot be undone or
// repeated.
func TestARevokedTokenStopsWorkingAtOnce(t *testing.T) {
	w := newPmdWorld(t, generous)
	id, token := w.token(servicetoken.ScopeCurated)
	if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusOK {
		t.Fatalf("before: %d %s", r.status, r.body)
	}
	if r := w.call(adminRevoke, map[string]any{"tokenId": id, "reason": "rotated"}, "Cookie", w.adminCookie); r.status != http.StatusOK {
		t.Fatalf("revoke: %d %s", r.status, r.body)
	}
	if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusUnauthorized {
		t.Fatalf("after: %d %s", r.status, r.body)
	}
	if r := w.call(adminRevoke, map[string]any{"tokenId": id, "reason": "again"}, "Cookie", w.adminCookie); r.code != "failed_precondition" {
		t.Errorf("a second revoke: %d %s", r.status, r.body)
	}
	if r := w.call(adminRevoke, map[string]any{"tokenId": strings.Repeat("z", 12), "reason": "x"}, "Cookie", w.adminCookie); r.status != http.StatusNotFound {
		t.Errorf("revoking a token that does not exist: %d %s", r.status, r.body)
	}
	list := w.call(adminListToken, map[string]any{}, "Cookie", w.adminCookie)
	found := false
	for _, tk := range list.json["tokens"].([]any) {
		m := tk.(map[string]any)
		if m["id"] == id {
			found = true
			if m["state"] != "revoked" || m["revokeReason"] != "rotated" {
				t.Errorf("the revoked token in the list = %v", m)
			}
		}
	}
	if !found {
		t.Error("a revoked token is gone from the list; it is kept so its audit rows keep their actor")
	}
	// A service token cannot revoke, list or make tokens.
	_, other := w.token(allScopes...)
	for _, procedure := range []string{adminCreate, adminListToken, adminRevoke, adminUsage} {
		if r := w.call(procedure, map[string]any{"tokenId": id}, bearer(other)...); r.status != http.StatusUnauthorized {
			t.Errorf("%s with a service token: %d %s", procedure, r.status, r.body)
		}
	}
}

// ---- limits and the switch

// After ten failures an address is turned away before anything is
// looked up: a valid token from it is refused too, and is not counted
// as used.
func TestRepeatedFailuresFromAnAddressAreRefusedBeforeAnyLookup(t *testing.T) {
	w := newPmdWorld(t, generous)
	id, token := w.token(servicetoken.ScopeCurated)
	for i := range 10 {
		if r := w.call(pmdManifest, map[string]any{}, bearer("cst_"+strings.Repeat("y", 12)+"_"+strings.Repeat("a", 52))...); r.status != http.StatusUnauthorized {
			t.Fatalf("failure %d: %d %s", i+1, r.status, r.body)
		}
	}
	r := w.call(pmdManifest, map[string]any{}, bearer(token)...)
	if r.status != http.StatusTooManyRequests || r.code != "resource_exhausted" {
		t.Fatalf("a valid token after ten failures from its address: %d %s", r.status, r.body)
	}
	var uses int
	if err := w.pool.QueryRow(w.ctx, `SELECT use_count FROM service_tokens WHERE id = $1`, id).Scan(&uses); err != nil {
		t.Fatal(err)
	}
	if uses != 0 {
		t.Errorf("the token was looked up and counted %d times behind the limiter", uses)
	}
	// Another address is not affected: the limit is per address, and
	// there is no allowlist.
	if r := w.call(pmdManifest, map[string]any{}, append(bearer(token), "X-Real-IP", "198.51.100.77")...); r.status != http.StatusOK {
		t.Errorf("the same token from another address: %d %s", r.status, r.body)
	}
}

// A token's own budget: its calls a minute, and exports within that.
// Going over is refused, and the refusal is recorded.
func TestATokenIsHeldToItsRate(t *testing.T) {
	w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: true, PerMinute: 4, ExportsPerMinute: 1})
	id, token := w.token(servicetoken.ScopeCurated)
	otherID, other := w.token(servicetoken.ScopeCurated)

	if r := w.call(pmdExport, map[string]any{"dataset": "tasks"}, bearer(token)...); r.status != http.StatusOK {
		t.Fatalf("the first export: %d %s", r.status, r.body)
	}
	if r := w.call(pmdExport, map[string]any{"dataset": "tasks"}, bearer(token)...); r.status != http.StatusTooManyRequests || r.code != "resource_exhausted" {
		t.Fatalf("a second export in the minute: %d %s", r.status, r.body)
	}
	// Two calls spent, two left of four; the fifth call is refused.
	for i := range 2 {
		if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusOK {
			t.Fatalf("call %d within the budget: %d %s", i+3, r.status, r.body)
		}
	}
	if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusTooManyRequests {
		t.Fatalf("a fifth call in the minute: %d %s", r.status, r.body)
	}
	want := []string{
		"ExportPmDataset ok", "ExportPmDataset resource_exhausted",
		"GetPmDataManifest ok", "GetPmDataManifest ok", "GetPmDataManifest resource_exhausted",
	}
	if got := w.auditRows(id); !same(got, want) {
		t.Errorf("audit rows:\n  got  %v\n  want %v", got, want)
	}
	// One token's budget is its own.
	if r := w.call(pmdManifest, map[string]any{}, bearer(other)...); r.status != http.StatusOK {
		t.Errorf("another token while the first is over its rate: %d %s", r.status, r.body)
	}
	_ = otherID
}

// PMD_API_ENABLED=0: every method answers unavailable to a valid token,
// and says so in the audit log. An invalid token still learns nothing.
func TestTheKillSwitchRefusesEveryMethod(t *testing.T) {
	w := newPmdWorld(t, handlers.ServiceAuthConfig{Enabled: false, PerMinute: 6000, ExportsPerMinute: 6000, Burst: 6000})
	s := w.seed()
	id, token := w.token(allScopes...)

	tried := 0
	for procedure, p := range w.policy {
		if p.Level != v1.AuthLevel_AUTH_LEVEL_SERVICE {
			continue
		}
		tried++
		// A body each procedure can take: the shape of a request is
		// judged before the switch is (strictjson.go), so one body for
		// all eight would be refused as malformed by most of them.
		body := map[string]any{}
		switch procedure {
		case pmdGet:
			body["respondentId"] = s.accepted
		case pmdExport, pmdQuery:
			body["dataset"] = "tasks"
		}
		r := w.call(procedure, body, bearer(token)...)
		if r.status != http.StatusServiceUnavailable || r.code != "unavailable" {
			t.Errorf("%s with the API switched off: %d %s", procedure, r.status, r.body)
		}
		if bytes.Contains(r.body, []byte("pmw_")) {
			t.Errorf("%s returned data while switched off: %s", procedure, r.body)
		}
	}
	if tried != 8 {
		t.Fatalf("%d SERVICE procedures tried, want 8", tried)
	}
	rows := w.auditRows(id)
	if len(rows) != 8 {
		t.Fatalf("%d audit rows, want 8: %v", len(rows), rows)
	}
	for _, row := range rows {
		if !strings.HasSuffix(row, " unavailable") {
			t.Errorf("audit row %q, want an unavailable outcome", row)
		}
	}
	if r := w.call(pmdManifest, map[string]any{}, bearer("nonsense")...); r.status != http.StatusUnauthorized {
		t.Errorf("an invalid token with the API switched off: %d %s", r.status, r.body)
	}
	// The console still works, and says the API is off.
	list := w.call(adminListToken, map[string]any{}, "Cookie", w.adminCookie)
	if list.status != http.StatusOK || list.json["apiEnabled"] == true {
		t.Errorf("the console's list with the API off: %d apiEnabled=%v", list.status, list.json["apiEnabled"])
	}
}

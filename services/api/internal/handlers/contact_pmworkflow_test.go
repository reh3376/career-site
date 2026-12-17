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
	"github.com/reh3376/career-site/services/api/internal/auth"
	"github.com/reh3376/career-site/services/api/internal/email"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/turnstile"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The PM workflow review's own contact page (FSD FR-PMW-15). The survey
// shows no email address (owner's decision, 2026-12-15), so a question
// or a removal request comes through SubmitContact under a category of
// its own. The survey promises anonymity, and these messages may carry
// the respondent's user_id, so each test below pins one part of keeping
// that promise, or one part of the bot gate that must not move for it.

const surveyID = "pmw_abcdefgh2345"

func surveyContactReq(id, token string) *connect.Request[v1.SubmitContactRequest] {
	r := connect.NewRequest(&v1.SubmitContactRequest{
		Subject:         "Remove my response",
		Message:         "Please delete it.",
		Category:        v1.SupportCategory_SUPPORT_CATEGORY_PM_WORKFLOW,
		PmwRespondentId: id,
		TurnstileToken:  token,
	})
	r.Header().Set("X-Forwarded-For", "203.0.113.7")
	return r
}

func TestSurveyContactIsAcceptedWithoutANameOrEmail(t *testing.T) {
	defer reachedTheRepository(t, "an unsigned survey removal request")
	h := newGateContact(turnstile.Noop{})
	_, _ = h.SubmitContact(context.Background(), surveyContactReq(surveyID, "any-token"))
}

// A mistyped id is refused before the bot check, which would otherwise
// spend the respondent's one-use token on a request that cannot work.
func TestSurveyContactRefusesAMalformedIDBeforeTheBotCheck(t *testing.T) {
	fake := &fakeVerifier{verdict: turnstile.Verdict{OK: true}}
	h := newGateContact(fake)
	for _, bad := range []string{"pmw_short", "abcdefgh2345", "pmw_abcdefgh2349"} {
		_, err := h.SubmitContact(context.Background(), surveyContactReq(bad, "tok"))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("id %q: got %v, want InvalidArgument", bad, err)
		}
	}
	if fake.calls != 0 {
		t.Errorf("the bot check ran %d times for requests refused on their id", fake.calls)
	}
}

// The id is what a respondent copies off the thanks page; case and
// stray spaces are forgiven rather than refused.
func TestSurveyContactForgivesCaseAndSpacesInTheID(t *testing.T) {
	defer reachedTheRepository(t, "an id typed in capitals")
	h := newGateContact(turnstile.Noop{})
	_, _ = h.SubmitContact(context.Background(), surveyContactReq("  PMW_ABCDEFGH2345 ", "any-token"))
}

func TestSurveyContactStillPassesTheBotGate(t *testing.T) {
	defer blockedAtTheGate(t)
	fake := &fakeVerifier{verdict: turnstile.Verdict{OK: false, ErrorCodes: []string{"invalid-input-response"}}}
	h := newGateContact(fake)
	_, err := h.SubmitContact(context.Background(), surveyContactReq(surveyID, "forged"))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("got %v, want FailedPrecondition from the bot check", err)
	}
	if fake.calls != 1 {
		t.Fatalf("verifier called %d times, want 1", fake.calls)
	}
}

// The survey shares an origin with the site, so a signed-in member's
// browser sends the session cookie with this request. The handler must
// not read it. The Auth here has no repository, so reading the session
// would panic; the bot check refuses the request first if it does not.
func TestSurveyContactNeverReadsTheSession(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the survey's contact path read the session cookie (panic: %v)", r)
		}
	}()
	fake := &fakeVerifier{verdict: turnstile.Verdict{OK: false}}
	h := newGateContact(fake)
	req := surveyContactReq(surveyID, "tok")
	req.Header().Set("Cookie", SessionCookieName+"=a-real-looking-session-token")
	if _, err := h.SubmitContact(context.Background(), req); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("got %v, want the anonymous path's bot check", err)
	}
}

type captureMailer struct{ got chan email.Message }

func (c *captureMailer) Send(_ context.Context, m email.Message) error {
	c.got <- m
	return nil
}

func (c *captureMailer) Name() string { return "capture" }

// Against Postgres: a signed-in member writes from the survey's page,
// and the stored message has no account, no address hash and no browser
// string, while the same cookie on the site's own contact form does
// attach the account. That contrast is what shows the cookie was real,
// so the anonymous row is not anonymous merely because the session
// failed to resolve.
func TestSurveyContactIsStoredAnonymouslyAgainstPostgres(t *testing.T) {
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
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	var memberID int64
	if err := pool.QueryRow(ctx, `
    INSERT INTO users (email, name, status, role)
    VALUES ('pmw-contact-' || gen_random_uuid()::text || '@example.test', 'Survey Member', 'active', 'member')
    RETURNING id`).Scan(&memberID); err != nil {
		t.Fatalf("make member: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, memberID) })
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateSession(ctx, memberID, hash, time.Hour, nil, "test"); err != nil {
		t.Fatalf("session: %v", err)
	}

	mail := &captureMailer{got: make(chan email.Message, 4)}
	h := NewContact(log, repo, NewAuth(log, repo, nil, nil, AuthConfig{}), mail,
		"owner@example.test", "site@example.test", "https://example.test")

	send := func(category v1.SupportCategory, id string) string {
		t.Helper()
		req := connect.NewRequest(&v1.SubmitContactRequest{
			Subject: "Remove my response", Message: "Please delete it.", Category: category,
			Name: "Signed In", Email: "reply@example.test", PmwRespondentId: id,
		})
		req.Header().Set("Cookie", SessionCookieName+"="+token)
		req.Header().Set("X-Forwarded-For", "203.0.113.7")
		req.Header().Set("User-Agent", "Mozilla/5.0 (survey contact test)")
		res, err := h.SubmitContact(ctx, req)
		if err != nil {
			t.Fatalf("submit %v: %v", category, err)
		}
		ticket := res.Msg.GetTicketId()
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM support_messages WHERE ticket_id = $1`, ticket) })
		return ticket
	}
	type row struct {
		userID    *int64
		hasIPHash bool
		userAgent string
		category  string
		pmwID     *string
	}
	read := func(ticket string) row {
		t.Helper()
		var r row
		if err := pool.QueryRow(ctx, `
      SELECT user_id, ip_hash IS NOT NULL, user_agent, category::text, pmw_respondent_id
      FROM support_messages WHERE ticket_id = $1`, ticket).
			Scan(&r.userID, &r.hasIPHash, &r.userAgent, &r.category, &r.pmwID); err != nil {
			t.Fatalf("read %s: %v", ticket, err)
		}
		return r
	}

	site := read(send(v1.SupportCategory_SUPPORT_CATEGORY_GENERAL_QUESTION, surveyID))
	if site.userID == nil || *site.userID != memberID || !site.hasIPHash || site.userAgent == "" {
		t.Fatalf("the site's own form did not attach the member, so the cookie was not real: %+v", site)
	}
	if site.pmwID != nil {
		t.Errorf("a site message kept a survey id it was not entitled to: %q", *site.pmwID)
	}

	surveyTicket := send(v1.SupportCategory_SUPPORT_CATEGORY_PM_WORKFLOW, surveyID)
	survey := read(surveyTicket)
	if survey.userID != nil || survey.hasIPHash || survey.userAgent != "" {
		t.Fatalf("the survey's message carries the sender's account, address or browser: %+v", survey)
	}
	if survey.category != "pm_workflow" || survey.pmwID == nil || *survey.pmwID != surveyID {
		t.Fatalf("stored as %q about %v, want pm_workflow about %s", survey.category, survey.pmwID, surveyID)
	}

	// The console sees the id, so a removal request is one click from
	// the response.
	list, err := repo.ListSupport(ctx, users.ListSupportFilter{Category: users.SupportCategoryPMWorkflow, Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range list.Messages {
		if m.TicketID == surveyTicket {
			found = m.PMWRespondentID == surveyID
		}
	}
	if !found {
		t.Fatalf("the inbox does not show %s with its response id", surveyTicket)
	}

	// The owner's mail names the response and links it in the console.
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m := <-mail.got:
			if !strings.Contains(m.Subject, "[pm workflow]") {
				continue
			}
			if !strings.Contains(m.TextBody, surveyID) || !strings.Contains(m.TextBody, "https://example.test/admin/pm-workflow/"+surveyID) {
				t.Fatalf("the owner's mail does not name and link the response:\n%s", m.TextBody)
			}
			if strings.Contains(m.TextBody, "203.0.113.7") || strings.Contains(m.TextBody, "Signed in: yes") {
				t.Fatalf("the owner's mail carries the sender's address or account:\n%s", m.TextBody)
			}
			return
		case <-deadline:
			t.Fatal("no mail to the owner for the survey's message")
		}
	}
}

// A removal request about a test run (FR-PMW-14) says so in its
// subject, in the inbox and in the owner's mail, so it is never taken for
// a real one. The label comes from the stored flag: a real response, and
// an id that names nothing, are not labelled.
func TestSurveyContactAboutATestRunSaysSoAgainstPostgres(t *testing.T) {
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
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// A throwaway instrument version, so the real version's row is never
	// written with a stand-in definition.
	in := pmworkflow.Current
	suffix, _ := pmworkflow.NewPublicID()
	in.FormVersion = "pmw-test-" + suffix
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM pmw_instruments WHERE form_version = $1`, in.FormVersion) })
	stored := func(test bool) string {
		t.Helper()
		resp := pmworkflow.Response{Consent: true, FormVersion: in.FormVersion, ConsentVersion: in.ConsentVersion,
			Profile: pmworkflow.Profile{Company: "Northfield Builders"},
			Tasks:   []pmworkflow.TaskAnswer{{TaskID: "M01", KCR: "keep"}}, Synthetic: test}
		if err := in.Check(&resp); err != nil {
			t.Fatal(err)
		}
		id, err := repo.PMWInsert(ctx, &in, []byte(`{}`), &resp)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM pmw_respondents WHERE public_id = $1`, id) })
		return id
	}

	mail := &captureMailer{got: make(chan email.Message, 8)}
	h := NewContact(log, repo, NewAuth(log, repo, nil, nil, AuthConfig{}), mail,
		"owner@example.test", "site@example.test", "https://example.test")
	subjects := func(id string) (inbox, mailed string) {
		t.Helper()
		res, err := h.SubmitContact(ctx, surveyContactReq(id, "any-token"))
		if err != nil {
			t.Fatalf("submit about %s: %v", id, err)
		}
		ticket := res.Msg.GetTicketId()
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM support_messages WHERE ticket_id = $1`, ticket) })
		if err := pool.QueryRow(ctx, `SELECT subject FROM support_messages WHERE ticket_id = $1`, ticket).Scan(&inbox); err != nil {
			t.Fatal(err)
		}
		deadline := time.After(5 * time.Second)
		for {
			select {
			case m := <-mail.got:
				if strings.Contains(m.TextBody, id) {
					return inbox, m.Subject
				}
			case <-deadline:
				t.Fatalf("no mail to the owner about %s", id)
			}
		}
	}

	if inbox, mailed := subjects(stored(true)); inbox != "Remove my response (test run)" || !strings.HasSuffix(mailed, "Remove my response (test run)") {
		t.Fatalf("a test run's removal request: inbox %q, mail %q", inbox, mailed)
	}
	for _, id := range []string{stored(false), surveyID} {
		if inbox, mailed := subjects(id); inbox != "Remove my response" || strings.Contains(mailed, "test run") {
			t.Fatalf("labelled as a test run (%s): inbox %q, mail %q", id, inbox, mailed)
		}
	}

	// What the page says about itself (owner's decision, 2026-12-16: a
	// question sent from the test link is labelled too). It decides only
	// when the message names no response. One that does is labelled from
	// that response's stored flag whatever the page says, so opening the
	// contact page from the test link cannot file a real respondent's
	// removal request as a test, and leaving the test link cannot unlabel
	// a test run's.
	send := func(what string, req *connect.Request[v1.SubmitContactRequest]) string {
		t.Helper()
		res, err := h.SubmitContact(ctx, req)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		ticket := res.Msg.GetTicketId()
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM support_messages WHERE ticket_id = $1`, ticket) })
		var inbox string
		if err := pool.QueryRow(ctx, `SELECT subject FROM support_messages WHERE ticket_id = $1`, ticket).Scan(&inbox); err != nil {
			t.Fatal(err)
		}
		return inbox
	}
	question := func(pageSaysTest bool, id string) *connect.Request[v1.SubmitContactRequest] {
		r := surveyContactReq(id, "any-token")
		r.Msg.Subject, r.Msg.Message, r.Msg.PmwTest = "A question about the survey", "How long is it kept?", pageSaysTest
		return r
	}
	for _, c := range []struct {
		what string
		req  *connect.Request[v1.SubmitContactRequest]
		want string
	}{
		{"a question from the test link", question(true, ""), "A question about the survey (test run)"},
		{"a question from the survey's own link", question(false, ""), "A question about the survey"},
		{"about a real response, from the test link", question(true, stored(false)), "A question about the survey"},
		{"about a test run, from the survey's own link", question(false, stored(true)), "A question about the survey (test run)"},
		{"about a test run, from the test link", question(true, stored(true)), "A question about the survey (test run)"},
		{"about a response that is gone, from the test link", question(true, surveyID), "A question about the survey"},
	} {
		if got := send(c.what, c.req); got != c.want {
			t.Errorf("%s: subject %q, want %q", c.what, got, c.want)
		}
	}
	// The flag belongs to the survey's page. On any other message it is
	// ignored, so nothing else on the site can be labelled by sending it.
	other := connect.NewRequest(&v1.SubmitContactRequest{
		Subject: "Hello", Message: "A general note.", Name: "A Sender", Email: "sender@example.test",
		Category: v1.SupportCategory_SUPPORT_CATEGORY_GENERAL_QUESTION, TurnstileToken: "any-token", PmwTest: true,
	})
	other.Header().Set("X-Forwarded-For", "203.0.113.7")
	if got := send("a general message carrying the flag", other); got != "Hello" {
		t.Errorf("a general message carrying the survey's test flag: subject %q, want it unlabelled", got)
	}
}

// The stored shape is enforced by the table too, so no other writer can
// put a free-text value where the console expects an id.
func TestSurveyContactColumnRefusesAnythingButAnID(t *testing.T) {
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
	_, err = pool.Exec(ctx, `
    INSERT INTO support_messages (category, subject, body, sender_name, sender_email, ticket_id, pmw_respondent_id)
    VALUES ('pm_workflow', 's', 'b', '', '', 'TEST-' || gen_random_uuid()::text, 'call me on 555-0100')`)
	if err == nil {
		_, _ = pool.Exec(ctx, `DELETE FROM support_messages WHERE pmw_respondent_id = 'call me on 555-0100'`)
		t.Fatal("support_messages accepted a pmw_respondent_id that is not an id")
	}
}

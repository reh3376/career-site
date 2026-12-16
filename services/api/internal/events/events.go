// Package events is the product event stream: one append-only table,
// one registry of names, one writer used by both the browser beacon
// (through handlers.Events) and the api's own code paths. See
// docs/events/README.md for the registry and the reasoning.
package events

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/reh3376/career-site/services/api/internal/build"
	"github.com/reh3376/career-site/services/api/internal/tenant"
)

// Registry lists every event name the stream accepts and the prop
// keys each may carry. Anything else is dropped at the edge, so the
// table never accumulates ad-hoc shapes. Browser-only names are the
// ones a beacon may send; the rest are written by the api itself.
var Registry = map[string]struct {
	Browser bool
	Props   []string
}{
	// Landing and navigation
	"page.view":           {Browser: true, Props: []string{"title"}},
	"page.leave":          {Browser: true, Props: []string{"dwell_ms"}},
	"landing.mode_switch": {Browser: true, Props: []string{"from", "to"}},
	"landing.cta_click":   {Browser: true, Props: []string{"cta", "href"}},
	"link.external":       {Browser: true, Props: []string{"host"}},
	// Registration and session (server-side)
	"register.submit":        {Props: []string{"user_id"}},
	"verify.success":         {Props: []string{"user_id"}},
	"verify.already_used":    {},
	"approval.requested":     {Props: []string{"user_id"}},
	"approval.decided":       {Props: []string{"user_id", "decision", "channel"}},
	"approval.auto_declined": {Props: []string{"user_id"}},
	"login.success":          {Props: []string{"user_id"}},
	"login.failed":           {Props: []string{"reason"}},
	// Pilot access and the agent account (FSD §5.16, FR-AUTH-20)
	"pilot.flag_changed":     {Props: []string{"user_id", "approved", "via"}},
	"member.deleted":         {Props: []string{"user_id"}},
	"agent.login":            {Props: []string{"user_id", "password_id"}},
	"agent.password_created": {Props: []string{"password_id"}},
	"agent.password_revoked": {Props: []string{"password_id"}},
	"agent.sessions_revoked": {Props: []string{"count"}},
	// Service tokens and the PM data API (ADR 0034, FSD §5.18). What a
	// token did is in audit_log, one row a call. These are the two
	// things done to a token, and the one thing an audit row cannot
	// hold: an attempt that authenticated as nobody. `reason` is which
	// check failed (missing, malformed, unknown, wrong_secret, expired,
	// revoked), which the caller is never told; `token_id` is set when
	// the token had the right shape, and is the public half only.
	"service_token.created": {Props: []string{"token_id", "scopes", "expires_in_days"}},
	"service_token.revoked": {Props: []string{"token_id"}},
	"pmd.auth_failed":       {Props: []string{"token_id", "reason"}},
	// The employer-side pilot (FSD §5.16)
	"pilot.consent":           {Props: []string{"user_id"}},
	"pilot.section_submitted": {Props: []string{"section"}},
	"pilot.comment":           {Props: []string{"target_kind"}},
	"pilot.part_done":         {Props: []string{"part"}},
	"pilot.finished":          {Props: []string{"user_id"}},
	"pilot.session_deleted":   {Props: []string{"user_id"}},
	"logout":                  {},
	"access.expired":          {Props: []string{"user_id"}},
	// Content
	"article.view":       {Browser: true, Props: []string{"slug"}},
	"gallery.view":       {Browser: true, Props: []string{}},
	"gallery.photo_open": {Browser: true, Props: []string{"id"}},
	"repo.click":         {Browser: true, Props: []string{"name"}},
	// JD reviewer (server-side)
	"jd.view":           {Browser: true, Props: []string{}},
	"jd.submitted":      {Props: []string{"submission_id", "chars", "has_apply_url"}},
	"jd.finished":       {Props: []string{"submission_id", "outcome", "score", "threshold", "fit"}},
	"jd.result_viewed":  {Browser: true, Props: []string{"submission_id", "via"}},
	"jd.pdf_downloaded": {Props: []string{"submission_id"}},
	// The clarification loop (Phase 0 step 7): a run wrote follow-up
	// questions for the candidate, and a run closed them.
	"jd.questions_asked":  {Props: []string{"submission_id", "questions", "held"}},
	"jd.questions_closed": {Props: []string{"submission_id", "reason", "judged_again"}},
	// Ground truth and judgment (data layer D3).
	"jd.outcome_recorded":  {Props: []string{"submission_id", "status"}},
	"jd.feedback_recorded": {Props: []string{"submission_id", "target", "rating"}},
	"jd.poll_abandoned":    {Browser: true, Props: []string{"submission_id", "waited_ms"}},
	// A member turned away at the daily cap. Emitted since the quota
	// landed and never recorded, because the name was missing here;
	// found by the registry test, not by anyone noticing the gap.
	"jd.quota_blocked": {Props: []string{"submitted", "limit"}},
	// Ask Roger.
	//
	// The decision_log already says whether an answer was good. None of
	// it says whether an answer was wanted: how many open the assistant
	// and never ask, how many leave while one is being written, whether
	// anyone follows a source. On a box where an answer costs forty
	// seconds, "they left after twenty-five" is the number that decides
	// whether the work goes into speed or into the Q&A bank.
	//
	// chat.answered carries the bank miss alongside the path, so the
	// phrasings worth adding can be ranked from the event stream
	// without joining to decision_log.
	"chat.opened": {Browser: true, Props: []string{"surface"}},
	"chat.asked":  {Props: []string{"conversation_id", "chars", "turn"}},
	"chat.answered": {Props: []string{
		"conversation_id", "path", "total_ms", "miss_reason", "best_similarity",
	}},
	"chat.abandoned":      {Browser: true, Props: []string{"waited_ms", "had_answer"}},
	"chat.citation_click": {Browser: true, Props: []string{"href", "cta"}},
	// Meetings.
	//
	// Three bookings and no idea how many people looked. The booked and
	// cancelled rows are written by the api because they are the facts;
	// the rest is the funnel in front of them, which is where a booking
	// is actually lost.
	"meeting.view":            {Browser: true, Props: []string{}},
	"meeting.duration_picked": {Browser: true, Props: []string{"minutes"}},
	"meeting.slot_picked":     {Browser: true, Props: []string{"minutes", "lead_days"}},
	"meeting.booked":          {Props: []string{"booking_id", "minutes", "mode", "provider", "lead_days"}},
	"meeting.cancelled":       {Props: []string{"booking_id", "by", "lead_days"}},
	"meeting.abandoned":       {Browser: true, Props: []string{"step", "elapsed_ms"}},
	// Contact
	"contact.submitted": {Props: []string{"category", "has_jd"}},
	// The decision test.
	//
	// The funnel is a measurement here, not just operational curiosity.
	// The instrument asks fifteen effortful minutes of a volunteer and
	// the briefing warns them about it, so how many read that warning
	// and leave, and where the ones who start give out, are findings
	// about the burden rather than analytics. page.view on the briefing
	// gives the top of it; these give the rest.
	//
	// block_finished exists because an unfinished run tells us nothing
	// in dt_sessions beyond status='running'. With one event per block
	// the point somebody stopped is in the stream, which is the only
	// place it will ever be.
	//
	// No prop here can expose the key: an event stream is server-side
	// and no participant reads one, but correct counts are per block
	// rather than per item in any case.
	"dtest.started": {Props: []string{"device_class", "audio_mode", "tap_check_passed", "is_repeat", "synthetic"}},
	"dtest.block_finished": {Props: []string{
		"block_no", "load", "correct", "expired", "recall_outcome", "digits_held",
	}},
	// PM workflow review (docs/fsd-pm-workflow.md). Counts only: the
	// answers themselves live in pmw_* and never in the event stream.
	"pmw.submitted":  {Props: []string{"form_version", "tasks", "open_answers", "gave_contact", "synthetic", "profile_given"}},
	"dtest.finished": {Props: []string{"correct", "answered", "expired", "duration_s", "wants_results"}},
	// Admin
	//
	// decision_reviewed carries more than the verdict because the
	// question it has to answer is how the training set is growing, and
	// a graded row that gained a corrected answer is worth something a
	// graded row without one is not. Props outside this list are
	// dropped silently by Record, which is how "corrected" went
	// unstored until a live run surfaced it.
	"admin.decision_reviewed": {Props: []string{"decision_id", "kind", "verdict", "corrected", "dimensions"}},
	"admin.rescore":           {Props: []string{"submission_id"}},
	"admin.fit_bands_changed": {},
	// The requirement as an editable row (FSD FR-HF-03, FR-HF-23).
	// `fields` names what an edit touched, so which parts of an
	// extraction people correct can be read off the stream.
	"admin.requirement_edited":      {Props: []string{"requirement_id", "role_id", "local_id", "version", "fields"}},
	"admin.requirements_released":   {Props: []string{"role_id", "submission_id", "released", "run_started"}},
	"admin.hiring_settings_changed": {Props: []string{"preferred_fraction", "clarification_auto", "clarification_days"}},
	// The clarification loop, candidate's side (Phase 0 step 7). What
	// was asked and answered is in the decision log; these say only that
	// it happened.
	"clarification.requested": {Props: []string{"submission_id", "questions"}},
	"clarification.answered":  {Props: []string{"submission_id", "answer_type", "status"}},
	"clarification.submitted": {Props: []string{"submission_id", "questions", "answered", "run_started"}},
	"clarification.withdrawn": {Props: []string{"submission_id", "stale_judgments"}},
	// A person's override of a judgment, or its withdrawal (FR-HF-08).
	// The model's value rides beside the person's so disagreement, and
	// which basis it falls on, can be read off the stream without a
	// join; `agrees_with_model` marks a confirmation.
	// A résumé asked for on a run's verdicts after review, and its PDF
	// taken (FR-HF-08). It is the owner's alone and never sent, so these
	// two are the whole of its trail on the stream.
	"admin.review_resume_requested":  {Props: []string{"run_id", "submission_id", "reviewed_score", "threshold", "override_count", "again"}},
	"admin.review_resume_downloaded": {Props: []string{"run_id", "submission_id"}},
	"admin.judgment_overridden": {Props: []string{
		"judgment_id", "run_id", "submission_id", "local_id", "action", "role",
		"model_determination", "model_basis", "determination", "basis",
		"agrees_with_model", "override_count",
	}},
	// Also emitted and never recorded until the registry test found it.
	"admin.jd_limit_changed": {Props: []string{"limit"}},
	// Q&A bank. covers_restricted is recorded because approving such an
	// entry is the owner deciding the assistant may speak about
	// compensation, references or something personal, which is the most
	// consequential thing that happens on that screen.
	"admin.qa_entry_created": {Props: []string{"entry_id", "enabled", "covers_restricted"}},
	"admin.qa_entry_updated": {Props: []string{"entry_id", "enabled", "covers_restricted"}},
	"admin.qa_entry_enabled": {Props: []string{"entry_id", "enabled"}},
	"admin.qa_entry_deleted": {Props: []string{"entry_id"}},
	// Backfill from activity_events keeps whatever kind it had.
	"activity.download": {}, "activity.search": {}, "activity.save": {},
	"activity.chat": {}, "activity.escalate": {}, "activity.logout": {},
}

// Event is one row to write. Identity fields are filled by the
// writer from the request context, never by the caller.
type Event struct {
	EventID    string // empty: minted here
	Name       string
	ClientTS   *time.Time
	AnonID     string
	UserID     int64
	SessionID  int64
	UIMode     string
	Path       string
	Referrer   string
	UTM        map[string]string
	Device     string
	ClientAddr string
	Props      map[string]any
}

// Writer inserts events. Salt keys the client-address hash so the
// stored value is not a rainbow-table lookup of visitor addresses.
type Writer struct {
	pool *pgxpool.Pool
	log  *slog.Logger
	salt string
}

// New makes a writer. An empty salt falls back to a fixed dev salt and
// logs it once, so prod never runs unsalted by accident without notice.
func New(pool *pgxpool.Pool, log *slog.Logger, salt string) *Writer {
	if salt == "" {
		log.Warn("events: EVENT_IP_SALT is empty; using the development salt")
		salt = "career-site-dev-salt"
	}
	return &Writer{pool: pool, log: log, salt: salt}
}

// ErrUnknownEvent is returned for names outside the registry.
var ErrUnknownEvent = errors.New("unknown event name")

// Record stores one event. Unknown names and props are rejected here
// so callers get an error in dev; the beacon handler drops silently.
// The bool is false when the event id was already stored (a retried
// batch), which is not an error.
func (w *Writer) Record(ctx context.Context, e Event) (bool, error) {
	if w == nil {
		return false, nil
	}
	spec, ok := Registry[e.Name]
	if !ok {
		return false, ErrUnknownEvent
	}
	props := map[string]any{}
	for _, k := range spec.Props {
		if v, ok := e.Props[k]; ok {
			props[k] = v
		}
	}
	raw, _ := json.Marshal(props)
	if len(raw) > 2048 {
		return false, errors.New("props too large")
	}
	id := strings.ToLower(strings.TrimSpace(e.EventID))
	if id == "" {
		id = NewUUID()
	} else if !IsUUID(id) {
		// Client ids that are not UUIDs are hashed into one so the
		// column stays a uuid and retries still de-duplicate.
		sum := sha256.Sum256([]byte(id))
		id = uuidFromBytes(sum[:16])
	}
	var anon any
	if a := strings.ToLower(strings.TrimSpace(e.AnonID)); IsUUID(a) {
		anon = a
	}
	var utm any
	if len(e.UTM) > 0 {
		b, _ := json.Marshal(e.UTM)
		utm = string(b)
	}
	tag, err := w.pool.Exec(ctx, `
    INSERT INTO events
      (tenant_id, event_id, name, occurred_at, client_ts, anon_id, user_id, session_id, ui_mode,
       path, referrer_host, utm, device, ip_hash, app_commit, props)
    VALUES ($1, $2, $3, now(), $4, $5, NULLIF($6, 0), NULLIF($7, 0), NULLIF($8, ''),
            NULLIF($9, ''), NULLIF($10, ''), $11, NULLIF($12, ''), NULLIF($13, ''), $14, $15)
    ON CONFLICT (event_id) DO NOTHING`,
		tenant.FromContext(ctx).Int64(),
		id, e.Name, e.ClientTS, anon, e.UserID, e.SessionID, e.UIMode,
		truncate(e.Path, 512), referrerHost(e.Referrer), utm, e.Device, w.hashAddr(e.ClientAddr), build.Commit, string(raw))
	if err != nil {
		return false, fmt.Errorf("insert event: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Emit is Record for the api's own code paths: it logs a failure and
// never blocks the caller.
func (w *Writer) Emit(ctx context.Context, e Event) {
	if w == nil {
		return
	}
	if _, err := w.Record(context.WithoutCancel(ctx), e); err != nil {
		w.log.Warn("events: emit failed", slog.String("name", e.Name), slog.String("error", err.Error()))
	}
}

// AnonymizeOlderThan drops identity from old rows (retention rule in
// docs/events/README.md): the row stays for aggregate counts.
func (w *Writer) AnonymizeOlderThan(ctx context.Context, age time.Duration) (int64, error) {
	tag, err := w.pool.Exec(ctx, `
    UPDATE events SET user_id = NULL, session_id = NULL, ip_hash = NULL, anon_id = NULL
     WHERE occurred_at < now() - $1::interval
       AND (user_id IS NOT NULL OR session_id IS NOT NULL OR ip_hash IS NOT NULL OR anon_id IS NOT NULL)`,
		fmt.Sprintf("%d seconds", int64(age.Seconds())))
	if err != nil {
		return 0, fmt.Errorf("anonymize events: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (w *Writer) hashAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	// Strip a port if one rode along.
	if i := strings.LastIndex(addr, ":"); i > 0 && strings.Count(addr, ":") == 1 {
		addr = addr[:i]
	}
	sum := sha256.Sum256([]byte(w.salt + "|" + addr))
	return hex.EncodeToString(sum[:8])
}

func referrerHost(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || u.Host == "" {
		return truncate(ref, 100)
	}
	return truncate(u.Host, 253)
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsUUID reports whether s is a lower-case hyphenated UUID.
func IsUUID(s string) bool { return uuidRe.MatchString(s) }

// NewUUID mints a random (v4) UUID without pulling in a module for it.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("events: crypto/rand unavailable: " + err.Error())
	}
	return uuidFromBytes(b[:])
}

func uuidFromBytes(b []byte) string {
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:16])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// DeviceClass is a coarse device bucket from the user agent, enough
// for a funnel by form factor and nothing more.
func DeviceClass(ua string) string {
	u := strings.ToLower(ua)
	switch {
	case u == "":
		return ""
	case strings.Contains(u, "ipad") || (strings.Contains(u, "android") && !strings.Contains(u, "mobile")) || strings.Contains(u, "tablet"):
		return "tablet"
	case strings.Contains(u, "mobi") || strings.Contains(u, "iphone") || strings.Contains(u, "android"):
		return "phone"
	default:
		return "desktop"
	}
}

// UTMFromQuery keeps the five utm_* parameters, truncated.
func UTMFromQuery(q url.Values) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content"} {
		if v := strings.TrimSpace(q.Get(k)); v != "" {
			out[k] = truncate(v, 100)
		}
	}
	return out
}

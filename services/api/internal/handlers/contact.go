package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/gen/career/v1/careerv1connect"
	"github.com/reh3376/career-site/services/api/internal/email"
	"github.com/reh3376/career-site/services/api/internal/events"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/turnstile"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// Contact implements careerv1connect.ContactServiceHandler.
// Only SubmitContact is wired today; GetContactOptions still returns
// UNIMPLEMENTED from the embedded default until the /contact page needs it.
type Contact struct {
	careerv1connect.UnimplementedContactServiceHandler

	log       *slog.Logger
	users     *users.Repo
	auth      *Auth // for session-cookie lookup
	email     email.Provider
	from      string
	ownerAddr string
	events    *events.Writer // product event stream; nil is silent
	webBase   string
	// turnstile guards the anonymous submission path (FR-CNT-22).
	// Never nil: NewContact defaults it to turnstile.Noop.
	turnstile turnstile.Verifier
}

// SetTurnstile replaces the bot-challenge verifier. main wires the real
// Cloudflare client here when a secret is configured.
func (h *Contact) SetTurnstile(v turnstile.Verifier) {
	if v != nil {
		h.turnstile = v
	}
}

func NewContact(
	log *slog.Logger,
	repo *users.Repo,
	auth *Auth,
	mailer email.Provider,
	from, ownerAddr, webBase string,
) *Contact {
	return &Contact{
		log:       log,
		users:     repo,
		auth:      auth,
		email:     mailer,
		from:      from,
		ownerAddr: ownerAddr,
		webBase:   webBase,
		turnstile: turnstile.Noop{},
	}
}

// SubmitContact accepts a message from either a signed-in member (identity
// from cookie) or an anonymous visitor (name + email on the form). Every
// submission is persisted to support_messages and delivered to
// OWNER_CONTACT_EMAIL. Returns a ticket_id the sender can quote in
// follow-ups.
func (h *Contact) SubmitContact(
	ctx context.Context,
	req *connect.Request[v1.SubmitContactRequest],
) (*connect.Response[v1.SubmitContactResponse], error) {
	msg := req.Msg

	subject := strings.TrimSpace(msg.Subject)
	body := strings.TrimSpace(msg.Message)
	if subject == "" || body == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("subject and message are required"))
	}
	if msg.Category == v1.SupportCategory_SUPPORT_CATEGORY_UNSPECIFIED {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("category is required"))
	}

	// The PM workflow review's own contact page (FSD FR-PMW-15) is
	// anonymous whatever the browser sends. The survey shares an origin
	// with the site, so a respondent who is signed in to the site sends
	// its session cookie with this request, and reading it would file a
	// message that may name their response's user_id under their member
	// account: the one join the survey promises not to make.
	pmw := msg.Category == v1.SupportCategory_SUPPORT_CATEGORY_PM_WORKFLOW

	// The response a survey message is about, which a removal request
	// needs. Checked for shape before the bot check spends the token, and
	// not against the responses: a request about a response already
	// withdrawn must still reach the owner, who can say so. Ignored for
	// every other category, as the decision-test run is.
	var pmwRespondent string
	if pmw {
		pmwRespondent = strings.ToLower(strings.TrimSpace(msg.PmwRespondentId))
		if pmwRespondent != "" && !pmworkflow.ValidPublicID(pmwRespondent) {
			return nil, connect.NewError(connect.CodeInvalidArgument,
				errors.New("that user_id does not look right: it is pmw_ and 12 letters and digits, as shown after you submitted"))
		}
	}

	// Identity: prefer the session cookie; fall back to the form fields.
	var (
		userID      *int64
		senderName  string
		senderEmail string
		authNote    string
		member      *users.User
	)
	if !pmw {
		if u, err := h.auth.LookupSessionUser(ctx, req); err == nil && u != nil {
			member = u
		}
	}
	if u := member; u != nil {
		id := u.ID
		userID = &id
		senderName = u.Name
		senderEmail = u.Email
		authNote = fmt.Sprintf("user id %d", u.ID)
	} else {
		// Anonymous: name + email required + valid, with one exception.
		name := strings.TrimSpace(msg.Name)
		addr := strings.ToLower(strings.TrimSpace(msg.Email))

		// A decision-test participant may write without identifying
		// themselves. The test tells them every field is optional and
		// that the measurement does not need their name, and the page
		// this arrives from repeats it one paragraph above the box.
		// Requiring a name there would mean a participant who took
		// that at its word has to invent one before they can say the
		// test was hard, which is a worse outcome than an unsigned
		// note in the inbox.
		//
		// The survey's contact page is the same case: the survey is
		// anonymous, and a removal request needs only the user_id.
		//
		// Turnstile below still applies, so this relaxes who may
		// write, never whether a bot may.
		anon := msg.Category == v1.SupportCategory_SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK || pmw
		if !anon && (name == "" || addr == "") {
			return nil, connect.NewError(connect.CodeInvalidArgument,
				errors.New("name and email are required when not signed in"))
		}
		// An address that is given is still checked. Feedback with a
		// typo'd address is worse than feedback with none: it reads as
		// a reply the sender is waiting for, and the reply bounces.
		if addr != "" {
			if _, err := mail.ParseAddress(addr); err != nil {
				return nil, connect.NewError(connect.CodeInvalidArgument,
					errors.New("email does not look valid"))
			}
		}
		// Turnstile (FR-CNT-22), anonymous path only: a signed-in
		// member has already cleared the challenge at registration.
		// Same policy as Register, from the same place: a token
		// Cloudflare rejects is refused, a Cloudflare we cannot reach
		// admits with a logged error.
		if verdict, err := (turnstile.FailOpen{Inner: h.turnstile}).
			Verify(ctx, msg.TurnstileToken, ClientIP(req)); err != nil {
			h.log.Error("turnstile unreachable; admitting anonymous contact unverified",
				slog.String("error", err.Error()))
		} else if !verdict.OK {
			if verdict.InvalidSecret() {
				h.log.Error("turnstile rejected our secret; anonymous contact is blocked for everyone",
					slog.Any("error_codes", verdict.ErrorCodes))
			}
			return nil, connect.NewError(connect.CodeFailedPrecondition,
				errors.New("bot check failed; reload the page and try again"))
		}
		senderName = name
		senderEmail = addr
	}

	replyChannel := "email"
	if msg.ReplyChannel == v1.SubmitContactRequest_REPLY_CHANNEL_LINKEDIN {
		replyChannel = "linkedin"
	}

	// Hiring-inquiry extras. Persisted only when the category is
	// HIRING_INQUIRY; a submitter with a different category who
	// happens to send these fields sees them dropped silently.
	var hiringRole, hiringJDURL, hiringTargetStart string
	if msg.Category == v1.SupportCategory_SUPPORT_CATEGORY_HIRING_INQUIRY {
		hiringRole = strings.TrimSpace(msg.HiringRole)
		hiringJDURL = strings.TrimSpace(msg.HiringJdUrl)
		hiringTargetStart = strings.TrimSpace(msg.HiringTargetStart)
	}

	// The decision-test run this came from, kept only when it names a
	// run that actually finished.
	//
	// Verified rather than trusted, because the whole value of the
	// field to the admin console is that it distinguishes somebody who
	// took the test from somebody who says they did. An id that names
	// nothing, or names a run still in progress, is dropped and the
	// message is stored without it: feedback is worth keeping either
	// way, and silently storing an unverified claim as though it were
	// checked is the failure this is meant to avoid.
	var dtSession string
	if msg.Category == v1.SupportCategory_SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK {
		if key := strings.TrimSpace(msg.DtSessionPublicId); key != "" {
			sess, err := h.users.DTSessionByKey(ctx, key)
			switch {
			case err != nil:
				h.log.Warn("decision-test feedback names a session that could not be read",
					slog.String("error", err.Error()))
			case sess.Status != "completed":
				h.log.Warn("decision-test feedback names a run that did not finish",
					slog.String("status", sess.Status))
			default:
				dtSession = sess.PublicID
			}
		}
	}

	// A message about a test run (FR-PMW-14) says so in its subject, in
	// the inbox and the owner's mail, so a test removal request is never
	// taken for a real one. When the message names a response, the label
	// comes from that response's stored flag and from nothing the page
	// sends: a real respondent's removal request must never be filed as
	// a test because of how the page was opened. A response that is gone
	// or cannot be read is not labelled; the message goes through either
	// way.
	//
	// A question names no response, so there is nothing stored to ask.
	// One sent from the survey's test link is labelled on the page's word
	// (owner's decision, 2026-12-16). The worst a false word can do is
	// put the label on a real question, which still arrives.
	switch {
	case pmwRespondent != "":
		test, err := h.users.PMWIsTest(ctx, pmwRespondent)
		if err != nil {
			h.log.Warn("survey message names a response that could not be read", slog.String("error", err.Error()))
		}
		if test {
			subject += " (test run)"
		}
	case pmw && msg.GetPmwTest():
		subject += " (test run)"
	}

	ipHash, userAgent := hashIPBytes(ClientIP(req)), req.Header().Get("User-Agent")
	if pmw {
		// Neither for the survey's page. The consent text says the IP
		// address is not stored with the answers, and a message that
		// names a user_id is stored with them in all but table.
		ipHash, userAgent = nil, ""
	}

	stored, err := h.users.CreateSupport(ctx, users.CreateSupportInput{
		Category:          categoryFromProto(msg.Category),
		DTSessionPublicID: dtSession,
		Subject:           subject,
		Body:              body,
		UserID:            userID,
		SenderName:        senderName,
		SenderEmail:       senderEmail,
		ReplyChannel:      replyChannel,
		IPHash:            ipHash,
		UserAgent:         userAgent,
		HiringRole:        hiringRole,
		HiringJDURL:       hiringJDURL,
		HiringTargetStart: hiringTargetStart,
		PMWRespondentID:   pmwRespondent,
	})
	if err != nil {
		h.log.Error("support insert failed", slog.String("error", err.Error()))
		return nil, connect.NewError(connect.CodeInternal, errors.New("submit failed"))
	}
	var eventUser int64
	if userID != nil {
		eventUser = *userID
	}
	props := map[string]any{"category": string(stored.Category), "has_jd": hiringJDURL != ""}
	ev := requestEvent(req, "contact.submitted", eventUser, props)
	if pmw {
		// Built by hand, as pmw.submitted is: no first-party visitor id,
		// no address and no ui mode, any of which would join the message
		// to the sender's other visits. A count needs none of them.
		ev = events.Event{Name: "contact.submitted",
			Device: events.DeviceClass(req.Header().Get("User-Agent")), Props: props}
	}
	h.events.Emit(ctx, ev)

	go func() {
		emailCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := h.sendSupportNotification(emailCtx, stored, authNote); err != nil {
			h.log.Error("support-notification email failed",
				slog.String("ticket", stored.TicketID),
				slog.String("error", err.Error()))
		}
	}()

	return connect.NewResponse(&v1.SubmitContactResponse{
		TicketId: stored.TicketID,
	}), nil
}

func (h *Contact) sendSupportNotification(ctx context.Context, m *users.SupportMessage, authNote string) error {
	// Decision-test feedback may be unsigned by design, so the template
	// is given something to print rather than two empty strings, which
	// read as a bug in the mail rather than as a deliberate choice by
	// the sender.
	senderName, senderEmail := m.SenderName, m.SenderEmail
	if senderName == "" {
		senderName = "(not given)"
	}
	if senderEmail == "" {
		senderEmail = "(not given, no reply possible)"
	}
	// The run goes in its own field, never appended to authNote.
	//
	// authNote answers "was this sender signed in", and the template
	// reads any non-empty value as yes. Folding the run into it made
	// every anonymous decision-test note report "Signed in: yes",
	// which is the opposite of true and exactly the kind of wrong
	// detail that stops a console being trusted. Caught on the first
	// real email, not by any test, because both halves were correct in
	// isolation.

	text, html, err := email.SupportNotificationTemplate.Render(map[string]any{
		"Category":    categoryDisplay(m.Category),
		"Subject":     m.Subject,
		"Body":        m.Body,
		"SenderName":  senderName,
		"SenderEmail": senderEmail,
		"Auth":        authNote,
		"Run":         m.DTSessionPublicID,
		"Response":    m.PMWRespondentID,
		"ResponseURL": h.webBase + "/admin/pm-workflow/" + m.PMWRespondentID,
		"TicketID":    m.TicketID,
		"SubmittedAt": m.CreatedAt.UTC().Format(time.RFC1123),
		"ReviewURL":   h.webBase + "/admin/support",
	})
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}
	return h.email.Send(ctx, email.Message{
		To:       h.ownerAddr,
		From:     h.from,
		Subject:  fmt.Sprintf("[%s] %s", categoryShort(m.Category), m.Subject),
		TextBody: text,
		HTMLBody: html,
		Kind:     "contact_owner",
	})
}

func categoryFromProto(c v1.SupportCategory) users.SupportCategory {
	switch c {
	case v1.SupportCategory_SUPPORT_CATEGORY_GENERAL_QUESTION:
		return users.SupportCategoryGeneralQuestion
	case v1.SupportCategory_SUPPORT_CATEGORY_BUG_REPORT:
		return users.SupportCategoryBugReport
	case v1.SupportCategory_SUPPORT_CATEGORY_FEATURE_REQUEST:
		return users.SupportCategoryFeatureRequest
	case v1.SupportCategory_SUPPORT_CATEGORY_CONTRIBUTOR_ACCESS:
		return users.SupportCategoryContributorAccess
	case v1.SupportCategory_SUPPORT_CATEGORY_PRESS_INQUIRY:
		return users.SupportCategoryPressInquiry
	case v1.SupportCategory_SUPPORT_CATEGORY_HIRING_INQUIRY:
		return users.SupportCategoryHiringInquiry
	case v1.SupportCategory_SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK:
		return users.SupportCategoryDecisionTestFeedback
	case v1.SupportCategory_SUPPORT_CATEGORY_PM_WORKFLOW:
		return users.SupportCategoryPMWorkflow
	default:
		return users.SupportCategoryOther
	}
}

// categoryDisplay is the human-readable label used inside the email body.
func categoryDisplay(c users.SupportCategory) string {
	switch c {
	case users.SupportCategoryGeneralQuestion:
		return "General question"
	case users.SupportCategoryBugReport:
		return "Bug report"
	case users.SupportCategoryFeatureRequest:
		return "Feature request"
	case users.SupportCategoryContributorAccess:
		return "Contributor access request"
	case users.SupportCategoryHiringInquiry:
		return "Hiring inquiry"
	case users.SupportCategoryPressInquiry:
		return "Press / interview inquiry"
	case users.SupportCategoryDecisionTestFeedback:
		return "Decision test feedback"
	case users.SupportCategoryPMWorkflow:
		return "PM workflow review"
	default:
		return "Other"
	}
}

// categoryShort is the tag inside the email subject line.
func categoryShort(c users.SupportCategory) string {
	switch c {
	case users.SupportCategoryBugReport:
		return "bug"
	case users.SupportCategoryFeatureRequest:
		return "feature"
	case users.SupportCategoryContributorAccess:
		return "contributor"
	case users.SupportCategoryPressInquiry:
		return "press"
	case users.SupportCategoryGeneralQuestion:
		return "question"
	case users.SupportCategoryDecisionTestFeedback:
		return "decision test"
	case users.SupportCategoryPMWorkflow:
		return "pm workflow"
	default:
		return "support"
	}
}

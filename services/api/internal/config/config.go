// Package config reads runtime configuration from the environment.
// One config struct, one loader; values are read once at start.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr            string
	Env             string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	SidecarAddr     string
	SidecarTimeout  time.Duration
	// CorpusRoot is the base directory the corpus filesystem walker
	// reads from when an admin hits ReindexCorpus. Each source_kind
	// resolves to a subdirectory (e.g. `article` → `<root>/articles`).
	// In prod this is a docker bind-mount of `apps/web/content` to
	// `/corpus:ro`, so the walker sees the same markdown that ships
	// with the web bundle.
	CorpusRoot string
	// CorpusPrivateRoot is the bind-mount of the curated private corpus
	// (synced from docs/personal by `make sync-corpus`). Each top-level
	// directory under it is a source_kind; everything ingested from it
	// is visibility=corpus_only.
	CorpusPrivateRoot string
	// LLMMonthlyCallCap bounds LLM gateway calls per calendar month
	// (Phase 4 guardrail #8). 0 = unlimited; set it in prod once a
	// metered provider is in play.
	LLMMonthlyCallCap int64
	// JDMatchThreshold is the requirement-weighted score at or above
	// which a JD gets a tailored résumé. It is model-dependent (each
	// judge model reads evidence with its own strictness), so it lives
	// in .env.prod next to OLLAMA_LLM_MODEL and is recalibrated with
	// it; docs/llm-tuning-log.md records the value per model.
	JDMatchThreshold float64
	// JDDailyLimit caps how many postings one member may submit in a
	// rolling 24 hours. A submission is roughly an hour of inference on
	// this box, so the ceiling is capacity, not politeness: without it
	// one member with a script takes the site down.
	//
	// Three, because the limit has to bound the window it is measured
	// over. Five members at five each is 25 reviews, which at the
	// measured pace is more than a day of continuous inference, so the
	// queue would outrun the day it is supposed to fit inside. 0
	// disables the cap.
	JDDailyLimit int
	// JDPipelineTimeout bounds one submission's score + generate run.
	// CPU inference of a two-page résumé can take minutes.
	JDPipelineTimeout time.Duration
	// LLMNumCtx is the model context window the sidecar requests; the
	// API budgets its judgment batches and résumé evidence to it so the
	// pipeline fits the box (8192, set on the CPX31 with qwen3:8b).
	LLMNumCtx int
	// LLMAllowStub lets the structured JD assessor run against the
	// sidecar's stub provider (schema-valid, meaningless output). Off
	// by default so a stub never gates real submissions.
	LLMAllowStub bool

	// DTAllowFixtureBank lets the decision test draw from the fixture
	// item bank.
	//
	// The real items are not in this repository: they are synced into
	// production from a private source, because an answer key in a
	// public migration is an answer key anybody can read. The public
	// repo seeds structurally valid placeholders instead, so CI and a
	// laptop have something to draw from.
	//
	// Off by default, which is the safe direction. A production
	// database that never received the real bank refuses to start a run
	// rather than quietly asking a volunteer what two plus two is, and a
	// developer who forgets to set it gets a clear refusal rather than
	// a confusing pass.
	DTAllowFixtureBank bool
	// PMWCollectContact shows the optional follow-up email box on the
	// PM workflow review (/pm_workflow). Off unless set, so a dev stack
	// never collects addresses; production sets it to 1 (owner's
	// decision, 2026-12-15: optional follow-up email). PMW_COLLECT_CONTACT=1.
	PMWCollectContact bool
	// PMDAPIEnabled is the PM data API's kill switch (FSD §5.18, ADR
	// 0034). Off unless set, so a dev stack serves no data to a token;
	// production sets it to 1. Setting it to 0 and redeploying refuses
	// every service token at once. PMD_API_ENABLED=1.
	PMDAPIEnabled bool
	// PMDRatePerMin is the calls one service token may make in a minute
	// across the PM data API. PMD_RATE_PER_MIN, default 60.
	PMDRatePerMin int
	// PMDExportPerMin is the ExportPmDataset calls one service token may
	// make in a minute, within the above. PMD_EXPORT_PER_MIN, default 10.
	PMDExportPerMin int
	// PMDMinGroupSize is the fewest respondents a group of a grouped
	// query may hold before its figures are hidden. PMD_MIN_GROUP_SIZE,
	// default 5, never below 3.
	PMDMinGroupSize int
	// ResumePDFOwnerPassword locks editing on generated résumé PDFs
	// (the user password is empty, so they open freely). Empty skips
	// PDF rendering; never commit the value, the repo is public.
	ResumePDFOwnerPassword string
	DatabaseURL            string
	// DatabaseURLReadonly is an optional DSN used by the /admin/db
	// surface. When set, the SQL console runs through this pool
	// instead of the write-capable app pool, so the SELECT-only guard
	// in adminquery is defence in depth rather than the only line.
	// Empty → the console falls back to the main pool with a warn
	// log at boot.
	DatabaseURLReadonly string
	// DBReadonlyPassword, when set, is applied at boot via
	// `ALTER ROLE career_admin_readonly LOGIN PASSWORD '...'` so the
	// role created by the migration becomes usable. Keeps the
	// bootstrap out of migration files (secrets never land in git).
	DBReadonlyPassword string
	DBTimeout          time.Duration
	SkipMigrate        bool

	// Auth / email
	WebBaseURL        string
	OwnerContactEmail string

	// Google Calendar, for the meeting scheduler. Empty client
	// credentials leave booking switched off, which the member-facing
	// page states plainly rather than showing an empty calendar.
	GoogleClientID     string
	GoogleClientSecret string
	// SecretsKey is the base64 AES-256 key that seals the stored refresh
	// token (internal/secrets). Without it the connect flow refuses,
	// because storing the token in plaintext is not an option this
	// application offers.
	SecretsKey        string
	MailFrom          string
	ConsentVersion    string
	EmailProvider     string // "smtp" (default in dev) or "resend"
	SMTPHost          string
	SMTPPort          int
	SMTPUser          string
	SMTPPass          string
	ResendAPIKey      string
	PwnedCheckEnabled bool

	// TurnstileSecretKey is the Cloudflare Turnstile server-side secret
	// guarding registration (FR-AUTH-09) and anonymous contact
	// (FR-CNT-22). Empty in dev, which wires turnstile.Noop so the forms
	// work without a Cloudflare account. Production REQUIRES it: Load
	// refuses to return a Config without it, so the API does not boot.
	// That is deliberate, per ADR 0031 — the alternative is a declared
	// control that is silently inert, which is exactly how
	// AUTH_INTERCEPTOR_MODE spent a week in observe mode.
	TurnstileSecretKey string

	// Scheduler
	ExpirySchedulerInterval time.Duration
	// PendingApprovalTTL bounds how long a verified user may sit in
	// pending_approval before auto-decline (FR-AUTH-16). Default 7 days.
	PendingApprovalTTL time.Duration

	// One-click Accept/Decline signing key (FR-AUTH-15).
	// Empty in dev auto-generates a random one at boot (with a warn log)
	// so `docker compose up` works without extra config; production sets a
	// stable value.
	DecisionTokenSecret []byte
	DecisionTokenTTL    time.Duration

	// Product event stream (docs/events/README.md). EventIPSalt keys
	// the client-address hash stored with each event; empty falls back
	// to a fixed dev salt with a warning. EventIdentityRetention is how
	// long identity columns (user, session, anon id, address hash) stay
	// on a row before the nightly job blanks them; the row itself is
	// kept for aggregate counts.
	EventIPSalt            string
	EventIdentityRetention time.Duration

	// Sessions (FR-AUTH-08)
	SessionTTL time.Duration
	// AgentLoginUsername is the agent account's fixed sign-in name
	// (FSD FR-AUTH-20); AgentSessionTTL is the life of a session a
	// one-time agent password mints.
	AgentLoginUsername string
	AgentSessionTTL    time.Duration
	CookieSecure       bool

	// Admin bootstrap. When both are set the API ensures a user with
	// AdminEmail exists in role=admin, status=active on every boot,
	// re-hashing AdminPassword when it differs. Empty in dev; set in prod.
	AdminEmail    string
	AdminPassword string
}

func Load() (Config, error) {
	cfg := Config{
		Addr:                   envOr("API_ADDR", ":8080"),
		Env:                    envOr("API_ENV", "development"),
		ReadTimeout:            15 * time.Second,
		WriteTimeout:           30 * time.Second,
		ShutdownTimeout:        10 * time.Second,
		SidecarAddr:            envOr("SIDECAR_ADDR", "localhost:50051"),
		SidecarTimeout:         2 * time.Second,
		CorpusRoot:             envOr("CORPUS_ROOT", "/corpus"),
		CorpusPrivateRoot:      envOr("CORPUS_PRIVATE_ROOT", "/corpus-private"),
		LLMMonthlyCallCap:      int64(envIntOr("LLM_MONTHLY_CALL_CAP", 0)),
		JDMatchThreshold:       envFloatOr("JD_MATCH_THRESHOLD", 0.55),
		JDDailyLimit:           envIntOr("JD_DAILY_LIMIT", 3),
		JDPipelineTimeout:      time.Duration(envIntOr("JD_PIPELINE_TIMEOUT_SECONDS", 900)) * time.Second,
		LLMAllowStub:           os.Getenv("LLM_ALLOW_STUB") == "1",
		DTAllowFixtureBank:     os.Getenv("DT_ALLOW_FIXTURE_BANK") == "1",
		PMWCollectContact:      os.Getenv("PMW_COLLECT_CONTACT") == "1",
		PMDAPIEnabled:          os.Getenv("PMD_API_ENABLED") == "1",
		PMDRatePerMin:          envIntOr("PMD_RATE_PER_MIN", 60),
		PMDExportPerMin:        envIntOr("PMD_EXPORT_PER_MIN", 10),
		PMDMinGroupSize:        envIntOr("PMD_MIN_GROUP_SIZE", 5),
		LLMNumCtx:              envIntOr("LLM_NUM_CTX", 16384),
		ResumePDFOwnerPassword: os.Getenv("RESUME_PDF_OWNER_PASSWORD"),
		DatabaseURL:            envOr("DATABASE_URL", "postgres://career:career_dev_only@localhost:5432/career?sslmode=disable"),
		DatabaseURLReadonly:    os.Getenv("DATABASE_URL_READONLY"),
		DBReadonlyPassword:     os.Getenv("DB_READONLY_PASSWORD"),
		DBTimeout:              2 * time.Second,
		SkipMigrate:            os.Getenv("API_SKIP_MIGRATE") == "1",

		WebBaseURL:         envOr("WEB_BASE_URL", "http://localhost"),
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		SecretsKey:         os.Getenv("SECRETS_KEY"),
		OwnerContactEmail:  envOr("OWNER_CONTACT_EMAIL", "rogerhenley345@gmail.com"),
		MailFrom:           envOr("MAIL_FROM", "career-site <noreply@career-site.local>"),
		ConsentVersion:     os.Getenv("CONSENT_VERSION"),
		EmailProvider:      envOr("EMAIL_PROVIDER", "smtp"),
		SMTPHost:           envOr("SMTP_HOST", "mailpit"),
		SMTPPort:           envIntOr("SMTP_PORT", 1025),
		SMTPUser:           os.Getenv("SMTP_USER"),
		SMTPPass:           os.Getenv("SMTP_PASS"),
		ResendAPIKey:       os.Getenv("RESEND_API_KEY"),
		PwnedCheckEnabled:  os.Getenv("PWNED_CHECK_ENABLED") == "1",
		TurnstileSecretKey: strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")),

		ExpirySchedulerInterval: time.Duration(envIntOr("EXPIRY_INTERVAL_SECONDS", 3600)) * time.Second,
		PendingApprovalTTL:      time.Duration(envIntOr("PENDING_APPROVAL_TTL_HOURS", 24*7)) * time.Hour,

		DecisionTokenTTL: time.Duration(envIntOr("DECISION_TOKEN_TTL_HOURS", 24*7)) * time.Hour,

		SessionTTL:         time.Duration(envIntOr("SESSION_TTL_HOURS", 24*30)) * time.Hour,
		AgentLoginUsername: envOr("AGENT_LOGIN_USERNAME", "agent@345"),
		AgentSessionTTL:    time.Duration(envIntOr("AGENT_SESSION_TTL_HOURS", 8)) * time.Hour,
		CookieSecure:       os.Getenv("COOKIE_SECURE") == "1",

		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_USERNAME"))),
		AdminPassword: os.Getenv("CAREER_SITE_ADMIN_PW"),

		EventIPSalt:            os.Getenv("EVENT_IP_SALT"),
		EventIdentityRetention: time.Duration(envIntOr("EVENT_IDENTITY_RETENTION_DAYS", 400)) * 24 * time.Hour,
	}
	if secretHex := os.Getenv("DECISION_TOKEN_SECRET"); secretHex != "" {
		s, err := hexDecode(secretHex)
		if err != nil {
			return Config{}, fmt.Errorf("DECISION_TOKEN_SECRET: %w", err)
		}
		cfg.DecisionTokenSecret = s
	}
	if v := os.Getenv("API_READ_TIMEOUT_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("API_READ_TIMEOUT_SECONDS: %w", err)
		}
		cfg.ReadTimeout = time.Duration(n) * time.Second
	}
	if v := os.Getenv("API_WRITE_TIMEOUT_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("API_WRITE_TIMEOUT_SECONDS: %w", err)
		}
		cfg.WriteTimeout = time.Duration(n) * time.Second
	}
	if err := cfg.requireTurnstileInProduction(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// requireTurnstileInProduction refuses to hand back a production Config
// whose Turnstile secret is missing or obviously not a secret.
//
// The point is not to validate Cloudflare's key format — only Cloudflare
// can do that, and it does, on the first siteverify call. The point is
// that the two ways this control silently disappears are an unset
// variable and a truncated paste, and both are catchable here, at boot,
// where the failure is loud and attributable. A control that fails to
// arrive should take the deploy down, not the protection.
//
// Dev and docker get Noop verification instead; see turnstile.Noop.
func (c Config) requireTurnstileInProduction() error {
	if c.Env != "production" {
		return nil
	}
	const minSecretLen = 20 // Cloudflare's are ~35; a truncated paste is not
	switch {
	case c.TurnstileSecretKey == "":
		return fmt.Errorf("TURNSTILE_SECRET_KEY is required when API_ENV=production: " +
			"registration and anonymous contact are declared Turnstile-protected " +
			"(FR-AUTH-09, FR-CNT-22) and will not run unprotected. Set it in " +
			".env.prod and confirm docker-compose.prod.yml passes it through")
	case len(c.TurnstileSecretKey) < minSecretLen:
		return fmt.Errorf("TURNSTILE_SECRET_KEY is %d characters, shorter than any "+
			"real Turnstile secret (%d minimum): it looks truncated",
			len(c.TurnstileSecretKey), minSecretLen)
	case strings.ContainsAny(c.TurnstileSecretKey, " \t\r\n\"'"):
		return fmt.Errorf("TURNSTILE_SECRET_KEY contains whitespace or quote characters: " +
			"check for stray quoting in .env.prod")
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envFloatOr(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func hexDecode(s string) ([]byte, error) {
	b := make([]byte, len(s)/2)
	for i := 0; i < len(s)/2; i++ {
		var hi, lo byte
		if err := hexNibble(s[2*i], &hi); err != nil {
			return nil, err
		}
		if err := hexNibble(s[2*i+1], &lo); err != nil {
			return nil, err
		}
		b[i] = hi<<4 | lo
	}
	return b, nil
}

func hexNibble(c byte, out *byte) error {
	switch {
	case c >= '0' && c <= '9':
		*out = c - '0'
	case c >= 'a' && c <= 'f':
		*out = c - 'a' + 10
	case c >= 'A' && c <= 'F':
		*out = c - 'A' + 10
	default:
		return fmt.Errorf("invalid hex character %q", c)
	}
	return nil
}

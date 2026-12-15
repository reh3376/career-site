// Command api runs the career-site HTTP API.
package main

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/reh3376/career-site/services/api/internal/auditpolicy"
	"github.com/reh3376/career-site/services/api/internal/auth"
	"github.com/reh3376/career-site/services/api/internal/authpolicy"
	"github.com/reh3376/career-site/services/api/internal/chat"
	"github.com/reh3376/career-site/services/api/internal/config"
	"github.com/reh3376/career-site/services/api/internal/db"
	"github.com/reh3376/career-site/services/api/internal/email"
	"github.com/reh3376/career-site/services/api/internal/events"
	"github.com/reh3376/career-site/services/api/internal/handlers"
	"github.com/reh3376/career-site/services/api/internal/hiring"
	"github.com/reh3376/career-site/services/api/internal/ingest"
	"github.com/reh3376/career-site/services/api/internal/jd"
	"github.com/reh3376/career-site/services/api/internal/llm"
	"github.com/reh3376/career-site/services/api/internal/scheduler"
	"github.com/reh3376/career-site/services/api/internal/scheduling"
	"github.com/reh3376/career-site/services/api/internal/secrets"
	"github.com/reh3376/career-site/services/api/internal/server"
	"github.com/reh3376/career-site/services/api/internal/sidecar"
	"github.com/reh3376/career-site/services/api/internal/turnstile"
	"github.com/reh3376/career-site/services/api/internal/users"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		log.Error("config load failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// Build the auth policy from the proto before anything else is
	// touched. It needs only the descriptors compiled into this binary,
	// so it is the cheapest possible failure: no migrations have run and
	// no connection has been opened.
	//
	// This exits rather than warning. A method that declares no auth
	// level has no policy to enforce, and once the S3/S4 interceptor is
	// live, "no policy" has to mean denied; a server that starts anyway
	// would serve that method as a 500 or, worse, a hole. Failing here
	// is loud, happens during the deploy, and `rollout.sh --rollback`
	// puts the previous image back.
	//
	// It also makes a claim in options.proto true for the first time.
	// The AuthLevel enum's comment said "Lint fails any method that
	// leaves the level unspecified"; no such lint rule existed.
	authPolicy, err := authpolicy.Build()
	if err != nil {
		log.Error("auth policy incomplete, refusing to start",
			slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("auth policy loaded", slog.String("policy", authPolicy.Summary()))

	// The audit policy, same shape and for the same reason. FR-ADM-09
	// says every admin action is recorded; audit_log held zero rows for
	// a year while three requirement rows said otherwise. The contract
	// now has to say, per admin method, whether a call is recorded, and
	// this refuses to start when one does not.
	auditPolicy, err := auditpolicy.Build()
	if err != nil {
		log.Error("audit policy incomplete, refusing to start",
			slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("audit policy loaded", slog.String("policy", auditPolicy.Summary()))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if !cfg.SkipMigrate {
		log.Info("running migrations")
		if err := db.Migrate(ctx, cfg.DatabaseURL); err != nil {
			log.Error("migrate failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("db open failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	// Read-only role for the /admin/db console. When
	// DB_READONLY_PASSWORD is set, flip the role created by migration
	// 00005 to LOGIN + password. Then, if DATABASE_URL_READONLY is
	// set, open a second pool that connects with that role — the SQL
	// console runs through it so a bug in the SELECT-only guard can't
	// write anything. In dev, both are unset and the console falls
	// back to the main pool with a warn.
	var readonlyPool *db.Pool
	if cfg.DBReadonlyPassword != "" {
		if err := pool.SetReadonlyRolePassword(ctx, cfg.DBReadonlyPassword); err != nil {
			log.Error("set readonly role password failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		log.Info("readonly role password synced")
	}
	if cfg.DatabaseURLReadonly != "" {
		readonlyPool, err = db.Open(ctx, cfg.DatabaseURLReadonly)
		if err != nil {
			log.Error("readonly db open failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		defer readonlyPool.Close()
		log.Info("admin/db surface using dedicated readonly pool")
	} else {
		readonlyPool = pool
		log.Warn("admin/db surface using write-capable pool — set DATABASE_URL_READONLY in prod")
	}

	sc, err := sidecar.Dial(cfg.SidecarAddr, cfg.SidecarTimeout)
	if err != nil {
		log.Error("sidecar client init failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer sc.Close()

	mailer, err := email.NewFromConfig(email.Config{
		Provider:  cfg.EmailProvider,
		From:      cfg.MailFrom,
		SMTPHost:  cfg.SMTPHost,
		SMTPPort:  cfg.SMTPPort,
		SMTPUser:  cfg.SMTPUser,
		SMTPPass:  cfg.SMTPPass,
		ResendKey: cfg.ResendAPIKey,
	})
	if err != nil {
		log.Error("email provider init failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("email provider ready", slog.String("provider", mailer.Name()))

	var pwned auth.PwnedChecker = auth.NoopPwnedChecker{}
	if cfg.PwnedCheckEnabled {
		pwned = auth.NewHIBPChecker()
		log.Info("HIBP pwned-password check enabled")
	}

	// Turnstile (FR-AUTH-09, FR-CNT-22). The secret is the switch; it
	// cannot be absent in production because config.Load refuses to
	// return a Config without one, so the Noop branch is a dev-only
	// path and the boot log says which one is live.
	var bots turnstile.Verifier = turnstile.Noop{}
	if cfg.TurnstileSecretKey != "" {
		bots = turnstile.New(cfg.TurnstileSecretKey)
		log.Info("turnstile enabled", slog.String("surfaces", "register,anonymous-contact"))
	} else {
		log.Warn("turnstile NOT enabled: no TURNSTILE_SECRET_KEY; " +
			"registration and anonymous contact accept any token")
	}

	// Decision-token secret. Prod supplies a stable value in
	// DECISION_TOKEN_SECRET so existing links keep working across restarts;
	// dev boots with a random one and warns.
	if len(cfg.DecisionTokenSecret) == 0 {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			log.Error("generate decision-token secret failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		cfg.DecisionTokenSecret = buf
		log.Warn("DECISION_TOKEN_SECRET not set — generated a random one; existing email links will not survive a restart")
	}

	userRepo := users.New(pool.Pool)

	// Every outbound email is audited to notification_deliveries so
	// the admin console can show per-member delivery history and
	// offer a resend. Wrapped here, after the repo exists, and handed
	// to every handler in place of the raw provider.
	mailer = email.Audited{Inner: mailer, Sink: userRepo, Log: log}

	// Admin bootstrap. When ADMIN_USERNAME + CAREER_SITE_ADMIN_PW are set,
	// ensure the row exists in role=admin, status=active so Roger can sign
	// in on the very first deploy. See users.EnsureAdmin for the upsert.
	if cfg.AdminEmail != "" && cfg.AdminPassword != "" {
		hash, err := auth.HashPassword(cfg.AdminPassword)
		if err != nil {
			log.Error("hash admin password failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		if err := userRepo.EnsureAdmin(ctx, cfg.AdminEmail, "Roger Henley", hash); err != nil {
			log.Error("ensure admin failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
		log.Info("admin bootstrap ok", slog.String("email", cfg.AdminEmail))
	}
	// The agent account (FR-AUTH-20): created once, never given a
	// password hash, signed in only by a one-time password from the
	// admin console. See users.EnsureAgentUser.
	if cfg.AgentLoginUsername != "" {
		if err := userRepo.EnsureAgentUser(ctx, cfg.AgentLoginUsername, "Agent"); err != nil {
			log.Error("ensure agent user failed", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}

	authHandler := handlers.NewAuth(log, userRepo, mailer, pwned, handlers.AuthConfig{
		WebBaseURL:          cfg.WebBaseURL,
		OwnerContactEmail:   cfg.OwnerContactEmail,
		MailFrom:            cfg.MailFrom,
		ConsentVersion:      cfg.ConsentVersion,
		DecisionTokenTTL:    cfg.DecisionTokenTTL,
		DecisionTokenSecret: cfg.DecisionTokenSecret,
		SessionTTL:          cfg.SessionTTL,
		CookieSecure:        cfg.CookieSecure,
		AgentUsername:       cfg.AgentLoginUsername,
		AgentSessionTTL:     cfg.AgentSessionTTL,
	})
	// The auth interceptor. Built here, after authHandler exists, so a
	// construction failure exits before anything is served rather than
	// leaving the server running with nothing enforcing the policy.
	//
	// S3 of docs/sprint-auth-interceptor.md: it ships in observe mode,
	// computing the decision and acting on nothing, so its answers can
	// be compared against the handlers' own gates on real traffic.
	// AUTH_INTERCEPTOR_MODE=enforce turns it on, which makes S4 a
	// redeploy rather than a code change.
	// Maps a resolved session to the three questions the auth level
	// turns on. Active and Admin are read here, in the one place that
	// knows what a user record looks like, so internal/authpolicy stays
	// free of the users package.
	//
	// A session that resolves to nothing is an anonymous caller, not an
	// error: Login refuses every non-active status, so a session only
	// exists for an account that was active when it was minted, and the
	// Active check below is about suspension *after* that.
	// It also attaches the account to the context. The lookup has
	// already happened to answer the three questions below, and the
	// handler is about to want the same record; S5 has handlers read it
	// from the context instead of loading it a second time.
	resolveCaller := func(ctx context.Context, header http.Header) (authpolicy.Caller, context.Context, error) {
		u, err := authHandler.LookupSessionUserHeader(ctx, header)
		if err != nil {
			return authpolicy.Caller{}, ctx, err
		}
		if u == nil {
			return authpolicy.Caller{}, ctx, nil
		}
		return authpolicy.Caller{
			Authenticated: true,
			Active:        u.Status == users.StatusActive,
			Admin:         u.Role == users.RoleAdmin,
		}, handlers.WithCaller(ctx, u), nil
	}
	authInterceptor, err := authpolicy.NewInterceptor(authPolicy, resolveCaller, log)
	if err != nil {
		log.Error("auth interceptor init failed, refusing to start",
			slog.String("error", err.Error()))
		os.Exit(1)
	}

	// The audit interceptor. Its actor comes from the context the auth
	// interceptor just populated, which is why it is mounted inside that
	// one; see server.go. The IP hash deliberately reuses the handlers'
	// scheme so audit_log.ip_hash and events.ip_hash are comparable.
	auditWriter := auditSink{repo: userRepo}
	auditInterceptor := auditpolicy.NewInterceptor(
		auditPolicy, auditWriter,
		func(ctx context.Context) (int64, bool) {
			if u := handlers.CallerFromContext(ctx); u != nil {
				return u.ID, true
			}
			return 0, false
		},
		handlers.HashClientIP,
		log,
	)
	log.Info("auth interceptor ready, enforcing the declared level")

	memberHandler := handlers.NewMember(log, authHandler, userRepo)
	contactHandler := handlers.NewContact(
		log, userRepo, authHandler, mailer,
		cfg.MailFrom, cfg.OwnerContactEmail, cfg.WebBaseURL,
	)
	decisionHandler := handlers.NewAdminDecision(
		log, userRepo, mailer, cfg.DecisionTokenSecret,
		cfg.MailFrom, cfg.OwnerContactEmail, cfg.WebBaseURL,
	)
	// Ask Roger corpus ingester. Sidecar-adapted; nil sidecar
	// (e.g. dev without a live sidecar) still lets Admin surface
	// non-corpus routes since IngestCorpusText guards on a nil
	// ingester and returns Unavailable.
	var ingester *ingest.Ingester
	if sc != nil {
		ingester = ingest.NewIngester(
			log, userRepo, ingest.SidecarEmbed{Client: sc}, nil,
		)
	}
	// The clarification loop offers the owner's roles and projects as
	// the choices of a question, with the organisation and years their
	// files state. Those are kept on the document at ingest; this brings
	// documents ingested before that into line at boot, without a
	// reindex and without embedding anything.
	if n, err := ingest.SyncEngagementMeta(ctx, userRepo, handlers.PublicCorpusDirs(cfg.CorpusRoot, "role", "project")); err != nil {
		log.Warn("corpus: role and project front matter not synced", slog.String("error", err.Error()))
	} else if n > 0 {
		log.Info("corpus: role and project front matter synced to the documents", slog.Int("documents", n))
	}
	activityHandler := handlers.NewActivity(log, userRepo, authHandler)
	// Product event stream: one writer shared by the browser beacon
	// handler and the api's own emit points (docs/events/README.md).
	eventWriter := events.New(pool.Pool, log, cfg.EventIPSalt)
	eventsHandler := handlers.NewEvents(log, eventWriter, authHandler)
	// JD scorer reuses the sidecar's embedder. Skipped when the
	// sidecar isn't dialled (rare — dev only) so /jd-upload still
	// stores submissions even without scoring wired.
	var jdScorer *jd.Scorer
	// The hiring framework's rows and settings (FSD §5.15). Built here,
	// outside the reviewer's wiring, because the requirement editor
	// reads and edits rows whether or not a model is reachable.
	hiringRepo := hiring.NewRepo(pool.Pool)
	hiringSettings := hiring.NewSettingsStore(log, userRepo)
	// Ask Roger's answer pipeline, built alongside the JD assessor
	// because they share the gateway, the embedder and the same
	// precondition: a sidecar that can name a real model.
	var chatService *chat.Service
	var qaEmbedder *chat.QAEmbedder
	var warmer *chat.Warmer
	if sc != nil {
		// The Q&A bank's embedding job depends on the *embedding*
		// provider, not the generation one, so it is wired here rather
		// than inside the model check below.
		//
		// This sat inside that check until a live run found it, and the
		// bug was worse than a misplaced line. The bank is what answers
		// when generation is unavailable (FR-CHAT-17), so tying its
		// embeddings to generation meant the degrade path went dark
		// exactly when it was needed: no model, therefore no embedding,
		// therefore no bank, therefore no answer at all.
		qaEmbedder = &chat.QAEmbedder{
			Embed: ingest.SidecarEmbed{Client: sc},
			Store: userRepo,
			Log:   log,
		}

		// The requirement-judgment assessor only makes sense with a
		// real LLM behind the sidecar. The stub provider produces
		// schema-valid but meaningless output, so on stub the retrieval
		// pre-score stays the gate unless LLM_ALLOW_STUB is set (CI and
		// end-to-end exercises of the pipeline).
		var assessor *jd.Assessor
		var writer *jd.ResumeWriter
		// Ask the sidecar what model is behind it, retrying, because this
		// answer decides whether the reviewer exists for the whole life
		// of the process.
		//
		// On 2026-09-25 the box rebooted, the api started before postgres
		// was accepting connections, crashed on migrate, restarted, and
		// on that restart the sidecar was not ready either. The probe
		// returned nothing, the assessor was never built, and the
		// pipeline quietly fell back to scoring on retrieval similarity.
		// It then scored eight golden postings in three seconds with no
		// verdicts behind any of them, and the numbers looked ordinary.
		// One INFO line at boot was the only evidence.
		// The probe now requires LlmReady, not merely a provider name.
		// Those used to be the same thing: the sidecar reported the model
		// it was configured for, so stopping Ollama entirely did not
		// change the answer and the api started, announced the assessor
		// enabled, and failed every call later at request time, one
		// posting at a time. LlmReady is answered by asking Ollama for
		// its tag list, which distinguishes a server that is down, a
		// model never pulled, and a model deleted.
		provider, llmDetail := "", ""
		for attempt := 0; attempt < 10; attempt++ {
			h, err := sc.Health(ctx)
			if err == nil {
				llmDetail = h.LlmDetail
				if h.LlmReady && h.LlmProvider != "" {
					provider = h.LlmProvider
					break
				}
			}
			if attempt == 0 {
				log.Info("waiting for the sidecar to report a usable model")
			}
			time.Sleep(3 * time.Second)
		}
		if provider != "" && (cfg.LLMAllowStub || !strings.HasPrefix(provider, "stub")) {
			gateway := llm.SidecarLLM{Client: sc}
			// Ask Roger shares the gateway and the embedder with the JD
			// reviewer, and is gated on the same check: a sidecar that
			// cannot name a model cannot ground an answer either, and an
			// assistant that answers from model knowledge alone is the
			// one thing FR-CHAT-03 forbids.
			// One Facts for both the answer path and the warmer, so the
			// bytes they produce cannot drift. If they did, the warm
			// call would cache a prefix no real request matches and
			// every answer would quietly pay the full prompt
			// evaluation again.
			facts := &chat.Facts{Source: userRepo, Log: log}
			chatService = &chat.Service{
				Embed:  ingest.SidecarEmbed{Client: sc},
				Model:  gateway,
				Store:  userRepo,
				Log:    log,
				NumCtx: cfg.LLMNumCtx,
				Facts:  facts,
			}
			warmer = &chat.Warmer{Model: gateway, Facts: facts, Busy: userRepo, Log: log}
			assessor = jd.NewAssessor(log, userRepo, ingest.SidecarEmbed{Client: sc}, gateway, cfg.LLMMonthlyCallCap, cfg.LLMNumCtx)
			writer = jd.NewResumeWriter(log, userRepo, gateway, cfg.LLMMonthlyCallCap,
				llm.SidecarRenderer{Client: sc}, cfg.ResumePDFOwnerPassword, cfg.LLMNumCtx)
			log.Info("jd assessor + résumé writer enabled",
				slog.String("llm_provider", provider),
				slog.Int("num_ctx", cfg.LLMNumCtx),
				slog.Bool("pdf", cfg.ResumePDFOwnerPassword != ""))
		} else {
			// A sidecar that cannot name a model means the reviewer is
			// not available, and the reviewer is the product. Scoring on
			// retrieval similarity alone produces a number between 0 and
			// 1 that looks exactly like a real score and is not one: no
			// requirements, no verdicts, no evidence. Publishing that to
			// a hiring manager, or recording it in the golden set, is
			// worse than refusing to score at all.
			//
			// So the scorer is left nil. Submissions stay at RECEIVED for
			// triage and an evaluation refuses to start, both of which
			// say plainly that nothing happened.
			log.Error("jd assessor unavailable: the sidecar reported no usable model after retrying, so nothing will be scored",
				slog.String("llm_provider", provider),
				slog.String("reason", llmDetail))
		}
		if assessor == nil {
			// Nothing below this point is safe or meaningful without a
			// scorer: the setters take a pointer receiver and the run
			// record has no host to name.
			log.Error("jd pipeline not wired; submissions will stay at received and evaluations will refuse to start")
		} else {
			jdScorer = jd.NewScorer(log, userRepo, ingest.SidecarEmbed{Client: sc}, assessor, writer, jd.NewBandsStore(log, userRepo, jd.DefaultBands(cfg.JDMatchThreshold)), cfg.JDPipelineTimeout)
			jdScorer.SetNotifier(jd.NewOwnerMailer(mailer, userRepo, cfg.MailFrom, cfg.OwnerContactEmail, cfg.WebBaseURL, log))
			// Every run is written as framework rows
			// (docs/framework-research/14 §4), beside the jsonb that
			// stays authoritative until the hand-over. Since Phase 0
			// step 5 the requirement rows are written before judging, so
			// the judge is shown the row, as extracted or as edited.
			jdScorer.SetHiring(hiring.NewWriter(log, hiringRepo))
			// Formula v4 counts a preferred requirement at a fraction of
			// its weight, a setting the console edits (FR-HF-23).
			assessor.SetSettings(hiringSettings)
			// Phase 0 step 4: the judge's allowed codes are rendered from
			// the vocabulary registry, so a registry change is a new prompt
			// fingerprint and not a deploy (14 §5); since step 5 the
			// extractor's requirement types are too. The compiled-in
			// vocabulary stands in when the registry cannot be read.
			if reg, err := hiringRepo.LoadVocab(context.Background()); err != nil {
				log.Warn("hiring vocabulary unavailable; the judge and the extractor use the compiled-in vocabulary", slog.String("error", err.Error()))
			} else {
				assessor.SetVocab(hiring.VocabFromRegistry(reg))
				log.Info("judge rendered from the vocabulary registry", slog.String("fingerprint", assessor.JudgePrompt().Fingerprint()))
				log.Info("extractor rendered from the vocabulary registry", slog.String("fingerprint", assessor.ExtractorPrompt().Fingerprint()))
			}
			// Recorded on every run so a change in latency or in verdicts can
			// be attributed to the machine rather than guessed at. One host
			// today; the provider string is what distinguishes them.
			jdScorer.SetHost(provider)
		}
	}
	if n, err := userRepo.FailStrandedJd(ctx); err != nil {
		log.Warn("jd: stranded-run reconciliation failed", slog.String("error", err.Error()))
	} else if n > 0 {
		log.Info("jd: stranded runs marked failed after restart", slog.Int64("count", n))
	}
	// The run records need the same treatment: a row left at `running`
	// after a restart would otherwise claim work is still in flight.
	if n, err := userRepo.FailStrandedRuns(ctx); err != nil {
		log.Warn("jd: stranded run records not reconciled", slog.String("error", err.Error()))
	} else if n > 0 {
		log.Info("jd: stranded run records closed after restart", slog.Int64("count", n))
	}
	// And the evaluations above them. Stopping a run means restarting
	// the api, so this path is how most interrupted evaluations end;
	// without it the row keeps the zeros it was created with and the
	// postings that did score are lost from the summary.
	if n, err := userRepo.FailStrandedEvalRuns(ctx); err != nil {
		log.Warn("eval: stranded evaluations not reconciled", slog.String("error", err.Error()))
	} else if n > 0 {
		log.Info("eval: stranded evaluations closed after restart", slog.Int64("count", n))
	}
	// Booking against the owner's own calendar. The provider is the stub
	// until his OAuth client is configured; the handler reports that as
	// "not switched on yet" rather than an empty calendar.
	schedSettings := scheduling.NewSettingsStore(log, userRepo, scheduling.DefaultSettings())
	// The sealing key protects the stored refresh token. Booting without
	// one is allowed so the site still runs; the connect flow refuses,
	// because writing the token in plaintext is not an option offered.
	sealKey, err := secrets.ParseKey(cfg.SecretsKey)
	if err != nil {
		log.Error("SECRETS_KEY is not usable", slog.String("error", err.Error()))
		os.Exit(1)
	}
	sealer, err := secrets.New(sealKey)
	if err != nil {
		log.Error("secrets init failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	if !sealer.Enabled() {
		log.Warn("SECRETS_KEY not set — the meeting scheduler cannot connect a calendar")
	}
	// Resolves the live calendar from the stored connection on each use,
	// so connecting or disconnecting takes effect without a restart.
	calProvider := scheduling.NewProvider(log, userRepo, sealer, cfg.GoogleClientID, cfg.GoogleClientSecret)
	if !calProvider.Configured() {
		log.Warn("Google client credentials not set — booking stays switched off")
	}
	// The decision test. Public: its participants are recruited
	// volunteers rather than members.
	decisionTestHandler := handlers.NewDecisionTest(log, userRepo, authHandler)
	// Off in production, so a database that never received the real
	// item bank refuses to start a run rather than serving placeholders.
	decisionTestHandler.SetAllowFixtureBank(cfg.DTAllowFixtureBank)
	// Result emails to participants who asked for them. The audited
	// mailer, so a send lands in notification_deliveries like every
	// other transactional message.
	decisionTestHandler.SetMailer(mailer, cfg.MailFrom, cfg.WebBaseURL)
	// The results report. One service for the finish handler, the sweep
	// and the admin console, so they share its lock. The sidecar draws
	// the PDFs; without one, results still go out by email alone.
	dtReports := handlers.NewDTReports(log, userRepo, sc)
	dtReports.SetMailer(mailer, cfg.MailFrom, cfg.WebBaseURL)
	decisionTestHandler.SetReports(dtReports)

	meetingsHandler := handlers.NewMeetings(log, userRepo, authHandler, schedSettings, calProvider, cfg.OwnerContactEmail)

	// Ask Roger. A nil chatService leaves SendMessage refusing with
	// Unavailable while the conversation list, history and deletion all
	// still work, which is the right shape: a member can still read and
	// remove what they asked before, and nothing pretends to answer.
	chatHandler := handlers.NewChat(log, userRepo, authHandler, chatService)
	if chatService == nil {
		log.Warn("Ask Roger has no model — questions will be refused, history still works")
	}

	jdLimits := jd.NewLimitStore(log, userRepo, cfg.JDDailyLimit)
	jdHandler := handlers.NewJd(log, userRepo, authHandler, jdScorer, cfg.JDPipelineTimeout, jdLimits)
	// The result names the run whose match record the viewer reads
	// (FR-HF-17); the record itself is HiringService's.
	jdHandler.SetHiring(hiringRepo)
	// Admin comes after the JD scorer so RescoreJd can reuse it.
	adminHandler := handlers.NewAdmin(
		log, userRepo, authHandler, decisionHandler, pool, readonlyPool, ingester,
		handlers.CorpusRoots{Public: cfg.CorpusRoot, Private: cfg.CorpusPrivateRoot},
		jdScorer, cfg.JDPipelineTimeout,
	)
	adminHandler.SetAgentAccess(cfg.AgentLoginUsername)
	adminHandler.SetDTReports(dtReports)

	// Server-side emit points share the one writer.
	authHandler.SetTurnstile(bots)
	contactHandler.SetTurnstile(bots)
	decisionTestHandler.SetTurnstile(bots)

	authHandler.SetEvents(eventWriter)
	decisionHandler.SetEvents(eventWriter)
	contactHandler.SetEvents(eventWriter)
	jdHandler.SetEvents(eventWriter)
	adminHandler.SetEvents(eventWriter)
	chatHandler.SetEvents(eventWriter)
	meetingsHandler.SetEvents(eventWriter)
	decisionTestHandler.SetEvents(eventWriter)

	// The employer-side pilot (FSD §5.16). The instrument, the record and
	// the workflow are embedded data validated here, so a broken edit
	// stops the server rather than a participant; the current instrument
	// version is copied into pilot_instruments at boot.
	pilotHandler, err := handlers.NewPilot(log, userRepo)
	if err != nil {
		log.Error("pilot data invalid", slog.String("error", err.Error()))
		os.Exit(1)
	}
	if err := pilotHandler.EnsureInstrument(ctx); err != nil {
		log.Error("pilot instrument record failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	pilotHandler.SetEvents(eventWriter)
	// The PM workflow review (docs/fsd-pm-workflow.md). Public survey,
	// admin curation; the instrument is Go data in internal/pmworkflow.
	pmWorkflowHandler := handlers.NewPmWorkflow(log, userRepo)
	pmWorkflowHandler.SetTurnstile(bots)
	pmWorkflowHandler.SetEvents(eventWriter)
	pmWorkflowHandler.SetCollectContact(cfg.PMWCollectContact)
	// The requirement editor (FSD §5.15, Phase 0 step 5). The scorer is
	// nil without a model, and a release then releases without a run.
	hiringHandler := handlers.NewHiring(log, userRepo, hiringRepo, hiringSettings, jdScorer)
	if jdScorer != nil {
		hiringHandler.SetBands(jdScorer.BandsStore())
		hiringHandler.SetReviewResumes(jdScorer)
		hiringHandler.SetClarifications(jdScorer)
	}
	// A résumé after review is written by a goroutine of this process.
	// One still marked as being written was cut off by the restart that
	// brought this process up; close it so it can be asked for again.
	if n, err := hiringRepo.FailInterruptedReviewResumes(context.Background()); err != nil {
		log.Warn("hiring: could not close interrupted review résumés", slog.String("error", err.Error()))
	} else if n > 0 {
		log.Info("hiring: review résumés interrupted by the restart were closed", slog.Int64("count", n))
	}
	hiringHandler.SetEvents(eventWriter)
	// The console edits the same store the JD handler enforces, so a
	// change there takes effect on the next submission.
	adminHandler.SetJdLimits(jdLimits)
	// The owner hears when someone books. Installed here rather than in
	// NewMeetings because the mailer is wrapped in the audit sink after
	// the repository exists.
	meetingsHandler.SetOwnerNotice(mailer, cfg.MailFrom, cfg.OwnerContactEmail, cfg.WebBaseURL)
	// The console edits the same settings the booking flow reads, and is
	// told whether a calendar is connected behind them, so it cannot
	// show a full week of windows that nobody can book.
	adminHandler.SetScheduler(schedSettings, calProvider)
	adminHandler.SetCalendarConnect(calProvider, cfg.GoogleClientID, cfg.GoogleClientSecret,
		sealer, cfg.DecisionTokenSecret, cfg.WebBaseURL)
	// The golden-set evaluator needs a member to own its submissions;
	// the admin bootstrapped at boot is the one person here. Without a
	// scorer there is nothing to evaluate, so it stays nil in dev
	// without a sidecar and RunJob says so rather than panicking.
	if jdScorer != nil {
		if owner, oErr := userRepo.GetByEmail(ctx, cfg.AdminEmail); oErr == nil && owner != nil {
			adminHandler.SetEvaluator(jd.NewEvaluator(log, userRepo, jdScorer, owner.ID))
		} else {
			log.Warn("eval: no admin user found, golden-set evaluation disabled")
		}
	}
	if jdScorer != nil {
		jdScorer.SetEvents(eventWriter)
	}

	srv := server.New(cfg, log, server.Deps{
		AuthPolicy:       authPolicy,
		AuthInterceptor:  authInterceptor,
		AuditInterceptor: auditInterceptor,
		Sidecar:          sc,
		DB:               pool,
		Auth:             authHandler,
		Member:           memberHandler,
		Contact:          contactHandler,
		Decision:         decisionHandler,
		Admin:            adminHandler,
		Activity:         activityHandler,
		Jd:               jdHandler,
		Meetings:         meetingsHandler,
		Chat:             chatHandler,
		Events:           eventsHandler,
		DecisionTest:     decisionTestHandler,
		Pilot:            pilotHandler,
		PmWorkflow:       pmWorkflowHandler,
		Hiring:           hiringHandler,
		// The public "how it works" page reads the same views the gate does.
		Users: userRepo,
	})

	// Expiry + auto-decline jobs run in-process; interval configurable so
	// tests can drive them quickly.
	expiry := handlers.NewExpiryJobs(log, userRepo, mailer, cfg.MailFrom, cfg.OwnerContactEmail)
	autoDecline := handlers.NewAutoDeclineJobs(log, userRepo, decisionHandler, cfg.PendingApprovalTTL)
	// The probe is the provider's own Healthy call, which goes through
	// the wrapper that records connection health, so a run both tests
	// the credential and keeps it from ageing into Google's six-month
	// inactivity expiry.
	calendarHealth := handlers.NewCalendarHealthJob(
		log, userRepo, mailer, cfg.MailFrom, cfg.OwnerContactEmail, cfg.WebBaseURL,
		calProvider.Healthy)
	expiry.SetEvents(eventWriter)
	autoDecline.SetEvents(eventWriter)
	sched := scheduler.New(log,
		scheduler.Job{Name: "expiry-warn", Interval: cfg.ExpirySchedulerInterval, Run: expiry.WarnJob},
		scheduler.Job{Name: "expiry-cut", Interval: cfg.ExpirySchedulerInterval, Run: expiry.ExpireJob},
		scheduler.Job{Name: "auto-decline", Interval: cfg.ExpirySchedulerInterval, Run: autoDecline.Run},
		// Reconnect reminder for the Google credential. Six hours, not
		// weekly: a fixed weekly nudge drifts out of phase with a
		// seven-day token, so it lands early one week and late the
		// next. This checks the connection's real age and sends once,
		// about two days out. The marker is a row in app_settings keyed
		// on the connection's updated_at, so a reconnect re-arms it and
		// a restart does not resend.
		scheduler.Job{Name: "calendar-health", Interval: 6 * time.Hour, Run: calendarHealth.Run},
		// Identity retention on the event stream: blank user, session,
		// anon id and address hash on rows older than the window.
		// Fills in Q&A phrasing vectors. Five minutes because the only
		// thing waiting on it is an entry the owner just wrote or
		// re-worded, and an entry that cannot be matched for an hour
		// looks like the bank is broken.
		// Keeps the persona prompt and the career facts sheet in
		// Ollama's KV cache. Measured on the box: that prefix costs
		// 82.5 s to evaluate cold and 0.8 s warm, so this is the
		// difference between an eight second answer and a ninety
		// second one. A tick that finds the cache intact costs half a
		// second, so the loop is nearly free; it pays the full price
		// only after something evicted it, which on this box means a
		// JD evaluation was running.
		//
		// Every minute, not every four. A tick that finds the cache
		// intact costs 0.2 s, measured on the box, so the loop is
		// cheap and the interval is really a bound on how long a
		// visitor can arrive to a cold cache after something evicted
		// it. One minute instead of four is worth 0.2 s of CPU a
		// minute. The warmer stands aside while a JD run holds the
		// slot, so the shorter interval cannot turn into a fight.
		scheduler.Job{Name: "prompt-warm", Interval: time.Minute, Run: func(ctx context.Context) error {
			if warmer == nil {
				return nil
			}
			return warmer.Run(ctx)
		}},
		scheduler.Job{Name: "qa-embed", Interval: 5 * time.Minute, Run: func(ctx context.Context) error {
			if qaEmbedder == nil {
				return nil
			}
			return qaEmbedder.Run(ctx)
		}},
		// The clarification loop's clock (FSD FR-HF-22): a held review
		// waits for the candidate at most its time limit, and the
		// candidate is reminded a day before. Five minutes, because the
		// limit is counted in days and a recruiter who has waited three
		// of them does not notice five minutes more.
		scheduler.Job{Name: "clarification-sweep", Interval: 5 * time.Minute, Run: func(ctx context.Context) error {
			if jdScorer != nil {
				jdScorer.SweepClarifications(ctx)
			}
			return nil
		}},
		// The decision test's results reports (FSD FR-DT-22). A run that
		// finished without making its own second call, a build that
		// failed while the renderer was restarting, and every run from
		// before reports existed all arrive here. Every minute, because
		// the thing waiting on it is a participant who has just given
		// fifteen minutes and was told an email would follow.
		scheduler.Job{Name: "decision-test-reports", Interval: time.Minute, Run: dtReports.Sweep},
		scheduler.Job{Name: "events-anonymize", Interval: 24 * time.Hour, Run: func(ctx context.Context) error {
			n, err := eventWriter.AnonymizeOlderThan(ctx, cfg.EventIdentityRetention)
			if err != nil {
				return err
			}
			if n > 0 {
				log.Info("events: identity blanked on old rows", slog.Int64("rows", n))
			}
			return nil
		}},
	)
	sched.Start(ctx)
	defer sched.Stop()
	// A run that closes a questionnaire is a goroutine of this process,
	// so a restart in the middle of one leaves the request answered or
	// expired with no run behind it. Start those again.
	if jdScorer != nil {
		go jdScorer.ResumeClarifications(context.WithoutCancel(ctx))
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start() }()

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received")
	case err := <-errCh:
		if err != nil {
			log.Error("server exited with error", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}

	if err := srv.Shutdown(context.Background()); err != nil {
		log.Error("shutdown failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	log.Info("shutdown complete")
}

// auditSink adapts the user repository to auditpolicy.Writer. The two
// packages are kept apart on purpose: auditpolicy knows about Connect
// and nothing about SQL, the repository knows about SQL and nothing
// about Connect, and this is the one place that knows both.
type auditSink struct{ repo *users.Repo }

func (a auditSink) WriteAudit(ctx context.Context, e auditpolicy.Entry) error {
	return a.repo.WriteAuditEntry(ctx, users.AuditEntry{
		ActorUserID: e.ActorUserID,
		Action:      e.Action,
		TargetType:  e.TargetType,
		TargetID:    e.TargetID,
		Payload:     e.Payload,
		IPHash:      e.IPHash,
	})
}

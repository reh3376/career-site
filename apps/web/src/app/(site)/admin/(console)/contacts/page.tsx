import type { Metadata } from "next";
import Link from "next/link";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

import { ResolveButton } from "./resolve-button";

export const metadata: Metadata = { title: "Admin · Contact messages" };
export const dynamic = "force-dynamic";

// Shape mirrors the SupportMessage proto, snake_case as it arrives
// from the ConnectRPC JSON response, hand-rolled here rather than
// hooking the buf-generated client because the admin console is
// server-rendered and each page fetches with the caller's session
// cookie via callApi.
type SupportMessage = {
  id: string;
  ticketId?: string;
  category: string;
  status: string;
  subject: string;
  body: string;
  senderName?: string;
  senderEmail?: string;
  userId?: string;
  createdAt?: string;
  updatedAt?: string;
  resolvedAt?: string;
  hiringRole?: string;
  hiringJdUrl?: string;
  hiringTargetStart?: string;
  dtSessionPublicId?: string;
  pmwRespondentId?: string;
};

type ListResp = {
  messages?: SupportMessage[];
  page?: { totalCount?: number };
  openCount?: number;
  resolvedCount?: number;
};

type FetchResult =
  | { ok: true; data: ListResp }
  | { ok: false; status: number; message: string };

async function fetchMessages(
  status?: "SUPPORT_STATUS_OPEN" | "SUPPORT_STATUS_RESOLVED",
  category?: string,
): Promise<FetchResult> {
  const cookie = await getSessionCookie();
  if (!cookie) return { ok: false, status: 401, message: "Not signed in" };
  const resp = await callApi({
    path: "/api/career.v1.AdminService/ListContactMessages",
    body: {
      status,
      category,
      page: { pageSize: 50 },
    },
    cookie,
  });
  if (!resp.ok) {
    let message = `HTTP ${resp.status}`;
    try {
      const j = (await resp.json()) as { message?: string };
      if (j.message) message = j.message;
    } catch {
      /* keep default */
    }
    return { ok: false, status: resp.status, message };
  }
  return { ok: true, data: (await resp.json()) as ListResp };
}

const CATEGORY_LABEL: Record<string, string> = {
  SUPPORT_CATEGORY_GENERAL_QUESTION: "General question",
  SUPPORT_CATEGORY_HIRING_INQUIRY: "Hiring inquiry",
  SUPPORT_CATEGORY_BUG_REPORT: "Bug report",
  SUPPORT_CATEGORY_FEATURE_REQUEST: "Feature request",
  SUPPORT_CATEGORY_CONTRIBUTOR_ACCESS: "Contributor access",
  SUPPORT_CATEGORY_PRESS_INQUIRY: "Press / interview",
  SUPPORT_CATEGORY_OTHER: "Other",
  SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK: "Decision test feedback",
  SUPPORT_CATEGORY_PM_WORKFLOW: "PM workflow review",
};

export default async function AdminContactsPage({
  searchParams,
}: {
  searchParams: Promise<{ status?: string; category?: string }>;
}) {
  const params = await searchParams;
  // The decision-test view shows every note from a participant,
  // answered or not, because the question it answers is "what did
  // people say about the test", not "what is still in my inbox".
  const feedbackOnly = params.category === "decision-test";
  const filter = feedbackOnly
    ? undefined
    : params.status === "resolved"
      ? "SUPPORT_STATUS_RESOLVED"
      : params.status === "all"
        ? undefined
        : "SUPPORT_STATUS_OPEN";
  const view = feedbackOnly
    ? "decision-test"
    : params.status === "resolved"
      ? "resolved"
      : params.status === "all"
        ? "all"
        : "open";

  const result = await fetchMessages(
    filter,
    feedbackOnly ? "SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK" : undefined,
  );

  if (!result.ok) {
    return (
      <>
        <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-signal">
          admin surface
        </p>
        <h1
          className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
          style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
        >
          Contact messages.
        </h1>
        <p className="mt-6 max-w-lg border-l-2 border-signal bg-signal-soft/50 px-4 py-3 text-sm text-ink">
          Couldn&rsquo;t load messages, {result.message}.
        </p>
      </>
    );
  }

  const { messages = [], openCount = 0, resolvedCount = 0 } = result.data;
  const total = openCount + resolvedCount;

  return (
    <>
      <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-accent">
        admin surface
      </p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        Contact messages.
      </h1>

      <dl className="mt-8 grid gap-3 border-y border-line py-4 font-mono text-sm text-ink-2 sm:grid-cols-3">
        <div className="flex items-baseline gap-3">
          <dt className="text-ink-3">open</dt>
          <dd className="m-0 tabular text-ink text-2xl">{openCount}</dd>
        </div>
        <div className="flex items-baseline gap-3">
          <dt className="text-ink-3">resolved</dt>
          <dd className="m-0 tabular text-ink text-2xl">{resolvedCount}</dd>
        </div>
        <div className="flex items-baseline gap-3">
          <dt className="text-ink-3">total</dt>
          <dd className="m-0 tabular text-ink text-2xl">{total}</dd>
        </div>
      </dl>

      <nav
        aria-label="Filter"
        className="mt-6 flex items-center gap-3 font-mono text-[11px] uppercase tracking-[0.14em]"
      >
        <FilterTab href="/admin/contacts" active={view === "open"}>
          Open
        </FilterTab>
        <FilterTab
          href="/admin/contacts?status=resolved"
          active={view === "resolved"}
        >
          Resolved
        </FilterTab>
        <FilterTab href="/admin/contacts?status=all" active={view === "all"}>
          All
        </FilterTab>
        {/* Its own tab rather than a line in the general inbox: this is
            research material, read in a batch while looking at the
            runs, not correspondence to work through and clear. */}
        <FilterTab
          href="/admin/contacts?category=decision-test"
          active={view === "decision-test"}
        >
          Decision test
        </FilterTab>
      </nav>

      {messages.length === 0 ? (
        <p className="mt-10 text-sm text-ink-3">
          Nothing to show in this view.
        </p>
      ) : (
        <ul className="mt-8 divide-y divide-line border-y border-line">
          {messages.map((m) => (
            <MessageRow key={m.id} m={m} />
          ))}
        </ul>
      )}
    </>
  );
}

function FilterTab({
  href,
  active,
  children,
}: {
  href: string;
  active: boolean;
  children: React.ReactNode;
}) {
  return (
    <a
      href={href}
      className={
        "border px-3 py-1.5 no-underline transition-colors " +
        (active
          ? "border-accent bg-accent text-white"
          : "border-line-strong text-ink-2 hover:border-accent hover:text-accent")
      }
    >
      {children}
    </a>
  );
}

function MessageRow({ m }: { m: SupportMessage }) {
  const createdIso = m.createdAt;
  const created = createdIso ? new Date(createdIso) : null;
  const when = created ? formatWhen(created) : "-";
  const resolved = m.status === "SUPPORT_STATUS_RESOLVED";
  const ticket = m.ticketId ?? "";
  const senderName = m.senderName ?? "";
  const senderEmail = m.senderEmail ?? "";
  const hiringRole = m.hiringRole ?? "";
  const hiringUrl = m.hiringJdUrl ?? "";
  const hiringStart = m.hiringTargetStart ?? "";
  const isHiring = m.category === "SUPPORT_CATEGORY_HIRING_INQUIRY";
  // Written from the decision test's thanks page. The run id is only
  // ever set when the server confirmed it named a run that finished,
  // so its presence is evidence, not a claim by the sender.
  const dtRun = m.dtSessionPublicId ?? "";
  const isFeedback = m.category === "SUPPORT_CATEGORY_DECISION_TEST_FEEDBACK";
  // Written from the PM workflow review's own contact page. A removal
  // request names the response; the link opens it, where the withdraw
  // button is. The id is checked for shape only, so a response already
  // withdrawn opens as not found, which is itself the answer.
  const pmwResponse = m.pmwRespondentId ?? "";
  const isSurvey = m.category === "SUPPORT_CATEGORY_PM_WORKFLOW";
  return (
    <li className="py-5">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1 font-mono text-[11px] uppercase tracking-[0.14em] text-ink-3">
        <span className="text-ink">{ticket}</span>
        <span className={isHiring || isFeedback || isSurvey ? "text-accent" : ""}>
          {CATEGORY_LABEL[m.category] ?? m.category}
        </span>
        <span>{when}</span>
        {resolved ? (
          <span className="text-success">· resolved</span>
        ) : (
          <span className="text-signal">· open</span>
        )}
      </div>
      <p
        className="font-display mt-2 text-lg leading-snug text-ink"
        style={{ fontVariationSettings: '"opsz" 40, "SOFT" 50' }}
      >
        {m.subject}
      </p>
      <p className="mt-1 text-sm text-ink-2">
        {senderEmail ? (
          <>
            <span className="text-ink">{senderName}</span>{" "}
            <a
              href={`mailto:${senderEmail}?subject=Re%3A%20${encodeURIComponent(
                m.subject,
              )}%20%5B${ticket}%5D`}
              className="text-accent underline decoration-accent/40 decoration-1 underline-offset-4 hover:decoration-accent"
            >
              &lt;{senderEmail}&gt;
            </a>
          </>
        ) : (
          /* Decision-test feedback may be unsigned by design: the test
             tells participants the measurement does not need their
             name. Saying so beats rendering an empty mailto link that
             looks like a bug and goes nowhere. */
          <span className="text-ink-3">
            {senderName || "No name or address given, so no reply is possible"}
          </span>
        )}
      </p>
      {isHiring && (hiringRole || hiringUrl || hiringStart) ? (
        <dl className="mt-3 grid gap-1 border-l-2 border-accent bg-accent-soft/30 py-2 pl-3 pr-2 font-mono text-[11px] text-ink-2 sm:grid-cols-[7rem_1fr]">
          {hiringRole ? (
            <>
              <dt className="uppercase tracking-[0.14em] text-ink-3">role</dt>
              <dd className="m-0 text-ink">{hiringRole}</dd>
            </>
          ) : null}
          {hiringStart ? (
            <>
              <dt className="uppercase tracking-[0.14em] text-ink-3">
                target start
              </dt>
              <dd className="m-0 text-ink">{hiringStart}</dd>
            </>
          ) : null}
          {hiringUrl ? (
            <>
              <dt className="uppercase tracking-[0.14em] text-ink-3">jd</dt>
              <dd className="m-0">
                <a
                  href={hiringUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-accent underline decoration-accent/40 decoration-1 underline-offset-4 hover:decoration-accent"
                >
                  {hiringUrl}
                </a>
              </dd>
            </>
          ) : null}
        </dl>
      ) : null}
      {dtRun ? (
        <p className="mt-3 border-l-2 border-accent bg-accent-soft/30 py-2 pl-3 pr-2 font-mono text-[11px] text-ink-2">
          <span className="uppercase tracking-[0.14em] text-ink-3">
            finished run
          </span>{" "}
          <Link
            href={`/admin/decision-test/${dtRun}`}
            className="text-accent underline decoration-accent/40 decoration-1 underline-offset-4 hover:decoration-accent"
          >
            {dtRun}
          </Link>
        </p>
      ) : null}
      {pmwResponse ? (
        <p className="mt-3 border-l-2 border-accent bg-accent-soft/30 py-2 pl-3 pr-2 font-mono text-[11px] text-ink-2">
          <span className="uppercase tracking-[0.14em] text-ink-3">
            survey response
          </span>{" "}
          <Link
            href={`/admin/pm-workflow/${pmwResponse}`}
            className="text-accent underline decoration-accent/40 decoration-1 underline-offset-4 hover:decoration-accent"
          >
            {pmwResponse}
          </Link>
        </p>
      ) : null}
      <p className="mt-3 whitespace-pre-wrap text-sm leading-relaxed text-ink-2">
        {m.body}
      </p>
      <div className="mt-4">
        <ResolveButton
          id={m.id}
          currentlyResolved={resolved}
          ticketId={ticket}
        />
      </div>
    </li>
  );
}

function formatWhen(d: Date): string {
  const days = Math.max(0, Math.round((Date.now() - d.getTime()) / 86_400_000));
  if (days < 1) return "today";
  if (days === 1) return "1d ago";
  if (days < 7) return `${days}d ago`;
  if (days < 30) return `${Math.round(days / 7)}w ago`;
  return `${Math.round(days / 30)}mo ago`;
}

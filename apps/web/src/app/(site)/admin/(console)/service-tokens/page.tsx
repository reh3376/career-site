import type { Metadata } from "next";
import Link from "next/link";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";
import { SITE_ORIGIN } from "@/lib/site";

import { revokeServiceTokenAction } from "./actions";
import { CreatePanel } from "./create-panel";

export const metadata: Metadata = { title: "Admin · Service tokens" };
export const dynamic = "force-dynamic";

// Mirrors ServiceToken in wire form (camelCase from the ConnectRPC JSON
// codec).
type Token = {
  id: string;
  name?: string;
  scopes?: string[];
  state?: string;
  createdAt?: string;
  createdBy?: string;
  createReason?: string;
  expiresAt?: string;
  lastUsedAt?: string;
  useCount?: number;
  revokedAt?: string;
  revokedBy?: string;
  revokeReason?: string;
  daysToExpiry?: number;
};

type ListResp = { tokens?: Token[]; apiEnabled?: boolean };

type UsageEntry = {
  id?: string;
  action?: string;
  targetId?: string;
  payloadJson?: string;
  outcome?: string;
  occurredAt?: string;
};

type UsageResp = { token?: Token; entries?: UsageEntry[] };

type Fetched<T> = { ok: true; data: T } | { ok: false; message: string };

async function post<T>(path: string, body: unknown): Promise<Fetched<T>> {
  const cookie = await getSessionCookie();
  if (!cookie) return { ok: false, message: "Not signed in" };
  const resp = await callApi({ path, body, cookie });
  if (!resp.ok) {
    let message = `HTTP ${resp.status}`;
    try {
      const j = (await resp.json()) as { message?: string };
      if (j.message) message = j.message;
    } catch {
      /* keep default */
    }
    return { ok: false, message };
  }
  return { ok: true, data: (await resp.json()) as T };
}

const STATE_TONE: Record<string, string> = {
  live: "text-success",
  expired: "text-ink-3",
  revoked: "text-signal",
};

const SCOPE_LABEL: Record<string, string> = {
  "pmw.read.curated": "curated",
  "pmw.read.usable": "usable",
  "pmw.read.test": "test runs",
  "pmw.read.company": "company names",
  "pmw.read.aggregate": "summaries only",
};

// A live token this close to its end is called out, so its holder can
// be handed a new one before the old stops.
const EXPIRY_WARNING_DAYS = 14;

export default async function AdminServiceTokensPage({
  searchParams,
}: {
  searchParams: Promise<{ usage?: string }>;
}) {
  const params = await searchParams;
  const usageId = /^[a-z2-7]{12}$/.test(params.usage ?? "") ? (params.usage as string) : "";

  const result = await post<ListResp>("/api/career.v1.AdminService/ListServiceTokens", {});
  if (!result.ok) {
    return (
      <>
        <Header />
        <p className="mt-6 max-w-lg border-l-2 border-signal bg-signal-soft/50 px-4 py-3 text-sm text-ink">
          Couldn&rsquo;t load the tokens, {result.message}.
        </p>
      </>
    );
  }
  const usage = usageId
    ? await post<UsageResp>("/api/career.v1.AdminService/GetServiceTokenUsage", { tokenId: usageId })
    : null;

  const tokens = result.data.tokens ?? [];
  const apiEnabled = result.data.apiEnabled ?? false;
  const live = tokens.filter((t) => t.state === "live");
  const expiring = live.filter((t) => (t.daysToExpiry ?? 0) <= EXPIRY_WARNING_DAYS);

  // More than two live tokens under one name usually means old ones
  // were replaced and never revoked.
  const perName = new Map<string, number>();
  for (const t of live) perName.set(t.name ?? "", (perName.get(t.name ?? "") ?? 0) + 1);
  const crowded = [...perName.entries()].filter(([, n]) => n > 2).map(([name]) => name);

  return (
    <>
      <Header />

      <p className="mt-6 max-w-2xl text-sm leading-relaxed text-ink-3">
        A service token lets a program read the PM workflow review&rsquo;s
        data through the data API: the six datasets, the questions as they
        were asked, and the ids that have been removed. It reads and
        nothing else, it opens no other part of the site, and it never
        sees a follow-up email, a note of yours, or an excluded response.
        Every call a token makes is recorded. The endpoints, with examples
        and a test plan, are in{" "}
        <code className="font-mono text-ink">docs/pm-data-api.md</code>.
      </p>

      {!apiEnabled ? (
        <p
          role="alert"
          data-testid="api-off"
          className="mt-6 max-w-2xl border-l-2 border-signal bg-signal-soft/50 px-4 py-3 text-sm text-ink"
        >
          The data API is switched off on this server (PMD_API_ENABLED), so
          every token is refused as unavailable. Tokens can still be made
          and revoked here.
        </p>
      ) : null}

      <dl className="mt-8 grid gap-3 border-y border-line py-4 font-mono text-sm text-ink-2 sm:grid-cols-4">
        <Stat label="data api" value={apiEnabled ? "on" : "off"} />
        <Stat label="live tokens" value={String(live.length)} />
        <Stat label="expiring soon" value={String(expiring.length)} />
        <Stat label="created" value={String(tokens.length)} />
      </dl>

      {crowded.length > 0 ? (
        <p
          data-testid="crowded"
          className="mt-6 max-w-2xl border-l-2 border-signal bg-signal-soft/50 px-4 py-3 text-sm text-ink"
        >
          More than two live tokens are named {crowded.map((n) => `"${n}"`).join(", ")}.
          If older ones were replaced, revoke them.
        </p>
      ) : null}

      <section aria-label="Create a token" className="mt-8">
        <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-3">create</p>
        <div className="mt-3">
          <CreatePanel site={SITE_ORIGIN} />
        </div>
      </section>

      {usageId ? (
        <section aria-label="Token usage" className="mt-10" id="usage">
          <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-3">
            usage · last 100 calls · newest first
          </p>
          {usage && usage.ok ? (
            <UsageTable token={usage.data.token} entries={usage.data.entries ?? []} />
          ) : (
            <p className="mt-4 text-sm text-ink-3">
              Couldn&rsquo;t load that token&rsquo;s calls{usage && !usage.ok ? `, ${usage.message}` : ""}.
            </p>
          )}
        </section>
      ) : null}

      <section aria-label="Tokens" className="mt-12">
        <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-3">
          tokens · live first
        </p>
        {tokens.length === 0 ? (
          <p className="mt-6 text-sm text-ink-3">None created yet.</p>
        ) : (
          <ul className="mt-4 divide-y divide-line border-y border-line">
            {tokens.map((t) => (
              <TokenRow key={t.id} t={t} open={t.id === usageId} />
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

function Header() {
  return (
    <>
      <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-accent">
        admin surface
      </p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        Service tokens.
      </h1>
    </>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline gap-3">
      <dt className="text-ink-3">{label}</dt>
      <dd className="m-0 tabular text-2xl text-ink">{value}</dd>
    </div>
  );
}

function fmt(iso?: string): string {
  if (!iso) return "-";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  return d.toISOString().slice(0, 16).replace("T", " ") + " UTC";
}

function TokenRow({ t, open }: { t: Token; open: boolean }) {
  const state = t.state ?? "";
  const days = t.daysToExpiry ?? 0;
  const soon = state === "live" && days <= EXPIRY_WARNING_DAYS;
  return (
    <li className="py-4" data-testid="token-row" data-token-id={t.id} data-state={state}>
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-base font-medium text-ink">{t.name}</span>
        <code className="font-mono text-xs text-ink-3">cst_{t.id}_…</code>
        <span
          className={
            "font-mono text-[11px] uppercase tracking-[0.14em] " + (STATE_TONE[state] ?? "text-ink-2")
          }
        >
          {state || "unknown"}
        </span>
        {soon ? (
          <span
            data-testid="expiring"
            className="border border-signal px-1.5 font-mono text-[11px] uppercase tracking-[0.14em] text-signal"
          >
            {days <= 0 ? "expires today" : days === 1 ? "expires in 1 day" : `expires in ${days} days`}
          </span>
        ) : null}
      </div>
      <dl className="mt-2 grid gap-x-6 gap-y-1 font-mono text-xs text-ink-2 sm:grid-cols-2 lg:grid-cols-3">
        <Field label="may read" value={(t.scopes ?? []).map((s) => SCOPE_LABEL[s] ?? s).join(", ")} />
        <Field label="created" value={`${fmt(t.createdAt)}${t.createdBy ? ` by ${t.createdBy}` : ""}`} />
        <Field
          label="expires"
          value={`${fmt(t.expiresAt)}${state === "live" && !soon ? ` (${days} days)` : ""}`}
        />
        <Field label="last used" value={t.lastUsedAt ? fmt(t.lastUsedAt) : "never"} />
        <Field label="calls" value={String(t.useCount ?? 0)} />
        {t.revokedAt ? (
          <Field
            label="revoked"
            value={`${fmt(t.revokedAt)}${t.revokedBy ? ` by ${t.revokedBy}` : ""}`}
          />
        ) : null}
      </dl>
      {t.createReason ? <p className="mt-2 text-sm text-ink-2">{t.createReason}</p> : null}
      {t.revokeReason ? (
        <p className="mt-1 text-sm text-ink-3">Revoked: {t.revokeReason}</p>
      ) : null}
      <div className="mt-3 flex flex-wrap items-center gap-4">
        <Link
          href={open ? "/admin/service-tokens" : `/admin/service-tokens?usage=${t.id}#usage`}
          className="font-mono text-[11px] uppercase tracking-[0.14em] text-accent underline decoration-accent/40 underline-offset-4"
        >
          {open ? "Hide calls" : "Show calls"}
        </Link>
        <Link
          href={`/admin/audit?token=${t.id}`}
          className="font-mono text-[11px] uppercase tracking-[0.14em] text-accent underline decoration-accent/40 underline-offset-4"
        >
          In the audit log
        </Link>
        {state === "live" ? (
          <form action={revokeServiceTokenAction} className="m-0 flex items-center gap-2">
            <input type="hidden" name="tokenId" value={t.id} />
            <input
              type="text"
              name="reason"
              maxLength={1000}
              placeholder="reason (optional)"
              aria-label={`Reason for revoking ${t.name}`}
              className="border border-line-strong bg-canvas px-2 py-1 font-mono text-xs text-ink outline-none focus:border-accent"
            />
            <button
              type="submit"
              className="inline-flex h-[30px] items-center border border-signal px-3 font-mono text-[11px] uppercase tracking-[0.14em] text-signal hover:bg-signal hover:text-white"
            >
              Revoke
            </button>
          </form>
        ) : null}
      </div>
    </li>
  );
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex gap-2">
      <dt className="shrink-0 text-ink-3">{label}</dt>
      <dd className="m-0 text-ink">{value}</dd>
    </div>
  );
}

function shortAction(procedure: string): string {
  const i = procedure.lastIndexOf("/");
  return i >= 0 ? procedure.slice(i + 1) : procedure;
}

// What was asked for, without the outcome, which has its own column.
function asked(payloadJson?: string): string {
  if (!payloadJson) return "";
  try {
    const obj = JSON.parse(payloadJson) as Record<string, unknown>;
    return Object.entries(obj)
      .filter(([k]) => k !== "outcome")
      .map(([k, v]) => `${k}=${typeof v === "string" ? v : JSON.stringify(v)}`)
      .join("  ");
  } catch {
    return payloadJson;
  }
}

function UsageTable({ token, entries }: { token?: Token; entries: UsageEntry[] }) {
  if (entries.length === 0) {
    return (
      <p className="mt-4 text-sm text-ink-3" data-testid="usage-empty">
        {token?.name ?? "This token"} has made no calls yet.
      </p>
    );
  }
  return (
    <div className="mt-4 overflow-x-auto" data-testid="usage">
      <table className="w-full min-w-[44rem] border-collapse text-sm">
        <caption className="pb-2 text-left text-sm text-ink-2">
          Calls made with {token?.name ?? "this token"}
        </caption>
        <thead>
          <tr className="border-b border-line text-left font-mono text-[11px] uppercase tracking-[0.14em] text-ink-3">
            <th className="py-2 pr-4 font-normal">When</th>
            <th className="py-2 pr-4 font-normal">Call</th>
            <th className="py-2 pr-4 font-normal">Outcome</th>
            <th className="py-2 font-normal">Asked for</th>
          </tr>
        </thead>
        <tbody>
          {entries.map((e) => (
            <tr key={e.id} className="border-b border-line/60 align-top">
              <td className="whitespace-nowrap py-2 pr-4 font-mono text-xs text-ink-3">
                {fmt(e.occurredAt)}
              </td>
              <td className="py-2 pr-4 font-mono text-xs" title={e.action}>
                {shortAction(e.action ?? "")}
              </td>
              <td
                className={
                  "py-2 pr-4 font-mono text-xs " + (e.outcome === "ok" ? "text-success" : "text-danger")
                }
              >
                {e.outcome || "·"}
              </td>
              <td className="break-all py-2 font-mono text-xs text-ink-2">
                {[e.targetId, asked(e.payloadJson)].filter(Boolean).join("  ") || "·"}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

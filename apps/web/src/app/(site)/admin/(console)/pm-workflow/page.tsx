import Link from "next/link";
import type { Metadata } from "next";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

import { SelectAll } from "./select-all";
import { STATUS_LABEL, minutes, type PmwSummary } from "./types";

export const metadata: Metadata = { title: "Admin · PM workflow" };

// The PM workflow review's curation queue (docs/fsd-pm-workflow.md).
// Every response is judged accepted, hold or excluded; only accepted
// responses are curated, and only curated ones go into the default
// export. Ticked responses open in the export builder (FR-PMW-17).

const FILTERS = ["unreviewed", "accepted", "hold", "excluded", "all"];
const PICK = "pmw-pick";

export default async function PmWorkflowAdmin({
  searchParams,
}: {
  searchParams: Promise<{ status?: string; synthetic?: string }>;
}) {
  const { status = "unreviewed", synthetic } = await searchParams;
  const withSynthetic = synthetic === "1";
  const cookie = await getSessionCookie();
  let rows: PmwSummary[] = [];
  let counts: { status?: string; count?: number }[] = [];
  if (cookie) {
    const r = await callApi({
      path: "/api/career.v1.PmWorkflowService/ListPmWorkflowResponses",
      body: { reviewStatus: FILTERS.includes(status) ? status : "unreviewed", includeSynthetic: withSynthetic },
      cookie,
    });
    if (r.ok) {
      const body = (await r.json()) as { responses?: PmwSummary[]; counts?: typeof counts };
      rows = body.responses ?? [];
      counts = body.counts ?? [];
    }
  }
  const count = (s: string) => counts.find((c) => (c.status ?? "") === s)?.count ?? 0;
  const total = counts.reduce((n, c) => n + (c.count ?? 0), 0);
  const listHref = (s: string, syn: boolean) => `/admin/pm-workflow?status=${s}${syn ? "&synthetic=1" : ""}`;

  return (
    <>
      <h1
        className="font-display text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        PM workflow.
      </h1>
      <p className="mt-6 max-w-xl text-base leading-relaxed text-ink-2">
        {/* The address as text, not a link: the survey is a section of its
            own that nothing on the site links to (FR-PMW-15). */}
        Responses to the public survey at <span className="font-mono text-ink">/pm_workflow</span>. {total} so far:{" "}
        {count("")} not reviewed, {count("accepted")} accepted, {count("hold")} on hold, {count("excluded")} excluded.
      </p>

      <nav className="mt-8 flex flex-wrap items-center gap-2 text-sm">
        {FILTERS.map((f) => (
          <Link
            key={f}
            href={listHref(f, withSynthetic)}
            className={`rounded-md border px-3 py-1 no-underline ${f === status ? "border-accent text-accent" : "border-line text-ink-2"}`}
          >
            {f === "unreviewed" ? "Not reviewed" : f === "all" ? "All" : STATUS_LABEL[f]}
          </Link>
        ))}
        <Link href={listHref(status, !withSynthetic)} className="ml-auto text-sm text-ink-3">
          {withSynthetic ? "Hide synthetic" : "Show synthetic"}
        </Link>
      </nav>

      {/* A plain GET form: the ticked boxes become ?ids=... on the export
          builder, so choosing respondents needs no client state. */}
      <form id={PICK} method="get" action="/admin/pm-workflow/export">
        <table className="mt-6 w-full text-left text-sm">
          <thead className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">
            <tr>
              <th className="w-8 py-2">
                <SelectAll form={PICK} />
              </th>
              <th className="py-2">user_id</th>
              <th>Submitted</th>
              <th>Role</th>
              <th>Firm</th>
              <th>Tasks</th>
              <th>Time</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.respondentId} className="border-t border-line">
                <td className="py-2">
                  <input
                    type="checkbox"
                    name="ids"
                    value={r.respondentId}
                    disabled={r.synthetic}
                    title={r.synthetic ? "Synthetic responses are never exported" : undefined}
                    aria-label={`Select ${r.respondentId}`}
                  />
                </td>
                <td className="py-2 font-mono">
                  <Link href={`/admin/pm-workflow/${r.respondentId}`} className="text-accent">
                    {r.respondentId}
                  </Link>
                  {r.hasContact ? <span className="ml-2 text-ink-3">✉</span> : null}
                  {r.synthetic ? <span className="ml-2 text-xs text-ink-3">synthetic</span> : null}
                </td>
                <td>{r.submittedAt?.slice(0, 10)}</td>
                <td>{r.role}</td>
                <td>{r.firmSize}</td>
                <td>{r.answeredTasks ?? 0}</td>
                <td>{minutes(r.secondsToComplete)}</td>
                <td>
                  {STATUS_LABEL[r.reviewStatus ?? ""]}
                  {r.reviewReason ? ` (${r.reviewReason})` : ""}
                </td>
              </tr>
            ))}
            {rows.length === 0 ? (
              <tr>
                <td colSpan={8} className="py-6 text-ink-3">
                  Nothing here.
                </td>
              </tr>
            ) : null}
          </tbody>
        </table>

        <div className="mt-6 flex flex-wrap items-center gap-4">
          <button
            type="submit"
            className="rounded-md bg-accent px-6 py-2 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase"
          >
            Export selected
          </button>
          <Link href="/admin/pm-workflow/export" className="text-sm text-accent">
            Export everyone (export builder)
          </Link>
        </div>
        <p className="mt-2 text-sm text-ink-3">
          Opens the export builder with the ticked responses, where you choose the dataset, columns and rows. Nothing
          ticked means everyone in the curated scope.
        </p>
      </form>
    </>
  );
}

import Link from "next/link";
import type { Metadata } from "next";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

import { ExportPanel } from "./export";
import { STATUS_LABEL, minutes, type PmwSummary } from "./types";

export const metadata: Metadata = { title: "Admin · PM workflow" };

// The PM workflow review's curation queue (docs/fsd-pm-workflow.md).
// Every response is judged accepted, hold or excluded; only accepted
// responses are curated, and only curated ones go into the default
// export.

const FILTERS = ["unreviewed", "accepted", "hold", "excluded", "all"];

export default async function PmWorkflowAdmin({ searchParams }: { searchParams: Promise<{ status?: string }> }) {
  const { status = "unreviewed" } = await searchParams;
  const cookie = await getSessionCookie();
  let rows: PmwSummary[] = [];
  let counts: { status?: string; count?: number }[] = [];
  if (cookie) {
    const r = await callApi({
      path: "/api/career.v1.PmWorkflowService/ListPmWorkflowResponses",
      body: { reviewStatus: FILTERS.includes(status) ? status : "unreviewed" },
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
        Responses to the public survey at <span className="font-mono text-ink">/pm_workflow</span>. {total} so far: {count("")} not reviewed, {count("accepted")} accepted, {count("hold")} on hold,{" "}
        {count("excluded")} excluded.
      </p>

      <nav className="mt-8 flex flex-wrap gap-2 text-sm">
        {FILTERS.map((f) => (
          <Link
            key={f}
            href={`/admin/pm-workflow?status=${f}`}
            className={`rounded-md border px-3 py-1 no-underline ${f === status ? "border-accent text-accent" : "border-line text-ink-2"}`}
          >
            {f === "unreviewed" ? "Not reviewed" : f === "all" ? "All" : STATUS_LABEL[f]}
          </Link>
        ))}
      </nav>

      <table className="mt-6 w-full text-left text-sm">
        <thead className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">
          <tr>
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
              <td className="py-2 font-mono">
                <Link href={`/admin/pm-workflow/${r.respondentId}`} className="text-accent">
                  {r.respondentId}
                </Link>
                {r.hasContact ? <span className="ml-2 text-ink-3">✉</span> : null}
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
              <td colSpan={7} className="py-6 text-ink-3">
                Nothing here.
              </td>
            </tr>
          ) : null}
        </tbody>
      </table>

      <div className="mt-12">
        <ExportPanel />
      </div>
    </>
  );
}

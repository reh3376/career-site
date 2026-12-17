import Link from "next/link";
import type { Metadata } from "next";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

import { SelectAll } from "./select-all";
import { COMPANY_KEY, STATUS_LABEL, minutes, type PmwCompany, type PmwSummary } from "./types";

export const metadata: Metadata = { title: "Admin · PM workflow" };

// The PM workflow review's curation queue (docs/fsd-pm-workflow.md).
// Every response is judged accepted, hold or excluded; only accepted
// responses are curated, and only curated ones go into the default
// export. Ticked responses open in the export builder (FR-PMW-17).
// Test runs are listed apart, in a lane of their own (FR-PMW-14), and
// open in the builder at the test scope, so they never mix with the
// real responses. Either lane narrows to one company (FR-PMW-20), by the
// grouping key the api works out from the name each respondent gave.

const FILTERS = ["unreviewed", "accepted", "hold", "excluded", "all"];
const PICK = "pmw-pick";

export default async function PmWorkflowAdmin({
  searchParams,
}: {
  searchParams: Promise<{ status?: string; lane?: string; company?: string }>;
}) {
  const sp = await searchParams;
  const testLane = sp.lane === "test";
  // Anything that is not a key is no filter, not an error: the address
  // is typed by hand as often as it is followed.
  const company = sp.company && COMPANY_KEY.test(sp.company) ? sp.company : "";
  // Test runs are not a review queue: their lane lists them all.
  const status = testLane ? "all" : (sp.status ?? "unreviewed");
  const cookie = await getSessionCookie();
  let rows: PmwSummary[] = [];
  let counts: { status?: string; count?: number }[] = [];
  let companies: PmwCompany[] = [];
  if (cookie) {
    const r = await callApi({
      path: "/api/career.v1.PmWorkflowService/ListPmWorkflowResponses",
      body: { reviewStatus: FILTERS.includes(status) ? status : "unreviewed", testRuns: testLane, companyKey: company },
      cookie,
    });
    if (r.ok) {
      const body = (await r.json()) as { responses?: PmwSummary[]; counts?: typeof counts; companies?: PmwCompany[] };
      rows = body.responses ?? [];
      counts = body.counts ?? [];
      companies = body.companies ?? [];
    }
  }
  const count = (s: string) => counts.find((c) => (c.status ?? "") === s)?.count ?? 0;
  const total = counts.reduce((n, c) => n + (c.count ?? 0), 0);
  const LANE = (on: boolean) =>
    `rounded-md border px-3 py-1 no-underline ${on ? "border-accent text-accent" : "border-line text-ink-2"}`;
  // One place builds the list's address, so a lane, a status and a
  // company are each kept when another is changed.
  const here = (next: { status?: string; company?: string }) => {
    const q = new URLSearchParams();
    if (testLane) q.set("lane", "test");
    else q.set("status", next.status ?? status);
    const c = next.company ?? company;
    if (c) q.set("company", c);
    return `/admin/pm-workflow?${q}`;
  };
  const chosen = companies.find((c) => c.companyKey === company);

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
        Test runs are not counted.
      </p>

      <nav className="mt-8 flex flex-wrap items-center gap-2 text-sm" aria-label="Lane">
        <Link href="/admin/pm-workflow" aria-current={testLane ? undefined : "page"} className={LANE(!testLane)}>
          Real responses
        </Link>
        <Link href="/admin/pm-workflow?lane=test" aria-current={testLane ? "page" : undefined} className={LANE(testLane)}>
          Test runs
        </Link>
      </nav>

      {testLane ? (
        <p className="mt-4 max-w-xl text-sm leading-relaxed text-ink-2">
          Runs through the survey&apos;s test link (<span className="font-mono text-ink">/pm_workflow?test=1</span>), and
          responses marked as tests. They stay out of every real list, scope and dataset, and export only under the
          Test runs scope.
        </p>
      ) : (
        <nav className="mt-4 flex flex-wrap items-center gap-2 text-sm" aria-label="Review status">
          {FILTERS.map((f) => (
            <Link key={f} href={here({ status: f })} className={LANE(f === status)}>
              {f === "unreviewed" ? "Not reviewed" : f === "all" ? "All" : STATUS_LABEL[f]}
            </Link>
          ))}
        </nav>
      )}

      {companies.length > 0 ? (
        <nav className="mt-4 flex flex-wrap items-center gap-2 text-sm" aria-label="Company" data-testid="companies">
          <span className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Company</span>
          <Link
            href={testLane ? "/admin/pm-workflow?lane=test" : `/admin/pm-workflow?status=${status}`}
            className={LANE(company === "")}
          >
            All
          </Link>
          {companies.slice(0, 40).map((c) => (
            <Link
              key={c.companyKey}
              href={here({ company: c.companyKey ?? "" })}
              className={LANE(c.companyKey === company)}
              data-company-key={c.companyKey}
              title={c.companyKey}
            >
              {c.company} <span className="text-ink-3">{c.count ?? 0}</span>
            </Link>
          ))}
          {companies.length > 40 ? <span className="text-ink-3">and {companies.length - 40} more</span> : null}
        </nav>
      ) : null}
      {company ? (
        <p className="mt-3 text-sm text-ink-2" data-testid="company-filter">
          Showing <span className="text-ink">{chosen?.company ?? company}</span> (
          <span className="font-mono">{company}</span>)
          {testLane ? ", test runs" : status === "all" ? ", every status" : ", this status only"}. The counts beside each
          company are across {testLane ? "all test runs" : "every status"}.
        </p>
      ) : null}

      {/* A plain GET form: the ticked boxes become ?ids=... on the export
          builder, so choosing respondents needs no client state. */}
      <form id={PICK} method="get" action="/admin/pm-workflow/export">
        {testLane ? <input type="hidden" name="scope" value="test" /> : null}
        <table className="mt-6 w-full text-left text-sm [&_td]:pr-4 [&_td:last-child]:pr-0 [&_th]:pr-4 [&_th:last-child]:pr-0">
          <thead className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">
            <tr>
              <th className="w-8 py-2">
                <SelectAll form={PICK} />
              </th>
              <th className="py-2">user_id</th>
              <th>Submitted</th>
              <th>Company</th>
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
                    aria-label={`Select ${r.respondentId}`}
                  />
                </td>
                <td className="py-2 font-mono">
                  <Link href={`/admin/pm-workflow/${r.respondentId}`} className="text-accent">
                    {r.respondentId}
                  </Link>
                  {r.hasContact ? <span className="ml-2 text-ink-3">✉</span> : null}
                  {r.synthetic ? <span className="ml-2 text-xs text-accent">test run</span> : null}
                </td>
                <td className="whitespace-nowrap">{r.submittedAt?.slice(0, 10)}</td>
                <td>
                  {r.companyKey ? (
                    <Link href={here({ company: r.companyKey })} className="text-ink no-underline hover:text-accent" title={r.companyKey}>
                      {r.company}
                    </Link>
                  ) : (
                    <span className="text-ink-3">none</span>
                  )}
                </td>
                <td>{r.role}</td>
                <td>{r.firmSize}</td>
                <td>{r.answeredTasks ?? 0}</td>
                <td className="whitespace-nowrap">{minutes(r.secondsToComplete)}</td>
                <td>
                  {STATUS_LABEL[r.reviewStatus ?? ""]}
                  {r.reviewReason ? ` (${r.reviewReason})` : ""}
                </td>
              </tr>
            ))}
            {rows.length === 0 ? (
              <tr>
                <td colSpan={9} className="py-6 text-ink-3">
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
          <Link href={testLane ? "/admin/pm-workflow/export?scope=test" : "/admin/pm-workflow/export"} className="text-sm text-accent">
            {testLane ? "Export every test run (export builder)" : "Export everyone (export builder)"}
          </Link>
          {company ? (
            <Link
              href={`/admin/pm-workflow/export?dataset=answers&scope=${testLane ? "test" : "usable"}&company=${company}`}
              className="text-sm text-accent"
              data-testid="export-company"
            >
              Export {chosen?.company ?? company} (export builder)
            </Link>
          ) : null}
        </div>
        <p className="mt-2 text-sm text-ink-3">
          Opens the export builder with the ticked responses, where you choose the dataset, columns and rows. Nothing
          ticked means {testLane ? "every test run" : "everyone in the curated scope"}.
        </p>
      </form>
    </>
  );
}

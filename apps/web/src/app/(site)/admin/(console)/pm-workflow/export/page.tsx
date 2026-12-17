import Link from "next/link";
import type { Metadata } from "next";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

import type { DatasetTable } from "../csv";
import { COMPANY_KEY } from "../types";
import { JsonExport } from "../downloads";
import { ExportBuilder } from "./builder";

export const metadata: Metadata = { title: "Admin · PM workflow export" };

// The export builder (FSD FR-PMW-17): one respondent, a chosen set, or
// everyone in a scope, then exactly the columns and rows ticked. The
// dataset, scope and respondents live in the address, so the list and
// detail pages can open it ready-made and the back button works; this
// page loads that table once and the builder does the choosing.

const DATASETS = [
  { v: "answers", label: "All answers" },
  { v: "respondents", label: "Respondents" },
  { v: "tasks", label: "Tasks" },
  { v: "tools", label: "Tools" },
  { v: "time_split", label: "Time split" },
  { v: "open_answers", label: "Open answers" },
];
// The three real scopes never hold a test run; the test scope holds
// nothing else (FR-PMW-14), so a file is all real or all test.
const SCOPES = [
  { v: "curated", label: "Curated", note: "accepted only" },
  { v: "usable", label: "Usable", note: "everything not excluded" },
  { v: "everything", label: "Everything", note: "excluded too" },
];
const TEST_SCOPE = { v: "test", label: "Test runs", note: "test data only, never real" };
const USER_ID = /^pmw_[a-z2-7]{12}$/;
const MAX_IDS = 500;

type Search = { dataset?: string; scope?: string; ids?: string | string[]; company?: string };

function parseIds(raw: Search["ids"]): { ids: string[]; bad: string[] } {
  const tokens = (Array.isArray(raw) ? raw : [raw ?? ""]).flatMap((s) => s.split(/[\s,]+/)).filter(Boolean);
  return {
    ids: [...new Set(tokens.filter((t) => USER_ID.test(t)))],
    bad: tokens.filter((t) => !USER_ID.test(t)),
  };
}

function href(dataset: string, scope: string, ids: string[], company: string): string {
  const q = new URLSearchParams({ dataset, scope });
  if (ids.length) q.set("ids", ids.join(","));
  if (company) q.set("company", company);
  return `/admin/pm-workflow/export?${q}`;
}

async function load(dataset: string, scope: string, ids: string[]): Promise<DatasetTable | { error: string }> {
  const cookie = await getSessionCookie();
  if (!cookie) return { error: "Not signed in." };
  const r = await callApi({
    path: "/api/career.v1.PmWorkflowService/GetPmWorkflowDataset",
    body: { dataset, scope, respondentIds: ids },
    cookie,
  });
  if (!r.ok) {
    const body = (await r.json().catch(() => ({}))) as { message?: string };
    return { error: body.message ?? `The dataset did not load (${r.status}).` };
  }
  const b = (await r.json()) as { columns?: string[]; rows?: { cells?: string[] }[]; respondents?: number };
  const columns = b.columns ?? [];
  return {
    columns,
    rows: (b.rows ?? []).map((row) => columns.map((_, i) => row.cells?.[i] ?? "")),
    respondents: b.respondents ?? 0,
  };
}

export default async function PmwExport({ searchParams }: { searchParams: Promise<Search> }) {
  const sp = await searchParams;
  const { ids, bad } = parseIds(sp.ids);
  const dataset = DATASETS.find((d) => d.v === sp.dataset)?.v ?? "answers";
  // One company's rows (FR-PMW-20): the builder opens with its
  // company_key column filtered to exactly this key. It is a filter the
  // builder shows and can clear, not a narrower load, so what is in the
  // file is always what the screen says.
  const company = sp.company && COMPANY_KEY.test(sp.company) ? sp.company : "";
  // Respondents named by id are wanted whatever their review status, so
  // a list of ids starts at "everything"; a whole-survey file starts at
  // the curated set.
  const scope = [...SCOPES, TEST_SCOPE].find((s) => s.v === sp.scope)?.v ?? (ids.length ? "everything" : "curated");
  const testScope = scope === TEST_SCOPE.v;

  // A mistyped id refuses the load rather than being skipped: skipping
  // the only id given would quietly widen the file to everyone.
  const result =
    bad.length > 0
      ? {
          error: `Not a user_id: ${bad.slice(0, 5).join(", ")}${bad.length > 5 ? " and more" : ""}. A user_id is pmw_ and 12 letters and digits. Nothing was loaded.`,
        }
      : ids.length > MAX_IDS
        ? { error: `At most ${MAX_IDS} respondents at a time; this asked for ${ids.length}.` }
        : await load(dataset, scope, ids);
  const table = "error" in result ? null : result;

  const uid = table ? table.columns.indexOf("user_id") : -1;
  const present = new Set(table && uid >= 0 ? table.rows.map((r) => r[uid]) : []);
  const missing = table ? ids.filter((id) => !present.has(id)) : [];
  const who = ids.length === 1 ? `-${ids[0]}` : ids.length ? `-${ids.length}-respondents` : "";

  return (
    <>
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">
        <Link href="/admin/pm-workflow" className="text-accent">
          PM workflow
        </Link>{" "}
        / Export
      </p>
      <h1
        className="mt-3 font-display text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        Export builder.
      </h1>
      <p className="mt-6 max-w-xl text-base leading-relaxed text-ink-2">
        Choose a dataset and whose responses are in it, then tick the columns and rows the file should carry. The CSV
        holds exactly what is ticked. Every file is keyed on user_id. Test runs are only ever in the Test runs scope,
        which holds nothing else.
      </p>

      <form
        method="get"
        action="/admin/pm-workflow/export"
        className="mt-8 rounded-md border border-line bg-paper-2 px-5 py-5"
      >
        <input type="hidden" name="dataset" value={dataset} />
        {company ? <input type="hidden" name="company" value={company} /> : null}
        <fieldset>
          <legend className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Responses</legend>
          <div className="mt-3 flex flex-wrap gap-x-6 gap-y-2">
            {SCOPES.map((s) => (
              <label key={s.v} className="flex items-center gap-2 text-sm text-ink">
                <input type="radio" name="scope" value={s.v} defaultChecked={s.v === scope} />
                {s.label} <span className="text-ink-3">({s.note})</span>
              </label>
            ))}
          </div>
          <label className="mt-3 flex items-center gap-2 border-t border-line pt-3 text-sm text-ink">
            <input type="radio" name="scope" value={TEST_SCOPE.v} defaultChecked={testScope} />
            {TEST_SCOPE.label} <span className="text-ink-3">({TEST_SCOPE.note})</span>
          </label>
        </fieldset>
        <label className="mt-5 block">
          <span className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Respondents</span>
          <textarea
            name="ids"
            rows={3}
            defaultValue={ids.join("\n")}
            placeholder="Leave empty for everyone in the scope above, or list user_ids (pmw_...), one per line."
            className="mt-2 w-full rounded-md border border-line bg-canvas px-3 py-2 font-mono text-sm text-ink"
          />
        </label>
        <button
          type="submit"
          className="mt-4 rounded-md bg-accent px-6 py-2 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase"
        >
          Load
        </button>
      </form>

      <nav className="mt-8 flex flex-wrap gap-2 text-sm" aria-label="Dataset">
        {DATASETS.map((d) => (
          <Link
            key={d.v}
            href={href(d.v, scope, ids, company)}
            aria-current={d.v === dataset ? "page" : undefined}
            className={`rounded-md border px-3 py-1 no-underline ${d.v === dataset ? "border-accent text-accent" : "border-line text-ink-2"}`}
          >
            {d.label}
          </Link>
        ))}
      </nav>

      <p className="mt-4 text-sm text-ink-2">
        {ids.length === 0
          ? `Everyone in the ${scope} scope.`
          : `${ids.length === 1 ? "One respondent" : `${ids.length} respondents`}, ${scope} scope: ${ids.slice(0, 3).join(", ")}${ids.length > 3 ? " and more" : ""}.`}
        {table ? ` ${table.rows.length} rows from ${table.respondents} respondents loaded.` : ""}
      </p>
      {testScope ? (
        <p className="mt-4 rounded-md border border-accent px-4 py-3 text-sm text-accent">
          Test runs only. Nothing in this file is real data.
        </p>
      ) : null}
      {"error" in result ? <p className="mt-4 text-sm text-signal">{result.error}</p> : null}
      {missing.length ? (
        <p className="mt-2 text-sm text-ink-3">
          No rows here for {missing.join(", ")}:{" "}
          {testScope ? "not a test run" : "not in this scope, a test run (Test runs scope only)"}, or nothing answered in
          this dataset.
        </p>
      ) : null}

      {table && table.rows.length > 0 ? (
        <ExportBuilder
          key={href(dataset, scope, ids, company)}
          table={table}
          filenameBase={`pm-workflow-${dataset}-${scope}${who}${company ? `-${company}` : ""}`}
          initialFilters={company && table.columns.includes("company_key") ? { company_key: `=${company}` } : undefined}
        />
      ) : table ? (
        <p className="mt-8 text-sm text-ink-3">
          {testScope
            ? "No test runs in this dataset."
            : "Nothing in this dataset matches. Accept some responses, or widen the scope."}
        </p>
      ) : null}

      {/* Only beside a table that loaded: after a refused id list, ids
          holds just the valid ones (or none), and a JSON file of those
          would be the widened export the refusal exists to prevent. */}
      {table ? (
        <div className="mt-12 border-t border-line pt-6">
          <p className="text-sm text-ink-2">
            The same respondents and scope as one document per respondent, every dataset nested inside:
          </p>
          <div className="mt-3">
            <JsonExport scope={scope} ids={ids} />
          </div>
        </div>
      ) : null}
    </>
  );
}

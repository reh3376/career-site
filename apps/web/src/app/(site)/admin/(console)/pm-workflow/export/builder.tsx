"use client";

import { useMemo, useState } from "react";

import {
  distinctValues,
  emptyColumns,
  filterRows,
  project,
  respondentCount,
  toCsv,
  type DatasetTable,
} from "../csv";
import { saveFile } from "../downloads";

// The export builder's working half (FSD FR-PMW-17). The server page
// loads one dataset for one scope and set of respondents; this picks
// the columns and rows a CSV carries and writes exactly those. Nothing
// here goes back to the api: the table is in memory and the file is
// built in the browser with the server's own quoting (../csv.ts).

const PAGE = 100;
// A column with at most this many distinct values offers them as
// suggestions under its heading: role, firm size, part, keep/change.
const SUGGEST = 25;

const LABEL = "font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase";
const SMALL = "rounded-md border border-line px-3 py-1 text-sm text-ink-2 hover:border-accent hover:text-accent";

export function ExportBuilder({
  table,
  filenameBase,
  initialFilters,
}: {
  table: DatasetTable;
  filenameBase: string;
  // Filters the builder opens with, such as one company's rows. They
  // are ordinary filters: shown under their headings and cleared like
  // any other.
  initialFilters?: Record<string, string>;
}) {
  const [keep, setKeep] = useState<ReadonlySet<string>>(() => new Set(table.columns));
  const [filters, setFilters] = useState<Record<string, string>>(() => ({ ...(initialFilters ?? {}) }));
  // Rows unticked by hand. They stay out of the file whatever the
  // filters say, until ticked again.
  const [unticked, setUnticked] = useState<ReadonlySet<number>>(() => new Set());
  const [limit, setLimit] = useState(PAGE);
  const [bom, setBom] = useState(false);

  const matching = useMemo(() => filterRows(table, filters), [table, filters]);
  const chosen = useMemo(() => matching.filter((n) => !unticked.has(n)), [matching, unticked]);
  const suggestions = useMemo(() => table.columns.map((c) => distinctValues(table, c, SUGGEST)), [table]);
  const shown = table.columns.map((c, i) => [c, i] as const).filter(([c]) => keep.has(c));
  const active = Object.entries(filters).filter(([, f]) => f !== "");
  const untickedMatching = matching.length - chosen.length;

  function setColumn(c: string, on: boolean) {
    setKeep((prev) => {
      const next = new Set(prev);
      if (on) next.add(c);
      else next.delete(c);
      return next;
    });
  }

  function dropEmptyColumns() {
    const empty = new Set(emptyColumns(table, chosen));
    setKeep((prev) => new Set([...prev].filter((c) => !empty.has(c))));
  }

  function setFilter(c: string, f: string) {
    setFilters((prev) => ({ ...prev, [c]: f }));
    setLimit(PAGE);
  }

  function clearFilters() {
    setFilters({});
    setLimit(PAGE);
  }

  function tick(rows: number[], on: boolean) {
    setUnticked((prev) => {
      const next = new Set(prev);
      for (const n of rows) {
        if (on) next.delete(n);
        else next.add(n);
      }
      return next;
    });
  }

  function invert(rows: number[]) {
    setUnticked((prev) => {
      const next = new Set(prev);
      for (const n of rows) {
        if (next.has(n)) next.delete(n);
        else next.add(n);
      }
      return next;
    });
  }

  function download() {
    const file = project(table, keep, chosen);
    const day = new Date().toISOString().slice(0, 10);
    saveFile(toCsv(file.columns, file.rows, { bom }), "text/csv", `${filenameBase}-${day}.csv`);
  }

  return (
    <div className="mt-8 space-y-10">
      <section>
        <div className="flex flex-wrap items-baseline justify-between gap-3">
          <h2 className={LABEL}>
            Columns · {shown.length} of {table.columns.length} in the file
          </h2>
          <div className="flex flex-wrap gap-2">
            <button type="button" className={SMALL} onClick={() => setKeep(new Set(table.columns))}>
              All
            </button>
            <button type="button" className={SMALL} onClick={() => setKeep(new Set())}>
              None
            </button>
            <button type="button" className={SMALL} onClick={dropEmptyColumns}>
              Drop empty columns
            </button>
          </div>
        </div>
        <div className="mt-3 flex flex-wrap gap-x-4 gap-y-2">
          {table.columns.map((c) => (
            <label key={c} className="flex items-center gap-1.5 font-mono text-xs text-ink">
              <input type="checkbox" checked={keep.has(c)} onChange={(e) => setColumn(c, e.target.checked)} />
              {c}
            </label>
          ))}
        </div>
      </section>

      <section>
        <div className="flex flex-wrap items-baseline justify-between gap-3">
          <h2 className={LABEL}>
            Rows · {chosen.length} of {table.rows.length} in the file
          </h2>
          <div className="flex flex-wrap gap-2">
            <button type="button" className={SMALL} onClick={() => tick(matching, true)}>
              Tick all {matching.length} matching
            </button>
            <button type="button" className={SMALL} onClick={() => tick(matching, false)}>
              Untick all matching
            </button>
            <button type="button" className={SMALL} onClick={() => invert(matching)}>
              Invert
            </button>
            {active.length ? (
              <button type="button" className={SMALL} onClick={clearFilters}>
                Clear filters
              </button>
            ) : null}
          </div>
        </div>
        <p className="mt-2 text-sm leading-relaxed text-ink-3">
          Type under a heading to filter: <code>text</code> contains it, <code>=text</code> is exactly it,{" "}
          <code>!text</code> leaves it out, <code>=</code> is blank, <code>!=</code> is not blank. A row you untick
          stays out of the file whatever the filters say.
        </p>
        {active.length ? (
          <p className="mt-3 flex flex-wrap gap-2">
            {active.map(([c, f]) => (
              <button
                key={c}
                type="button"
                title="Remove this filter"
                onClick={() => setFilter(c, "")}
                className="rounded-md border border-accent px-2 py-0.5 font-mono text-xs text-accent"
              >
                {c} {f} ×
              </button>
            ))}
          </p>
        ) : null}

        <div className="mt-4 overflow-x-auto rounded-md border border-line">
          <table className="w-full text-left text-xs">
            <thead className="bg-paper-2">
              <tr>
                <th className="px-2 py-2">
                  <span className="sr-only">In the file</span>
                </th>
                {shown.map(([c]) => (
                  <th key={c} className="px-2 py-2 font-mono font-normal whitespace-nowrap text-ink-3">
                    {c}
                  </th>
                ))}
              </tr>
              <tr>
                <th />
                {shown.map(([c, i]) => {
                  const values = suggestions[i];
                  return (
                    <th key={c} className="px-1 pb-2 font-normal">
                      <input
                        value={filters[c] ?? ""}
                        onChange={(e) => setFilter(c, e.target.value)}
                        list={values ? `pmw-filter-${i}` : undefined}
                        aria-label={`Filter ${c}`}
                        placeholder="filter"
                        className="w-full min-w-24 rounded border border-line bg-canvas px-1.5 py-1 font-mono text-xs text-ink"
                      />
                      {values ? (
                        <datalist id={`pmw-filter-${i}`}>
                          {values.map((v) => (
                            <option key={v} value={`=${v}`}>
                              {v === "" ? "(blank)" : v}
                            </option>
                          ))}
                        </datalist>
                      ) : null}
                    </th>
                  );
                })}
              </tr>
            </thead>
            <tbody>
              {matching.slice(0, limit).map((n) => {
                const out = unticked.has(n);
                return (
                  <tr key={n} className={`border-t border-line ${out ? "text-ink-3 line-through" : "text-ink"}`}>
                    <td className="px-2 py-1.5">
                      <input
                        type="checkbox"
                        checked={!out}
                        onChange={(e) => tick([n], e.target.checked)}
                        aria-label={`Row ${n + 1} in the file`}
                      />
                    </td>
                    {shown.map(([c, i]) => {
                      const v = table.rows[n]?.[i] ?? "";
                      return (
                        <td key={c} title={v} className="max-w-64 truncate px-2 py-1.5">
                          {v}
                        </td>
                      );
                    })}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        <p className="mt-2 text-sm text-ink-3">
          {matching.length === 0
            ? "No row matches these filters."
            : `Showing ${Math.min(limit, matching.length)} of ${matching.length} matching rows.`}{" "}
          {matching.length > limit ? (
            <button type="button" className="text-accent" onClick={() => setLimit((l) => l + PAGE * 5)}>
              Show more
            </button>
          ) : null}
        </p>
      </section>

      <section className="rounded-md border border-line-strong bg-paper-2 px-5 py-5">
        <h2 className={LABEL}>The file</h2>
        <p className="mt-2 text-sm text-ink">
          {chosen.length} rows from {respondentCount(table, chosen)} respondents, {shown.length} columns.
          {untickedMatching ? ` ${untickedMatching} matching rows are unticked.` : ""}
        </p>
        <label className="mt-3 flex items-center gap-2 text-sm text-ink-2">
          <input type="checkbox" checked={bom} onChange={(e) => setBom(e.target.checked)} />
          Opening it in Excel? Mark the file as UTF-8 so accents and curly quotes survive.
        </label>
        <button
          type="button"
          disabled={chosen.length === 0 || shown.length === 0}
          onClick={download}
          className="mt-4 rounded-md bg-accent px-6 py-2 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase disabled:opacity-50"
        >
          Download CSV
        </button>
      </section>
    </div>
  );
}

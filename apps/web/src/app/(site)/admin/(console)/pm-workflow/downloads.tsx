"use client";

import { useState } from "react";

import { exportPmwAction } from "./actions";

// One-click downloads that need no choosing: a respondent's whole
// response as CSV, and every dataset as JSON nested by user_id. The
// export builder (export/) is where rows and columns are chosen.

export function saveFile(content: string, type: string, filename: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: `${type};charset=utf-8` }));
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

const BUTTON =
  "rounded-md bg-accent px-6 py-2 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase disabled:opacity-50";

// Every answer in one response, in the form's order, from the same
// dataset the builder's "All answers" tab shows. Scope "everything",
// because the admin asked for this respondent by name: their review
// status should not hide them. A test run is exported under the test
// scope, the only one that holds it, and its file says so.
export function RespondentCsv({ id, synthetic }: { id: string; synthetic: boolean }) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  async function download() {
    setBusy(true);
    setMsg("");
    const r = await exportPmwAction("answers", synthetic ? "test" : "everything", [id]);
    setBusy(false);
    if ("error" in r) {
      setMsg(r.error);
      return;
    }
    if (r.rows === 0) {
      setMsg("Nothing to export.");
      return;
    }
    saveFile(r.content, r.contentType, synthetic ? `pm-workflow-test-${id}.csv` : `pm-workflow-${id}.csv`);
    setMsg(`${r.rows} rows saved.`);
  }

  return (
    <span className="flex flex-wrap items-center gap-3">
      <button type="button" disabled={busy} onClick={download} className={BUTTON}>
        {busy ? "Exporting..." : "Download CSV"}
      </button>
      {msg ? <span className="text-sm text-ink-2">{msg}</span> : null}
    </span>
  );
}

// The kit's nested export, kept for analysis tools that want one
// document per respondent rather than flat tables.
export function JsonExport({ scope, ids }: { scope: string; ids: string[] }) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  async function download() {
    setBusy(true);
    setMsg("");
    const r = await exportPmwAction("all", scope, ids);
    setBusy(false);
    if ("error" in r) {
      setMsg(r.error);
      return;
    }
    if (r.respondents === 0) {
      setMsg("Nothing matches this scope.");
      return;
    }
    saveFile(r.content, r.contentType, r.filename);
    setMsg(`${r.respondents} respondents saved.`);
  }

  return (
    <span className="flex flex-wrap items-center gap-3">
      <button
        type="button"
        disabled={busy}
        onClick={download}
        className="rounded-md border border-line-strong px-4 py-2 text-sm text-ink disabled:opacity-50"
      >
        {busy ? "Exporting..." : "Download every dataset as JSON"}
      </button>
      {msg ? <span className="text-sm text-ink-2">{msg}</span> : null}
    </span>
  );
}

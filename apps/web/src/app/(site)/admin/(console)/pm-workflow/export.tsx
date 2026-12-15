"use client";

import { useState } from "react";

import { exportPmwAction } from "./actions";

// Downloads a curated dataset. Every file is keyed on user_id (the
// anonymous respondent id). Scope decides which responses are in it:
// curated = accepted only, usable = everything not excluded,
// everything = excluded too. Agent-driven rows are never exported.

const DATASETS = [
  { v: "respondents", label: "Respondents (one row each)" },
  { v: "tasks", label: "Tasks (one row per task answered)" },
  { v: "tools", label: "Tools" },
  { v: "time_split", label: "Time split" },
  { v: "open_answers", label: "Open answers" },
  { v: "all", label: "Everything, nested by user_id (JSON)" },
];
const SCOPES = [
  { v: "curated", label: "Curated: accepted only" },
  { v: "usable", label: "Usable: not excluded" },
  { v: "everything", label: "Everything, excluded included" },
];
const FIELD = "rounded-md border border-line bg-canvas px-3 py-2 text-sm text-ink";

export function ExportPanel({ preselect = [] }: { preselect?: string[] }) {
  const [dataset, setDataset] = useState("respondents");
  const [scope, setScope] = useState("curated");
  const [ids, setIds] = useState(preselect.join("\n"));
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  async function download() {
    setBusy(true);
    setMsg("");
    const list = ids
      .split(/[\s,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const r = await exportPmwAction(dataset, scope, list);
    setBusy(false);
    if ("error" in r) {
      setMsg(r.error);
      return;
    }
    if (r.rows === 0) {
      setMsg("Nothing matches. Accept some responses, or widen the scope.");
      return;
    }
    const url = URL.createObjectURL(new Blob([r.content], { type: `${r.contentType};charset=utf-8` }));
    const a = document.createElement("a");
    a.href = url;
    a.download = r.filename;
    a.click();
    URL.revokeObjectURL(url);
    setMsg(`${r.rows} rows from ${r.respondents} respondents.`);
  }

  return (
    <div className="rounded-md border border-line bg-paper-2 px-5 py-5">
      <h2 className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Export a dataset</h2>
      <div className="mt-4 grid gap-3 sm:grid-cols-2">
        <select className={FIELD} value={dataset} onChange={(e) => setDataset(e.target.value)}>
          {DATASETS.map((d) => (
            <option key={d.v} value={d.v}>
              {d.label}
            </option>
          ))}
        </select>
        <select className={FIELD} value={scope} onChange={(e) => setScope(e.target.value)}>
          {SCOPES.map((s) => (
            <option key={s.v} value={s.v}>
              {s.label}
            </option>
          ))}
        </select>
        <textarea
          className={`${FIELD} sm:col-span-2`}
          rows={2}
          placeholder="Optional: only these user_ids (pmw_...), one per line"
          value={ids}
          onChange={(e) => setIds(e.target.value)}
        />
      </div>
      <button
        type="button"
        disabled={busy}
        onClick={download}
        className="mt-4 rounded-md bg-accent px-6 py-2 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase disabled:opacity-50"
      >
        {busy ? "Exporting..." : "Download"}
      </button>
      {msg ? <p className="mt-3 text-sm text-ink-2">{msg}</p> : null}
    </div>
  );
}

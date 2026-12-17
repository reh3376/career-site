"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";

import { ConnectError } from "@connectrpc/connect";

import { Turnstile } from "@/components/turnstile";
import { pmWorkflowClient } from "@/lib/pm-workflow-client";

import { answeredCount, buildRequest, splitTotal } from "./build-request";
import { Choice } from "./choice";
import { COMPANY_MAX_LENGTH, companyMessage } from "./company";
import { FIELD } from "./field-style";
import {
  emptyDraft,
  emptyTask,
  emptyTool,
  type Draft,
  type PmwForm,
  type PmwSection,
  type TaskState,
  type ToolState,
} from "./form-types";
import { draftKey, isTestRun } from "./test-run";

// The PM workflow review (docs/fsd-pm-workflow.md).
//
// One long page, posted once at the end. The draft is kept in
// localStorage as the respondent types, keyed by the form version (and
// apart for the test link, test-run.ts), so a phone that locks or a tab
// that closes does not cost them 30 minutes.
// Nothing reaches the server until they press submit.

const LABEL = "font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase";

const KCR: { v: TaskState["kcr"]; label: string }[] = [
  { v: "keep", label: "Keep" },
  { v: "change", label: "Change" },
  { v: "remove", label: "Remove" },
];

// The saved draft and when this respondent first opened the form, so
// the time taken survives a reload. A private window throws on storage;
// it then starts fresh.
function readSaved(form: PmwForm, test: boolean): { draft: Draft; startedAt: number } {
  try {
    const raw = localStorage.getItem(draftKey(form.formVersion, test));
    const saved = raw ? (JSON.parse(raw) as { draft?: Draft; startedAt?: number }) : null;
    // The profile is merged field by field: a draft saved before a field
    // existed must not leave it undefined in a controlled input.
    const empty = emptyDraft();
    const draft = { ...empty, ...(saved?.draft ?? {}) };
    draft.profile = { ...empty.profile, ...(saved?.draft?.profile ?? {}) };
    return { draft, startedAt: saved?.startedAt ?? Date.now() };
  } catch {
    return { draft: emptyDraft(), startedAt: Date.now() };
  }
}

function TaskFields({
  idPrefix,
  hoursUnit,
  value,
  onChange,
}: {
  idPrefix: string;
  hoursUnit: string;
  value: TaskState;
  onChange: (next: TaskState) => void;
}) {
  const set = <K extends keyof TaskState>(k: K, v: TaskState[K]) => onChange({ ...value, [k]: v });
  return (
    <div className="mt-3 space-y-3">
      <div className="flex flex-wrap items-center gap-2" role="radiogroup" aria-label="Keep, change or remove">
        {KCR.map((o) => (
          <Choice
            key={o.v}
            name={`${idPrefix}-kcr`}
            checked={value.kcr === o.v}
            onChange={() => set("kcr", value.kcr === o.v ? "" : o.v)}
          >
            {o.label}
          </Choice>
        ))}
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <label className="block">
          <span className={LABEL}>How often / which day</span>
          <input
            className={`${FIELD} mt-1`}
            value={value.frequency}
            maxLength={120}
            placeholder="daily, Mondays, monthly..."
            onChange={(e) => set("frequency", e.target.value)}
          />
        </label>
        <label className="block">
          <span className={LABEL}>{hoursUnit || "Hours"}</span>
          <input
            className={`${FIELD} mt-1`}
            inputMode="decimal"
            value={value.hours}
            placeholder="rough guess"
            onChange={(e) => set("hours", e.target.value.replace(/[^0-9.]/g, ""))}
          />
        </label>
        <label className="block">
          <span className={LABEL}>Tools used</span>
          <input
            className={`${FIELD} mt-1`}
            value={value.tools}
            maxLength={300}
            placeholder="email, Excel, phone..."
            onChange={(e) => set("tools", e.target.value)}
          />
        </label>
      </div>
      <div>
        <span className={LABEL}>Pain level (1 easy, 5 painful)</span>
        <div className="mt-1 flex flex-wrap gap-2" role="radiogroup" aria-label="Pain level">
          {[1, 2, 3, 4, 5].map((n) => (
            <Choice
              key={n}
              name={`${idPrefix}-pain`}
              checked={value.pain === n}
              onChange={() => set("pain", value.pain === n ? 0 : n)}
            >
              {n}
            </Choice>
          ))}
        </div>
      </div>
      <details open={value.note !== ""}>
        <summary className="cursor-pointer text-sm text-accent">Add a note</summary>
        <textarea
          className={`${FIELD} mt-2 min-h-20`}
          value={value.note}
          maxLength={2000}
          placeholder="What really happens, who does it, what goes wrong..."
          onChange={(e) => set("note", e.target.value)}
        />
      </details>
    </div>
  );
}

function SectionBlock({
  section,
  draft,
  update,
}: {
  section: PmwSection;
  draft: Draft;
  update: (fn: (d: Draft) => Draft) => void;
}) {
  const added = draft.added[section.id] ?? [];
  const slots = section.addedTaskSlots ?? 0;
  return (
    <section id={section.id} className="scroll-mt-24 border-t border-line pt-10">
      <h2 className="font-display text-3xl tracking-tight text-ink">{section.title}</h2>
      {section.intro ? <p className="mt-3 text-base leading-relaxed text-ink-2">{section.intro}</p> : null}
      {(section.groups ?? []).map((g, gi) => (
        <div key={gi} className="mt-8">
          {g.label ? (
            <h3 className="rounded-md bg-paper-2 px-4 py-2 text-sm font-semibold text-ink">{g.label}</h3>
          ) : null}
          <ol className="mt-4 space-y-6">
            {(g.tasks ?? []).map((t) => (
              <li key={t.id} className="rounded-md border border-line bg-paper px-4 py-4">
                <p className="text-base text-ink">{t.text}</p>
                <TaskFields
                  idPrefix={t.id}
                  hoursUnit={section.hoursUnit ?? ""}
                  value={draft.tasks[t.id] ?? emptyTask()}
                  onChange={(next) => update((d) => ({ ...d, tasks: { ...d.tasks, [t.id]: next } }))}
                />
              </li>
            ))}
          </ol>
        </div>
      ))}
      <div className="mt-8">
        <h3 className="text-sm font-semibold text-ink">Missing something? Add it.</h3>
        <ol className="mt-3 space-y-6">
          {added.map((row, i) => (
            <li key={i} className="rounded-md border border-dashed border-line-strong px-4 py-4">
              <input
                className={FIELD}
                value={row.text}
                maxLength={500}
                placeholder="Describe the task"
                onChange={(e) =>
                  update((d) => {
                    const rows = [...(d.added[section.id] ?? [])];
                    rows[i] = { ...rows[i], text: e.target.value };
                    return { ...d, added: { ...d.added, [section.id]: rows } };
                  })
                }
              />
              <TaskFields
                idPrefix={`${section.id}-x${i}`}
                hoursUnit={section.hoursUnit ?? ""}
                value={row}
                onChange={(next) =>
                  update((d) => {
                    const rows = [...(d.added[section.id] ?? [])];
                    rows[i] = { ...next, text: rows[i].text };
                    return { ...d, added: { ...d.added, [section.id]: rows } };
                  })
                }
              />
            </li>
          ))}
        </ol>
        {added.length < Math.max(slots, 1) * 5 ? (
          <button
            type="button"
            className="mt-3 rounded-md border border-line bg-canvas px-4 py-2 text-sm text-ink transition-colors hover:border-accent hover:text-accent"
            onClick={() =>
              update((d) => ({
                ...d,
                added: { ...d.added, [section.id]: [...(d.added[section.id] ?? []), { text: "", ...emptyTask() }] },
              }))
            }
          >
            + Add a task
          </button>
        ) : null}
      </div>
    </section>
  );
}

function ToolRow({
  name,
  asksProduct,
  value,
  onChange,
  idPrefix,
}: {
  name: React.ReactNode;
  asksProduct: boolean;
  value: ToolState;
  onChange: (t: ToolState) => void;
  idPrefix: string;
}) {
  const set = <K extends keyof ToolState>(k: K, v: ToolState[K]) => onChange({ ...value, [k]: v });
  return (
    <li className="rounded-md border border-line bg-paper px-4 py-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="text-base text-ink">{name}</div>
        <div className="flex gap-2" role="radiogroup" aria-label="Do you use it">
          {(["yes", "no"] as const).map((v) => (
            <Choice
              key={v}
              name={`${idPrefix}-uses`}
              checked={value.uses === v}
              onChange={() => set("uses", value.uses === v ? "" : v)}
            >
              {v === "yes" ? "Use it" : "Don't"}
            </Choice>
          ))}
        </div>
      </div>
      {value.uses !== "no" ? (
        <div className="mt-3 grid gap-3 sm:grid-cols-2">
          {asksProduct ? (
            <label className="block">
              <span className={LABEL}>Which product</span>
              <input
                className={`${FIELD} mt-1`}
                value={value.product}
                maxLength={120}
                onChange={(e) => set("product", e.target.value)}
              />
            </label>
          ) : null}
          <label className="block">
            <span className={LABEL}>What you use it for</span>
            <input
              className={`${FIELD} mt-1`}
              value={value.usedFor}
              maxLength={300}
              onChange={(e) => set("usedFor", e.target.value)}
            />
          </label>
          <label className="block">
            <span className={LABEL}>Hours per week</span>
            <input
              className={`${FIELD} mt-1`}
              inputMode="decimal"
              value={value.hours}
              onChange={(e) => set("hours", e.target.value.replace(/[^0-9.]/g, ""))}
            />
          </label>
          <label className="block sm:col-span-2">
            <span className={LABEL}>What frustrates you about it</span>
            <textarea
              className={`${FIELD} mt-1 min-h-16`}
              value={value.frustration}
              maxLength={1000}
              onChange={(e) => set("frustration", e.target.value)}
            />
          </label>
        </div>
      ) : null}
    </li>
  );
}

function Select({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: string[];
  onChange: (v: string) => void;
}) {
  return (
    <label className="block">
      <span className={LABEL}>{label}</span>
      <select className={`${FIELD} mt-1`} value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">Prefer not to say</option>
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
    </label>
  );
}

export function SurveyForm(props: { form: PmwForm; turnstileSiteKey: string }) {
  const test = isTestRun(useSearchParams());
  // Keyed on the lane: moving between the test link and the survey's
  // own link remounts the form, so one lane's draft is never shown in,
  // or saved under, the other's.
  return <SurveyFormBody key={test ? "test" : "real"} {...props} test={test} />;
}

function SurveyFormBody({ form, turnstileSiteKey, test }: { form: PmwForm; turnstileSiteKey: string; test: boolean }) {
  const router = useRouter();

  // Restored in the initializer rather than an effect. This component
  // renders on the client only (survey-loader.tsx), so localStorage
  // exists here and there is no server HTML to disagree with.
  const [saved] = useState(() => readSaved(form, test));
  const [draft, setDraft] = useState<Draft>(saved.draft);
  const [token, setToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  const honeypot = useRef<HTMLInputElement>(null);
  // The company is the one answer the form requires (FR-PMW-20). Its
  // problem is shown once the respondent has left the field or tried to
  // submit, not while they are still typing the first letters.
  const [companyTouched, setCompanyTouched] = useState(false);
  const companyField = useRef<HTMLInputElement>(null);
  const companyProblem = companyMessage(draft.profile.company);
  const showCompanyProblem = companyTouched && companyProblem !== "";

  useEffect(() => {
    try {
      localStorage.setItem(draftKey(form.formVersion, test), JSON.stringify({ draft, startedAt: saved.startedAt }));
    } catch {
      // A private window refuses storage. The form still works; the
      // draft just does not survive a reload.
    }
  }, [draft, form, saved.startedAt, test]);

  // A link to one section (/pm_workflow#weekly) cannot scroll on a fresh
  // load by itself: the browser looks for the anchor while the page is
  // still loading this client-only form, finds nothing, and gives up.
  // So the form looks for it once, as soon as it has rendered.
  useEffect(() => {
    let id = "";
    try {
      id = decodeURIComponent(window.location.hash.slice(1));
    } catch {
      return;
    }
    if (id) document.getElementById(id)?.scrollIntoView();
  }, []);

  const update = useCallback((fn: (d: Draft) => Draft) => setDraft((d) => fn(d)), []);
  const total = useMemo(() => splitTotal(draft), [draft]);
  const answered = useMemo(() => answeredCount(draft), [draft]);
  const opts = form.profileOptions ?? {};

  async function submit() {
    setError("");
    if (!draft.consent) {
      setError("Please tick the consent box at the top before submitting.");
      document.getElementById("consent")?.scrollIntoView({ behavior: "smooth" });
      return;
    }
    if (companyProblem !== "") {
      // Said at the button, where they are, and shown at the field,
      // where it is fixed. Focus moves there so a keyboard or a screen
      // reader lands on it too.
      setCompanyTouched(true);
      setError(`${companyProblem} The Company box is near the top, under "About you".`);
      document.getElementById("about")?.scrollIntoView({ behavior: "smooth" });
      companyField.current?.focus({ preventScroll: true });
      return;
    }
    setBusy(true);
    try {
      const req = buildRequest(form, draft, {
        startedAtMs: saved.startedAt,
        turnstileToken: token,
        website: honeypot.current?.value ?? "",
        synthetic: test,
      });
      const res = await pmWorkflowClient.submitPmWorkflow(req);
      try {
        localStorage.removeItem(draftKey(form.formVersion, test));
      } catch {
        // Nothing to clean up in a private window.
      }
      router.push(`/pm_workflow/thanks?id=${encodeURIComponent(res.respondentId)}${test ? "&test=1" : ""}`);
    } catch (e) {
      setError(
        e instanceof ConnectError
          ? e.rawMessage
          : "Something went wrong sending your answers. They are saved on this device; please try again.",
      );
      setAttempt((n) => n + 1);
      setBusy(false);
    }
  }

  return (
    <div className="mt-10 space-y-12">
      {test ? (
        <p role="status" className="rounded-md border border-accent px-4 py-3 text-sm text-accent">
          Test run. This response is stored as a test and kept apart from the real responses.
        </p>
      ) : null}
      <nav aria-label="Sections" className="flex flex-wrap gap-2 text-sm">
        {(form.sections ?? []).map((s) => (
          <a key={s.id} href={`#${s.id}`} className="rounded-md border border-line px-3 py-1 text-ink-2 hover:border-accent hover:text-accent">
            {s.title}
          </a>
        ))}
        <a href="#tools" className="rounded-md border border-line px-3 py-1 text-ink-2 hover:border-accent hover:text-accent">
          Tools
        </a>
        <a href="#time" className="rounded-md border border-line px-3 py-1 text-ink-2 hover:border-accent hover:text-accent">
          Your time
        </a>
        <a href="#questions" className="rounded-md border border-line px-3 py-1 text-ink-2 hover:border-accent hover:text-accent">
          Questions
        </a>
      </nav>

      <section id="consent" className="scroll-mt-24 rounded-md border border-line-strong bg-paper-2 px-5 py-5">
        <h2 className={LABEL}>How your answers are used</h2>
        <div className="mt-3 space-y-3 text-sm leading-relaxed text-ink-2">
          {(form.consentParagraphs ?? []).map((p, i) => (
            <p key={i}>{p}</p>
          ))}
        </div>
        <label className="mt-4 flex items-start gap-3 text-sm text-ink">
          <input
            type="checkbox"
            className="mt-1"
            checked={draft.consent}
            onChange={(e) => update((d) => ({ ...d, consent: e.target.checked }))}
          />
          <span>I have read this and agree to my answers being used this way.</span>
        </label>
      </section>

      <section id="about" className="scroll-mt-24">
        <h2 className="font-display text-3xl tracking-tight text-ink">About you</h2>
        <p className="mt-3 text-base text-ink-2">
          Your company is required. Everything else here is optional. Please do not give your own name.
        </p>
        <div className="mt-6 grid gap-4 sm:grid-cols-2">
          <div className="sm:col-span-2">
            <label htmlFor="pmw-company" className={LABEL}>
              {form.companyQuestion?.label || "Company"} <span className="text-signal normal-case">(required)</span>
            </label>
            <input
              id="pmw-company"
              ref={companyField}
              className={`${FIELD} mt-1 ${showCompanyProblem ? "border-signal" : ""}`}
              value={draft.profile.company}
              maxLength={form.companyQuestion?.maxLength ?? COMPANY_MAX_LENGTH}
              autoComplete="organization"
              autoCapitalize="words"
              spellCheck={false}
              required
              aria-required="true"
              aria-invalid={showCompanyProblem}
              aria-describedby={showCompanyProblem ? "pmw-company-help pmw-company-problem" : "pmw-company-help"}
              onChange={(e) => update((d) => ({ ...d, profile: { ...d.profile, company: e.target.value } }))}
              onBlur={() => setCompanyTouched(true)}
            />
            {form.companyQuestion?.help ? (
              <p id="pmw-company-help" className="mt-2 text-sm text-ink-3">
                {form.companyQuestion.help}
              </p>
            ) : null}
            {showCompanyProblem ? (
              <p id="pmw-company-problem" role="alert" className="mt-2 text-sm text-signal">
                {companyProblem}
              </p>
            ) : null}
          </div>
          <Select
            label="Role"
            value={draft.profile.role}
            options={opts.roles ?? []}
            onChange={(v) => update((d) => ({ ...d, profile: { ...d.profile, role: v } }))}
          />
          {draft.profile.role === "Other" ? (
            <label className="block">
              <span className={LABEL}>Your role</span>
              <input
                className={`${FIELD} mt-1`}
                value={draft.profile.roleOther}
                maxLength={80}
                onChange={(e) => update((d) => ({ ...d, profile: { ...d.profile, roleOther: e.target.value } }))}
              />
            </label>
          ) : null}
          <Select
            label="Firm size (people)"
            value={draft.profile.firmSize}
            options={opts.firmSizes ?? []}
            onChange={(v) => update((d) => ({ ...d, profile: { ...d.profile, firmSize: v } }))}
          />
          <Select
            label="Years as a PM"
            value={draft.profile.yearsPm}
            options={opts.yearsPm ?? []}
            onChange={(v) => update((d) => ({ ...d, profile: { ...d.profile, yearsPm: v } }))}
          />
          <Select
            label="Typical job size"
            value={draft.profile.jobSize}
            options={opts.jobSizes ?? []}
            onChange={(v) => update((d) => ({ ...d, profile: { ...d.profile, jobSize: v } }))}
          />
          <label className="block">
            <span className={LABEL}>Active jobs right now</span>
            <input
              className={`${FIELD} mt-1`}
              inputMode="numeric"
              value={draft.profile.activeJobs}
              onChange={(e) =>
                update((d) => ({ ...d, profile: { ...d.profile, activeJobs: e.target.value.replace(/\D/g, "").slice(0, 3) } }))
              }
            />
          </label>
          <label className="block">
            <span className={LABEL}>Typical job types</span>
            <input
              className={`${FIELD} mt-1`}
              value={draft.profile.jobTypes}
              maxLength={200}
              placeholder="industrial, healthcare, tenant fit-out..."
              onChange={(e) => update((d) => ({ ...d, profile: { ...d.profile, jobTypes: e.target.value } }))}
            />
          </label>
          <label className="block sm:col-span-2">
            <span className={LABEL}>Who supports you</span>
            <input
              className={`${FIELD} mt-1`}
              value={draft.profile.support}
              maxLength={200}
              placeholder="super, project engineer, APM, admin..."
              onChange={(e) => update((d) => ({ ...d, profile: { ...d.profile, support: e.target.value } }))}
            />
          </label>
        </div>
      </section>

      <section className="rounded-md border border-line bg-paper-2 px-5 py-4 text-sm leading-relaxed text-ink-2">
        <p className="text-ink">How to mark up each task</p>
        <ul className="mt-2 list-disc space-y-1 pl-5">
          <li>
            <strong className="text-ink">Keep</strong> if it is right as written, <strong className="text-ink">Change</strong> if it
            happens but differently (say how in a note), <strong className="text-ink">Remove</strong> if you don&apos;t do it.
          </li>
          <li>Hours are a rough guess. Skip anything you don&apos;t want to answer.</li>
          <li>Use &quot;Add a task&quot; for anything the draft missed.</li>
          <li>Your answers are saved on this device as you go, so you can come back later.</li>
        </ul>
      </section>

      {(form.sections ?? []).map((s) => (
        <SectionBlock key={s.id} section={s} draft={draft} update={update} />
      ))}

      <section id="tools" className="scroll-mt-24 border-t border-line pt-10">
        <h2 className="font-display text-3xl tracking-tight text-ink">Tools you use</h2>
        <p className="mt-3 text-base text-ink-2">Name the actual products where you can.</p>
        <ul className="mt-6 space-y-4">
          {(form.tools ?? []).map((t) => (
            <ToolRow
              key={t.id}
              idPrefix={t.id}
              name={t.name}
              asksProduct={!!t.asksProduct}
              value={draft.tools[t.id] ?? emptyTool()}
              onChange={(next) => update((d) => ({ ...d, tools: { ...d.tools, [t.id]: next } }))}
            />
          ))}
          {draft.addedTools.map((t, i) => (
            <ToolRow
              key={`x${i}`}
              idPrefix={`tx${i}`}
              asksProduct={false}
              name={
                <input
                  className={FIELD}
                  value={t.name}
                  maxLength={120}
                  placeholder="Tool name"
                  onChange={(e) =>
                    update((d) => {
                      const rows = [...d.addedTools];
                      rows[i] = { ...rows[i], name: e.target.value };
                      return { ...d, addedTools: rows };
                    })
                  }
                />
              }
              value={t}
              onChange={(next) =>
                update((d) => {
                  const rows = [...d.addedTools];
                  rows[i] = { ...next, name: rows[i].name };
                  return { ...d, addedTools: rows };
                })
              }
            />
          ))}
        </ul>
        {draft.addedTools.length < 10 ? (
          <button
            type="button"
            className="mt-3 rounded-md border border-line bg-canvas px-4 py-2 text-sm text-ink transition-colors hover:border-accent hover:text-accent"
            onClick={() => update((d) => ({ ...d, addedTools: [...d.addedTools, { name: "", ...emptyTool() }] }))}
          >
            + Add a tool
          </button>
        ) : null}
      </section>

      <section id="time" className="scroll-mt-24 border-t border-line pt-10">
        <h2 className="font-display text-3xl tracking-tight text-ink">Where your time goes</h2>
        <p className="mt-3 text-base text-ink-2">A rough split of a typical week. Ballpark numbers are fine.</p>
        <div className="mt-6 space-y-3">
          {(form.timeSplits ?? []).map((s) => (
            <label key={s.id} className="flex items-center justify-between gap-4 border-b border-line pb-3">
              <span className="text-base text-ink">
                {s.name}
                {s.name === "Other" ? (
                  <input
                    className={`${FIELD} mt-2`}
                    value={draft.splitOther}
                    maxLength={120}
                    placeholder="What is it?"
                    onChange={(e) => update((d) => ({ ...d, splitOther: e.target.value }))}
                  />
                ) : null}
              </span>
              <span className="flex items-center gap-2">
                <input
                  className={`${FIELD.replace("w-full", "w-20")} text-right`}
                  inputMode="numeric"
                  value={draft.split[s.id] ?? ""}
                  onChange={(e) =>
                    update((d) => ({ ...d, split: { ...d.split, [s.id]: e.target.value.replace(/\D/g, "").slice(0, 3) } }))
                  }
                />
                <span className="text-sm text-ink-3">%</span>
              </span>
            </label>
          ))}
          <p className={`text-right text-sm ${total === 100 || total === 0 ? "text-ink-3" : "text-signal"}`}>
            Total: {total}%{total !== 100 && total !== 0 ? " (aim for about 100)" : ""}
          </p>
        </div>
      </section>

      <section id="questions" className="scroll-mt-24 border-t border-line pt-10">
        <h2 className="font-display text-3xl tracking-tight text-ink">A few open questions</h2>
        <div className="mt-6 space-y-6">
          {(form.questions ?? []).map((q, i) => (
            <label key={q.id} className="block">
              <span className="text-base text-ink">
                {i + 1}. {q.text}
              </span>
              <textarea
                className={`${FIELD} mt-2 min-h-24`}
                value={draft.open[q.id] ?? ""}
                maxLength={5000}
                onChange={(e) => update((d) => ({ ...d, open: { ...d.open, [q.id]: e.target.value } }))}
              />
            </label>
          ))}
          <label className="block">
            <span className="text-base text-ink">Anything else?</span>
            <textarea
              className={`${FIELD} mt-2 min-h-24`}
              value={draft.notes}
              maxLength={10000}
              onChange={(e) => update((d) => ({ ...d, notes: e.target.value }))}
            />
          </label>
        </div>
      </section>

      {form.collectContact ? (
        <section className="rounded-md border border-line bg-paper-2 px-5 py-4">
          <h2 className={LABEL}>Optional: follow up</h2>
          <p className="mt-2 text-sm leading-relaxed text-ink-2">
            Leave an email only if you are open to a short follow-up conversation or want a summary of the results. It is
            stored separately from your answers and never appears in any dataset.
          </p>
          <input
            type="email"
            className={`${FIELD} mt-3`}
            value={draft.email}
            maxLength={200}
            placeholder="you@example.com"
            onChange={(e) => update((d) => ({ ...d, email: e.target.value }))}
          />
          <label className="mt-3 flex items-start gap-3 text-sm text-ink-2">
            <input
              type="checkbox"
              className="mt-1"
              checked={draft.followup}
              onChange={(e) => update((d) => ({ ...d, followup: e.target.checked }))}
            />
            <span>I&apos;m open to a 20 minute follow-up conversation.</span>
          </label>
        </section>
      ) : null}

      {/* Honeypot: hidden from people and from assistive tech. */}
      <div aria-hidden="true" className="absolute -left-[9999px] h-0 w-0 overflow-hidden">
        <label>
          Website
          <input ref={honeypot} name="website" tabIndex={-1} autoComplete="off" />
        </label>
      </div>

      <section className="border-t border-line pt-10">
        <p className="text-sm text-ink-3">
          {answered} task{answered === 1 ? "" : "s"} marked up. You can submit with as much or as little as you like.
        </p>
        {/* Not on the test link (owner's decision, 2026-12-15), so a test
            run goes end to end for a person or an agent, which cannot
            pass the check. The api lets a run without a token through
            capped per address (FR-PMW-14). To test the check itself,
            answer through the survey's own link and mark the response
            as a test run in the console afterwards. */}
        {test ? null : (
          <div className="mt-4">
            <Turnstile siteKey={turnstileSiteKey} action="pm-workflow" resetOn={attempt} onToken={setToken} />
          </div>
        )}
        {error ? <p className="mt-4 text-sm text-signal">{error}</p> : null}
        <button
          type="button"
          disabled={busy}
          onClick={submit}
          className="mt-6 rounded-md bg-accent px-8 py-3 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase disabled:opacity-50"
        >
          {busy ? "Sending..." : "Submit my answers"}
        </button>
      </section>
    </div>
  );
}

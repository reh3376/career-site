import { cleanCompany } from "./company";
import type { Draft, PmwForm, TaskState, ToolState } from "./form-types";

// Turns the form's draft into SubmitPmWorkflow's request.
//
// Pure, so it is tested without rendering anything. Untouched rows are
// left out rather than sent empty; the api drops empty rows anyway, and
// a smaller request is a smaller thing to get wrong.

const num = (s: string): number | undefined => {
  const t = s.trim();
  if (t === "") return undefined;
  const n = Number(t);
  return Number.isFinite(n) && n >= 0 ? n : undefined;
};

const taskAnswer = (taskId: string, t: TaskState) => ({
  taskId,
  kcr: t.kcr,
  frequency: t.frequency.trim(),
  hours: num(t.hours),
  tools: t.tools.trim(),
  pain: t.pain,
  note: t.note.trim(),
});

const touchedTask = (t: TaskState) =>
  t.kcr !== "" || t.pain > 0 || [t.frequency, t.hours, t.tools, t.note].some((v) => v.trim() !== "");

const toolAnswer = (toolId: string, name: string, t: ToolState) => ({
  toolId,
  name,
  uses: t.uses,
  product: t.product.trim(),
  usedFor: t.usedFor.trim(),
  hours: num(t.hours),
  frustration: t.frustration.trim(),
});

const touchedTool = (t: ToolState) =>
  t.uses !== "" || [t.product, t.usedFor, t.hours, t.frustration].some((v) => v.trim() !== "");

export function buildRequest(
  form: PmwForm,
  d: Draft,
  extra: { startedAtMs: number; turnstileToken: string; website: string; synthetic: boolean },
) {
  const activeJobs = num(d.profile.activeJobs);
  return {
    consent: d.consent,
    formVersion: form.formVersion,
    consentVersion: form.consentVersion,
    profile: {
      // Cleaned as the api will store it. The api checks it again and
      // works out the grouping key; nothing here is trusted for either.
      company: cleanCompany(d.profile.company ?? ""),
      role: d.profile.role,
      roleOther: d.profile.role === "Other" ? d.profile.roleOther.trim() : "",
      firmSize: d.profile.firmSize,
      yearsPm: d.profile.yearsPm,
      activeJobs: activeJobs === undefined ? undefined : Math.round(activeJobs),
      jobSize: d.profile.jobSize,
      jobTypes: d.profile.jobTypes.trim(),
      support: d.profile.support.trim(),
    },
    taskAnswers: Object.entries(d.tasks)
      .filter(([, t]) => touchedTask(t))
      .map(([id, t]) => taskAnswer(id, t)),
    addedTasks: Object.entries(d.added).flatMap(([sectionId, rows]) =>
      rows
        .filter((r) => r.text.trim() !== "")
        .map((r) => ({ sectionId, text: r.text.trim(), answer: taskAnswer("", r) })),
    ),
    toolAnswers: [
      ...Object.entries(d.tools)
        .filter(([, t]) => touchedTool(t))
        .map(([id, t]) => toolAnswer(id, "", t)),
      ...d.addedTools.filter((t) => t.name.trim() !== "").map((t) => toolAnswer("", t.name.trim(), t)),
    ],
    timeSplits: Object.entries(d.split)
      .map(([splitId, v]) => ({ splitId, percent: Math.round(num(v) ?? 0) }))
      .filter((s) => s.percent > 0),
    timeSplitOther: d.splitOther.trim(),
    openAnswers: Object.entries(d.open)
      .filter(([, v]) => v.trim() !== "")
      .map(([questionId, text]) => ({ questionId, text: text.trim() })),
    notes: d.notes.trim(),
    contactEmail: form.collectContact ? d.email.trim() : "",
    wantsFollowup: form.collectContact ? d.followup && d.email.trim() !== "" : false,
    turnstileToken: extra.turnstileToken,
    startedAtMs: BigInt(extra.startedAtMs),
    website: extra.website,
    synthetic: extra.synthetic,
  };
}

export function splitTotal(d: Draft): number {
  return Object.values(d.split).reduce((sum, v) => sum + (num(v) ?? 0), 0);
}

export function answeredCount(d: Draft): number {
  return (
    Object.values(d.tasks).filter(touchedTask).length +
    Object.values(d.added).flat().filter((r) => r.text.trim() !== "").length
  );
}

import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

import { setPmwReviewAction, withdrawPmwAction } from "../actions";
import { RespondentCsv } from "../downloads";
import { STATUS_LABEL, minutes, type PmwSummary } from "../types";

export const metadata: Metadata = { title: "Admin · PM workflow response" };

type TaskAnswer = { kcr?: string; frequency?: string; hours?: number; tools?: string; pain?: number; note?: string };
type Detail = {
  summary?: PmwSummary;
  profile?: Record<string, string | number | undefined>;
  tasks?: { taskId: string; sectionId?: string; taskText?: string; added?: boolean; answer?: TaskAnswer }[];
  tools?: { toolId?: string; name?: string; uses?: string; product?: string; usedFor?: string; hours?: number; frustration?: string }[];
  timeSplits?: { splitId: string; percent?: number }[];
  timeSplitOther?: string;
  openAnswers?: { questionId: string; text?: string }[];
  notes?: string;
  reviewNote?: string;
  history?: { status?: string; reason?: string; note?: string; createdAt?: string; reviewerEmail?: string }[];
  contactEmail?: string;
  wantsFollowup?: boolean;
  consentVersion?: string;
};

const H2 = "mt-10 font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase";
const FIELD = "rounded-md border border-line bg-canvas px-3 py-2 text-sm text-ink";

export default async function PmwResponse({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const cookie = await getSessionCookie();
  if (!cookie) notFound();
  const r = await callApi({
    path: "/api/career.v1.PmWorkflowService/GetPmWorkflowResponse",
    body: { respondentId: id },
    cookie,
  });
  if (!r.ok) notFound();
  const d = (await r.json()) as Detail;
  const s = d.summary ?? { respondentId: id };

  return (
    <>
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">
        <Link href="/admin/pm-workflow" className="text-accent no-underline">
          PM workflow
        </Link>{" "}
        / response
      </p>
      <h1 className="font-display mt-3 font-mono text-3xl tracking-tight text-ink">{s.respondentId}</h1>
      <p className="mt-3 text-sm text-ink-2">
        Submitted {s.submittedAt?.replace("T", " ").slice(0, 16)} UTC · form {s.formVersion} · consent {d.consentVersion} ·{" "}
        {minutes(s.secondsToComplete)} · {STATUS_LABEL[s.reviewStatus ?? ""]}
        {s.reviewReason ? ` (${s.reviewReason})` : ""}
        {s.synthetic ? " · synthetic" : ""}
      </p>

      <form action={setPmwReviewAction} className="mt-8 rounded-md border border-line-strong bg-paper-2 px-5 py-5">
        <input type="hidden" name="respondent_id" value={s.respondentId} />
        <h2 className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Curate</h2>
        <div className="mt-3 grid gap-3 sm:grid-cols-3">
          <select name="status" defaultValue={s.reviewStatus ?? ""} className={FIELD}>
            <option value="">Not reviewed</option>
            <option value="accepted">Accepted (curated)</option>
            <option value="hold">Hold</option>
            <option value="excluded">Excluded</option>
          </select>
          <select name="reason" defaultValue={s.reviewReason ?? ""} className={FIELD}>
            <option value="">Reason (for excluded)</option>
            <option value="duplicate">Duplicate</option>
            <option value="spam">Spam</option>
            <option value="off_topic">Off topic</option>
            <option value="identifying_content">Identifying content</option>
            <option value="other">Other</option>
          </select>
          <input name="note" defaultValue={d.reviewNote ?? ""} placeholder="Note (never exported)" className={FIELD} />
        </div>
        <button
          type="submit"
          className="mt-4 rounded-md bg-accent px-6 py-2 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase"
        >
          Save judgement
        </button>
        {(d.history ?? []).length > 0 ? (
          <ul className="mt-5 space-y-1 text-sm text-ink-2">
            {(d.history ?? []).map((h, i) => (
              <li key={i}>
                {h.createdAt?.replace("T", " ").slice(0, 16)} · {STATUS_LABEL[h.status ?? ""]}
                {h.reason ? ` (${h.reason})` : ""} · {h.reviewerEmail}
                {h.note ? ` · ${h.note}` : ""}
              </li>
            ))}
          </ul>
        ) : null}
      </form>

      {d.contactEmail ? (
        <p className="mt-6 text-sm text-ink-2">
          Follow-up contact: <span className="font-mono">{d.contactEmail}</span>
          {d.wantsFollowup ? " · open to a conversation" : ""}. Stored apart from the answers; never exported.
        </p>
      ) : null}

      <h2 className={H2}>About them</h2>
      <dl className="mt-3 grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
        {Object.entries(d.profile ?? {})
          .filter(([, v]) => v !== "" && v !== undefined)
          .map(([k, v]) => (
            <div key={k}>
              <dt className="inline text-ink-3">{k}: </dt>
              <dd className="inline text-ink">{String(v)}</dd>
            </div>
          ))}
      </dl>

      <h2 className={H2}>Tasks ({(d.tasks ?? []).length})</h2>
      <table className="mt-3 w-full text-left text-sm">
        <thead className="text-ink-3">
          <tr>
            <th className="py-1">Task</th>
            <th>K/C/R</th>
            <th>How often</th>
            <th>Hours</th>
            <th>Tools</th>
            <th>Pain</th>
          </tr>
        </thead>
        <tbody>
          {(d.tasks ?? []).map((t) => (
            <tr key={t.taskId} className="border-t border-line align-top">
              <td className="py-2 pr-3">
                <span className="font-mono text-ink-3">{t.taskId}</span> {t.taskText}
                {t.added ? <span className="ml-1 text-accent">(added)</span> : null}
                {t.answer?.note ? <p className="mt-1 text-ink-2">Note: {t.answer.note}</p> : null}
              </td>
              <td>{t.answer?.kcr}</td>
              <td>{t.answer?.frequency}</td>
              <td>{t.answer?.hours ?? ""}</td>
              <td>{t.answer?.tools}</td>
              <td>{t.answer?.pain || ""}</td>
            </tr>
          ))}
        </tbody>
      </table>

      <h2 className={H2}>Tools</h2>
      <ul className="mt-3 space-y-1 text-sm text-ink-2">
        {(d.tools ?? []).map((t) => (
          <li key={t.toolId}>
            <span className="text-ink">{t.name}</span>: {t.uses}
            {t.product ? ` · ${t.product}` : ""}
            {t.usedFor ? ` · ${t.usedFor}` : ""}
            {t.hours !== undefined ? ` · ${t.hours} h/wk` : ""}
            {t.frustration ? ` · ${t.frustration}` : ""}
          </li>
        ))}
      </ul>

      <h2 className={H2}>Time split</h2>
      <p className="mt-3 text-sm text-ink-2">
        {(d.timeSplits ?? []).map((t) => `${t.splitId} ${t.percent ?? 0}%`).join(" · ")}
        {d.timeSplitOther ? ` · Other = ${d.timeSplitOther}` : ""}
      </p>

      <h2 className={H2}>Open answers</h2>
      <dl className="mt-3 space-y-3 text-sm">
        {(d.openAnswers ?? []).map((o) => (
          <div key={o.questionId}>
            <dt className="font-mono text-ink-3">{o.questionId}</dt>
            <dd className="whitespace-pre-wrap text-ink">{o.text}</dd>
          </div>
        ))}
        {d.notes ? (
          <div>
            <dt className="font-mono text-ink-3">Notes</dt>
            <dd className="whitespace-pre-wrap text-ink">{d.notes}</dd>
          </div>
        ) : null}
      </dl>

      <div className="mt-12 rounded-md border border-line bg-paper-2 px-5 py-5">
        <h2 className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Their data</h2>
        <p className="mt-2 text-sm text-ink-2">
          Every answer in this response as one CSV, in the form&apos;s order and keyed on user_id, whatever its review
          status. The follow-up email and your notes are never in it.
        </p>
        <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-3">
          <RespondentCsv id={s.respondentId} synthetic={Boolean(s.synthetic)} />
          {s.synthetic ? null : (
            <Link
              href={`/admin/pm-workflow/export?dataset=answers&scope=everything&ids=${s.respondentId}`}
              className="text-sm text-accent"
            >
              Choose columns and rows
            </Link>
          )}
        </div>
      </div>

      <form action={withdrawPmwAction} className="mt-12 rounded-md border border-signal px-5 py-5">
        <input type="hidden" name="respondent_id" value={s.respondentId} />
        <h2 className="font-mono text-[11px] tracking-[0.14em] text-signal uppercase">Withdraw on request</h2>
        <p className="mt-2 text-sm text-ink-2">
          Deletes this response and every answer in it, leaving only a tombstone with the id and date. Use it when the
          respondent asks. This cannot be undone.
        </p>
        <input name="note" placeholder="How the request arrived" className={`${FIELD} mt-3 w-full`} />
        <label className="mt-3 flex items-center gap-2 text-sm text-ink">
          <input type="checkbox" name="confirm" /> Yes, delete it
        </label>
        <button type="submit" className="mt-3 rounded-md border border-signal px-6 py-2 text-sm text-signal">
          Withdraw response
        </button>
      </form>
    </>
  );
}

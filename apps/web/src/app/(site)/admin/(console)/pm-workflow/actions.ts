"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

const SVC = "/api/career.v1.PmWorkflowService";

// Records a curation judgement. The api appends it to the history and
// returns the new verdict; the page reloads to show both.
export async function setPmwReviewAction(formData: FormData): Promise<void> {
  const cookie = await getSessionCookie();
  if (!cookie) return;
  const id = String(formData.get("respondent_id") ?? "");
  const status = String(formData.get("status") ?? "");
  await callApi({
    path: `${SVC}/SetPmWorkflowReview`,
    body: {
      respondentId: id,
      status,
      reason: status === "excluded" ? String(formData.get("reason") ?? "") : "",
      note: String(formData.get("note") ?? ""),
    },
    cookie,
  });
  revalidatePath("/admin/pm-workflow");
  revalidatePath(`/admin/pm-workflow/${id}`);
}

// Marks a response as a test run (test=1) or back as a real response.
// A test run leaves every real list, scope and dataset; the change is
// kept in its history, with the note.
export async function setPmwTestAction(formData: FormData): Promise<void> {
  const cookie = await getSessionCookie();
  if (!cookie) return;
  const id = String(formData.get("respondent_id") ?? "");
  await callApi({
    path: `${SVC}/SetPmWorkflowTest`,
    body: { respondentId: id, test: formData.get("test") === "1", note: String(formData.get("note") ?? "") },
    cookie,
  });
  revalidatePath("/admin/pm-workflow");
  revalidatePath(`/admin/pm-workflow/${id}`);
}

// Corrects the company a response was given under (FR-PMW-20), to join
// two spellings the grouping rule keeps apart or to fix a typo. The api
// holds the name to the survey's own rule and works the key out again.
// A name it refuses comes back to the page as the reason, since a
// correction that silently did nothing would look like one that worked.
export async function setPmwCompanyAction(formData: FormData): Promise<void> {
  const cookie = await getSessionCookie();
  if (!cookie) return;
  const id = String(formData.get("respondent_id") ?? "");
  const r = await callApi({
    path: `${SVC}/SetPmWorkflowCompany`,
    body: { respondentId: id, company: String(formData.get("company") ?? ""), note: String(formData.get("note") ?? "") },
    cookie,
  });
  revalidatePath("/admin/pm-workflow");
  revalidatePath(`/admin/pm-workflow/${id}`);
  if (!r.ok) {
    const body = (await r.json().catch(() => ({}))) as { message?: string };
    const why = body.message ?? `The change was not saved (${r.status}).`;
    redirect(`/admin/pm-workflow/${encodeURIComponent(id)}?company_error=${encodeURIComponent(why)}#company`);
  }
  redirect(`/admin/pm-workflow/${encodeURIComponent(id)}#company`);
}

// Deletes a response because its respondent asked. Needs the confirm
// box ticked: this is the one irreversible action on the page.
export async function withdrawPmwAction(formData: FormData): Promise<void> {
  const cookie = await getSessionCookie();
  if (!cookie || formData.get("confirm") !== "on") return;
  await callApi({
    path: `${SVC}/WithdrawPmWorkflowResponse`,
    body: { respondentId: String(formData.get("respondent_id") ?? ""), note: String(formData.get("note") ?? "") },
    cookie,
  });
  revalidatePath("/admin/pm-workflow");
  redirect("/admin/pm-workflow");
}

export type PmwExport = { filename: string; contentType: string; content: string; rows: number; respondents: number };

// Returns the bytes; export.tsx turns them into a download, as the
// decision test's export does.
export async function exportPmwAction(
  dataset: string,
  scope: string,
  respondentIds: string[],
): Promise<PmwExport | { error: string }> {
  const cookie = await getSessionCookie();
  if (!cookie) return { error: "Not signed in." };
  const r = await callApi({ path: `${SVC}/ExportPmWorkflowDataset`, body: { dataset, scope, respondentIds }, cookie });
  if (!r.ok) {
    const body = (await r.json().catch(() => ({}))) as { message?: string };
    return { error: body.message ?? `The export failed (${r.status}).` };
  }
  const b = (await r.json()) as Partial<PmwExport>;
  return {
    filename: b.filename ?? `pm-workflow-${dataset}.csv`,
    contentType: b.contentType ?? "text/csv",
    content: b.content ?? "",
    rows: b.rows ?? 0,
    respondents: b.respondents ?? 0,
  };
}

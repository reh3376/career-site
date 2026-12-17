import { describe, expect, it } from "vitest";

import { answeredCount, buildRequest, splitTotal } from "./build-request";
import { emptyDraft, emptyTask, emptyTool, type PmwForm } from "./form-types";

const form: PmwForm = { formVersion: "v1", consentVersion: "c1", collectContact: false };
const extra = { startedAtMs: 1_700_000_000_000, turnstileToken: "t", website: "", synthetic: false };

describe("buildRequest", () => {
  it("sends only touched rows and parses numbers", () => {
    const d = emptyDraft();
    d.consent = true;
    d.tasks.W01 = { ...emptyTask(), kcr: "change", hours: "2.5", note: "  Tuesdays  " };
    d.tasks.W02 = emptyTask();
    d.added.weekly = [{ ...emptyTask(), text: "Safety stand-down", kcr: "keep" }, { ...emptyTask(), text: "  " }];
    d.tools.T04 = { ...emptyTool(), uses: "yes", product: "P6" };
    d.tools.T05 = emptyTool();
    d.split = { S1: "40", S2: "", S3: "abc" };
    d.open = { Q1: "Pay apps", Q2: "   " };
    const r = buildRequest(form, d, extra);
    expect(r.taskAnswers).toEqual([
      { taskId: "W01", kcr: "change", frequency: "", hours: 2.5, tools: "", pain: 0, note: "Tuesdays" },
    ]);
    expect(r.addedTasks).toHaveLength(1);
    expect(r.addedTasks[0].sectionId).toBe("weekly");
    expect(r.toolAnswers.map((t) => t.toolId)).toEqual(["T04"]);
    expect(r.timeSplits).toEqual([{ splitId: "S1", percent: 40 }]);
    expect(r.openAnswers).toEqual([{ questionId: "Q1", text: "Pay apps" }]);
    expect(r.startedAtMs).toBe(BigInt(extra.startedAtMs));
  });

  it("never sends an email when the form does not collect one", () => {
    const d = emptyDraft();
    d.email = "pm@example.com";
    d.followup = true;
    const r = buildRequest(form, d, extra);
    expect(r.contactEmail).toBe("");
    expect(r.wantsFollowup).toBe(false);
    const r2 = buildRequest({ ...form, collectContact: true }, d, extra);
    expect(r2.contactEmail).toBe("pm@example.com");
    expect(r2.wantsFollowup).toBe(true);
  });

  it("sends the company cleaned, as the api will store it", () => {
    const d = emptyDraft();
    d.profile.company = "  The   Northfield\u00a0Builders \n Co. ";
    expect(buildRequest(form, d, extra).profile.company).toBe("The Northfield Builders Co.");
    // A draft saved before the question existed has no company at all.
    const old = emptyDraft();
    delete (old.profile as Partial<typeof old.profile>).company;
    expect(buildRequest(form, old, extra).profile.company).toBe("");
  });

  it("drops role_other unless the role is Other", () => {
    const d = emptyDraft();
    d.profile.role = "Project manager";
    d.profile.roleOther = "x";
    expect(buildRequest(form, d, extra).profile.roleOther).toBe("");
  });
});

describe("counters", () => {
  it("totals the split and counts answered tasks", () => {
    const d = emptyDraft();
    d.split = { S1: "60", S2: "30" };
    d.tasks.D01 = { ...emptyTask(), pain: 3 };
    d.added.daily = [{ ...emptyTask(), text: "x" }];
    expect(splitTotal(d)).toBe(90);
    expect(answeredCount(d)).toBe(2);
  });
});

import { describe, expect, it } from "vitest";

import { draftKey, isTestRun, testSuffix } from "./test-run";

describe("the survey's test link", () => {
  it("is ?test=1, or ?synthetic=1 as agents were first given it", () => {
    expect(isTestRun(new URLSearchParams("test=1"))).toBe(true);
    expect(isTestRun(new URLSearchParams("synthetic=1"))).toBe(true);
    expect(isTestRun(new URLSearchParams("id=pmw_abcdefgh2345&test=1"))).toBe(true);
  });

  it("is nothing else: a real respondent's link never stores a test", () => {
    for (const q of ["", "test=0", "test=true", "test=", "synthetic=yes", "TEST=1"]) {
      expect(isTestRun(new URLSearchParams(q)), q).toBe(false);
    }
  });
});

describe("the saved draft", () => {
  it("is kept apart for the test link, per form version", () => {
    expect(draftKey("pmw-2026-12-15.3", true)).not.toBe(draftKey("pmw-2026-12-15.3", false));
    expect(draftKey("pmw-2026-12-15.3", true)).not.toBe(draftKey("pmw-2026-12-15.4", true));
  });

  it("stays where it always was for a real respondent, so a draft in progress is not lost", () => {
    expect(draftKey("pmw-2026-12-15.3", false)).toBe("pmw-draft:pmw-2026-12-15.3");
  });
});

describe("the survey's own links", () => {
  it("stay on the test link, and add nothing to a real respondent's", () => {
    expect(`/pm_workflow/contact${testSuffix(true)}`).toBe("/pm_workflow/contact?test=1");
    expect(`/pm_workflow/contact?id=pmw_abcdefgh2345${testSuffix(true, "&")}`).toBe(
      "/pm_workflow/contact?id=pmw_abcdefgh2345&test=1",
    );
    expect(testSuffix(false)).toBe("");
    expect(testSuffix(false, "&")).toBe("");
    // What the link makes is what the page reads.
    expect(isTestRun(new URLSearchParams(testSuffix(true).slice(1)))).toBe(true);
  });
});

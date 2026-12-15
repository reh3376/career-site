import { describe, expect, it } from "vitest";

import { isTestRun } from "./test-run";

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

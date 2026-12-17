import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

import { COMPANY_MESSAGES, checkCompany, cleanCompany, companyKey, companyMessage } from "./company";

// The shared cases (FSD FR-PMW-20). The api's rule runs this same file
// (services/api/internal/pmworkflow/company_test.go), so a name the
// browser accepts and the api refuses, or the other way round, or told
// to the respondent in different words, fails a build on one side.
const VECTORS = path.join(
  process.cwd(),
  "..",
  "..",
  "services",
  "api",
  "internal",
  "pmworkflow",
  "testdata",
  "company_vectors.json",
);

type Vectors = {
  messages: Record<string, string>;
  cases: { in: string; name: string; key: string; problem: string }[];
};

const vectors = JSON.parse(fs.readFileSync(VECTORS, "utf8")) as Vectors;

describe("the company rule", () => {
  it("reads the shared cases", () => {
    expect(vectors.cases.length).toBeGreaterThanOrEqual(60);
  });

  it("agrees with the api on every shared case", () => {
    const wrong: string[] = [];
    for (const c of vectors.cases) {
      const got = checkCompany(c.in);
      if (got.name !== c.name || got.key !== c.key || got.problem !== c.problem) {
        wrong.push(`${JSON.stringify(c.in)}: got ${JSON.stringify(got)}, want ${JSON.stringify(c)}`);
      }
    }
    expect(wrong).toEqual([]);
  });

  it("tells the respondent what the api would", () => {
    expect(COMPANY_MESSAGES).toEqual(vectors.messages);
    expect(companyMessage("Northfield Builders")).toBe("");
    expect(companyMessage("")).toBe(vectors.messages.required);
    expect(companyMessage("n/a")).toBe(vectors.messages.non_answer);
  });

  it("groups spellings of one company and keeps companies apart", () => {
    const one = ["Northfield Builders", "NORTHFIELD BUILDERS, INC.", "The Northfield Builders Co.", "Northfield-Builders LLC"];
    expect(new Set(one.map(companyKey))).toEqual(new Set(["northfield-builders"]));
    const apart = ["Northfield Builders", "Northfield Building", "Northfield", "Southfield Builders"];
    expect(new Set(apart.map(companyKey)).size).toBe(apart.length);
  });

  it("cleans without changing a letter or its case", () => {
    expect(cleanCompany("  The   Northfield\u00a0Builders \n Co. ")).toBe("The Northfield Builders Co.");
    expect(cleanCompany("O\u2019Malley \u2013 Sons")).toBe("O'Malley - Sons");
  });
});

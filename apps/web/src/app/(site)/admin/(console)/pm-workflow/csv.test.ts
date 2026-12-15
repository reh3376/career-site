import { describe, expect, it } from "vitest";

import {
  distinctValues,
  emptyColumns,
  filterRows,
  matches,
  project,
  respondentCount,
  toCsv,
  type DatasetTable,
} from "./csv";

// The builder's file must agree with the server's: same quoting, same
// line endings, same cells. These cases are encoding/csv's own rules.
describe("toCsv", () => {
  it("quotes as Go's encoding/csv does", () => {
    const out = toCsv(
      ["user_id", "note"],
      [
        ["pmw_a", "plain"],
        ["pmw_b", "has, comma"],
        ["pmw_c", 'says "hi"'],
        ["pmw_d", "two\nlines"],
        ["pmw_e", " leading space"],
        ["pmw_f", ""],
        ["pmw_g", "\\."],
        ["pmw_h", "'=SUM(A1)"],
        ["pmw_i", "\u00a0no-break space first"],
        ["pmw_j", "\ufeffbyte order mark first"],
      ],
    );
    expect(out).toBe(
      [
        "user_id,note",
        "pmw_a,plain",
        'pmw_b,"has, comma"',
        'pmw_c,"says ""hi"""',
        'pmw_d,"two\nlines"',
        'pmw_e," leading space"',
        "pmw_f,",
        'pmw_g,"\\."',
        "pmw_h,'=SUM(A1)",
        'pmw_i,"\u00a0no-break space first"',
        // Go's unicode.IsSpace says no to U+FEFF, so no quotes.
        "pmw_j,\ufeffbyte order mark first",
        "",
      ].join("\n"),
    );
  });

  it("adds a byte order mark only when asked", () => {
    expect(toCsv(["a"], [], { bom: true })).toBe("\ufeffa\n");
    expect(toCsv(["a"], [])).toBe("a\n");
  });
});

const table: DatasetTable = {
  columns: ["user_id", "part", "item_id", "kcr", "percent", "note"],
  rows: [
    ["pmw_a", "task", "D01", "keep", "", "Fine"],
    ["pmw_a", "task", "D02", "change", "", ""],
    ["pmw_a", "time_split", "S1", "", "40", ""],
    ["pmw_b", "task", "D01", "remove", "", "Never"],
  ],
  respondents: 2,
};

describe("row filters", () => {
  it("keeps by substring in any case, or by exact value", () => {
    expect(matches("Change", "chan")).toBe(true);
    expect(matches("change", "=chang")).toBe(false);
    expect(matches("change", "=change")).toBe(true);
  });

  it("leaves out by substring or by exact value", () => {
    expect(matches("Change", "!chan")).toBe(false);
    expect(matches("keep", "!chan")).toBe(true);
    expect(matches("keep", "!=keep")).toBe(false);
    expect(matches("keeps", "!=keep")).toBe(true);
  });

  it("finds blank and non-blank cells", () => {
    expect(matches("", "=")).toBe(true);
    expect(matches("x", "=")).toBe(false);
    expect(matches("", "!=")).toBe(false);
    expect(matches("x", "!=")).toBe(true);
  });

  it("returns the positions passing every filter, in table order", () => {
    expect(filterRows(table, { part: "=task", note: "!=" })).toEqual([0, 3]);
    expect(filterRows(table, { part: "", missing: "x" })).toEqual([0, 1, 2, 3]);
  });
});

describe("the file", () => {
  it("carries the kept columns in the dataset's own order", () => {
    expect(project(table, new Set(["note", "user_id"]), [3, 0])).toEqual({
      columns: ["user_id", "note"],
      rows: [
        ["pmw_b", "Never"],
        ["pmw_a", "Fine"],
      ],
    });
  });

  it("is the server's file when nothing is left out", () => {
    const all = project(table, new Set(table.columns), [0, 1, 2, 3]);
    expect(toCsv(all.columns, all.rows)).toBe(
      "user_id,part,item_id,kcr,percent,note\n" +
        "pmw_a,task,D01,keep,,Fine\n" +
        "pmw_a,task,D02,change,,\n" +
        "pmw_a,time_split,S1,,40,\n" +
        "pmw_b,task,D01,remove,,Never\n",
    );
  });

  it("names the columns no chosen row fills", () => {
    expect(emptyColumns(table, [0, 1, 3])).toEqual(["percent"]);
  });

  it("counts respondents and lists a column's values", () => {
    expect(respondentCount(table, [0, 1, 2])).toBe(1);
    expect(respondentCount(table, [0, 3])).toBe(2);
    expect(distinctValues(table, "kcr", 10)).toEqual(["", "change", "keep", "remove"]);
    expect(distinctValues(table, "kcr", 3)).toBeNull();
  });
});

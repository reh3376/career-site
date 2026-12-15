import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

import { FIELD } from "./field-style";

// The survey's text fields must not make an iPhone zoom in when tapped
// (field-style.ts says why), and every field must use the one style.

const DIR = path.join(process.cwd(), "src", "app", "(pm-workflow)", "pm_workflow");

function sources(dir: string): string[] {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) return sources(full);
    return entry.name.endsWith(".tsx") ? [full] : [];
  });
}

describe("survey text fields", () => {
  it("are 16px on a phone and 14px from the sm breakpoint up", () => {
    const classes = FIELD.split(/\s+/);
    const unprefixed = classes.filter((c) => /^text-(xs|sm|base|lg|\[)/.test(c));
    expect(unprefixed).toEqual(["text-base"]);
    expect(classes).toContain("sm:text-sm");
  });

  it("all take their style from FIELD", () => {
    const local = sources(DIR).filter((file) =>
      /const INPUT\s*=|<(input|textarea|select)\b[^>]*className="[^"]*\btext-(xs|sm)\b/.test(
        fs.readFileSync(file, "utf8"),
      ),
    );
    expect(local.map((file) => path.relative(DIR, file))).toEqual([]);
  });
});

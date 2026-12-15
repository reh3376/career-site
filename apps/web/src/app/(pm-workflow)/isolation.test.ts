import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

// The PM workflow review is a section of its own (FSD FR-PMW-15, the
// owner's decision of 2026-12-15): nothing on the site links to it, and
// it links to nothing on the site. Both halves are easy to break with
// one innocent line, a "back to home" link in the survey or a nav entry
// on the site, and neither shows up in a type check or a build. So the
// rule is checked here, over the source, in both directions.

const WEB = process.cwd();
const SECTION = path.join(WEB, "src", "app", "(pm-workflow)");

function files(dir: string, keep: (f: string) => boolean): string[] {
  const out: string[] = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === "node_modules" || entry.name === "gen") continue;
      out.push(...files(full, keep));
    } else if (keep(full)) {
      out.push(full);
    }
  }
  return out;
}

const isSource = (f: string) => /\.(tsx?|mdx?)$/.test(f) && !/\.test\.tsx?$/.test(f);

// Every in-page destination a file names: href="...", href={"..."},
// href={`...`}, and { href: "..." } entries in link arrays.
function destinations(text: string): string[] {
  const out: string[] = [];
  const re = /href\s*[:=]\s*\{?\s*(["'`])([^"'`]*)\1/g;
  for (const m of text.matchAll(re)) out.push(m[2]);
  return out;
}

describe("the PM workflow review links to nothing else on the site", () => {
  const sectionFiles = files(SECTION, isSource);

  it("finds the section's pages", () => {
    expect(sectionFiles.some((f) => f.endsWith(path.join("pm_workflow", "page.tsx")))).toBe(true);
    expect(sectionFiles.some((f) => f.endsWith(path.join("thanks", "page.tsx")))).toBe(true);
  });

  it("names only its own pages, in-page anchors and email", () => {
    for (const f of sectionFiles) {
      for (const d of destinations(fs.readFileSync(f, "utf8"))) {
        const ok = d.startsWith("/pm_workflow") || d.startsWith("#") || d.startsWith("mailto:") || d.startsWith("${");
        expect(ok, `${path.relative(WEB, f)} links to ${d}`).toBe(true);
      }
    }
  });

  it("draws none of the site's chrome", () => {
    for (const f of sectionFiles) {
      const text = fs.readFileSync(f, "utf8");
      for (const chrome of ["@/components/site-header", "@/components/site-footer", "@/components/ask/"]) {
        expect(text.includes(chrome), `${path.relative(WEB, f)} imports ${chrome}`).toBe(false);
      }
    }
  });
});

describe("nothing else on the site links to the PM workflow review", () => {
  const outside = [
    ...files(path.join(WEB, "src"), isSource).filter((f) => !f.startsWith(SECTION + path.sep)),
    ...files(path.join(WEB, "content"), isSource),
  ];

  it("finds no link to it in any page, component or content file", () => {
    for (const f of outside) {
      const text = fs.readFileSync(f, "utf8");
      for (const d of destinations(text)) {
        expect(d.includes("/pm_workflow"), `${path.relative(WEB, f)} links to ${d}`).toBe(false);
      }
      // Markdown links in the content tree.
      expect(/\]\([^)]*\/pm_workflow/.test(text), `${path.relative(WEB, f)} has a Markdown link to the survey`).toBe(
        false,
      );
    }
  });
});

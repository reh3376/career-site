import fs from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

import { CHOICE, CHOICE_OFF, CHOICE_ON } from "./choice-style";

// The owner's first pass found a picked answer hard to see. This holds
// the fix with the real colour tokens in both modes: WCAG asks 4.5:1 for
// text (1.4.3) and 3:1 for the visual state of a control (1.4.11). The
// tint the survey shipped with fails the second at 1.18:1, which is
// exactly what "only a faint outline" looks like.

const CSS = fs.readFileSync(path.join(process.cwd(), "src", "app", "globals.css"), "utf8");
const MODES = ["IT (light)", "OT (dark)"];

// A token's values in document order: the IT theme's, then the OT
// theme's override.
function token(name: string): string[] {
  return [...CSS.matchAll(new RegExp(`--color-${name}\\s*:\\s*(#[0-9a-fA-F]{6})\\b`, "g"))].map((m) => m[1]);
}

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

// The token behind a class list's bg- or text- utility.
function utility(classes: string, prefix: "bg" | "text"): string {
  const name = classes.split(/\s+/).find((c) => c.startsWith(`${prefix}-`));
  if (!name) throw new Error(`no ${prefix}- class in "${classes}"`);
  return name.slice(prefix.length + 1);
}

describe("a picked answer", () => {
  it("is defined in both colour modes", () => {
    for (const t of [utility(CHOICE_ON, "bg"), utility(CHOICE_ON, "text"), utility(CHOICE_OFF, "bg"), "paper"]) {
      expect(token(t), t).toHaveLength(MODES.length);
    }
  });

  MODES.forEach((mode, i) => {
    it(`stands out in ${mode} mode`, () => {
      const on = token(utility(CHOICE_ON, "bg"))[i];
      const label = token(utility(CHOICE_ON, "text"))[i];
      const off = token(utility(CHOICE_OFF, "bg"))[i];
      const card = token("paper")[i];
      expect(contrast(label, on), "label on the fill").toBeGreaterThanOrEqual(4.5);
      expect(contrast(on, off), "picked against unpicked").toBeGreaterThanOrEqual(3);
      expect(contrast(on, card), "picked against the card").toBeGreaterThanOrEqual(3);
    });
  });
});

// The fill used to fade in, so right after a click (and in a screenshot
// taken then) a picked button still looked like an unpicked one.
describe("a picked answer shows at full strength at once", () => {
  it("has no transition on the pill", () => {
    expect(CHOICE).not.toMatch(/\btransition/);
  });
});

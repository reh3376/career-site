// How an answer choice looks: keep, change or remove, the pain scale,
// and a tool's yes or no. A picked choice is a solid fill, not a tint.
// The tint it replaced stood at 1.18:1 against an unpicked button, so it
// read as an outline only, and on the owner's first pass (2026-12-15) it
// was not clear what had been picked. choice-style.test.ts holds both
// colour modes to WCAG's minimums with the real tokens. No colour
// transition: the fill used to fade in, so for a moment after a click,
// and in any screenshot taken then, a picked button still looked faint.
//
// Full class names only: Tailwind finds classes by reading the source,
// so a name assembled at run time would never be generated.

export const CHOICE =
  "rounded-md border px-3 py-1.5 text-sm focus-within:ring-2 focus-within:ring-accent focus-within:ring-offset-2 focus-within:ring-offset-paper";
export const CHOICE_ON = "border-accent bg-accent text-canvas";
export const CHOICE_OFF = "border-line bg-canvas text-ink-2 hover:border-accent hover:text-ink";

import type { Metadata } from "next";
import type { ReactNode } from "react";

import { loadPmwForm } from "./pm_workflow/form-data";
import { PmwMark } from "./pm_workflow/mark";

// The PM workflow review's own chrome (FSD FR-PMW-15).
//
// The survey is a section of its own. Respondents arrive from a
// LinkedIn post to answer one long form, and the owner decided
// (2026-12-15) that nothing on the site links to it and it links to
// nothing on the site. So it sits outside the (site) route group, as the
// pilot and the decision test do, and draws a header of its own: the
// mark, the title, and the address to write to with a question or to
// have a response removed. No site menu, no footer links, no assistant.
//
// The address comes from the api with the instrument, because the
// consent text names it too and the two must not drift apart.
export const metadata: Metadata = {
  title: { default: "PM workflow review", template: "%s · PM workflow review" },
  // Recruited by link, not by search, while collection is open.
  robots: { index: false, follow: false },
};

export default async function PmWorkflowLayout({ children }: { children: ReactNode }) {
  const email = (await loadPmwForm())?.contactEmail ?? "";
  return (
    <>
      <header className="border-b border-line bg-paper">
        <div className="mx-auto flex max-w-3xl flex-wrap items-center justify-between gap-x-6 gap-y-3 px-6 py-4 sm:px-10">
          <div className="flex items-center gap-3">
            <PmwMark className="h-9 w-9 shrink-0" />
            <span className="font-display text-[21px] leading-none font-semibold tracking-tight text-ink">
              PM workflow review
            </span>
          </div>
          {email ? (
            <a
              href={`mailto:${email}?subject=${encodeURIComponent("PM workflow review")}`}
              className="text-sm text-ink-2 no-underline transition-colors hover:text-accent"
            >
              <span className="mr-2 font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Contact</span>
              {email}
            </a>
          ) : null}
        </div>
      </header>
      <main className="flex-1">{children}</main>
      <footer className="border-t border-line bg-paper">
        <div className="mx-auto max-w-3xl px-6 py-6 font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase sm:px-10">
          An anonymous survey of how project managers really work
        </div>
      </footer>
    </>
  );
}

import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";
import { Suspense, type ReactNode } from "react";

import { getSocialLinks } from "@/lib/social-links";

import { PmwMark } from "./pm_workflow/mark";
import { SurveyContactLink, SurveyHomeLink } from "./survey-nav";

// The PM workflow review's own chrome (FSD FR-PMW-15).
//
// The survey is a section of its own. Respondents arrive from a
// LinkedIn post to answer one long form, and the owner decided
// (2026-12-15) that nothing on the site links to it and it links to
// nothing on the site. So it sits outside the (site) route group, as the
// pilot and the decision test do, and draws a header of its own: the
// mark and the title, which lead back to the survey, the survey's own
// Contact page, and the owner's LinkedIn profile, the one link off the
// page. No email address (owner's decision, 2026-12-15), no site menu,
// no footer links, no assistant.
//
// The LinkedIn URL is runtime configuration (LINKEDIN_URL, absent from
// the CI build), so the layout waits for a request rather than being
// rendered once at build time without it.
export const metadata: Metadata = {
  title: { default: "PM workflow review", template: "%s · PM workflow review" },
  // Recruited by link, not by search, while collection is open.
  robots: { index: false, follow: false },
};

const NAV =
  "py-2 font-mono text-[11px] tracking-[0.14em] text-ink-2 uppercase no-underline transition-colors hover:text-accent";
const HOME = "flex items-center gap-3 no-underline";

export default async function PmWorkflowLayout({ children }: { children: ReactNode }) {
  await connection();
  const { linkedin } = getSocialLinks();
  const title = (
    <>
      <PmwMark className="h-9 w-9 shrink-0" />
      <span className="font-display text-[21px] leading-none font-semibold tracking-tight text-ink">
        PM workflow review
      </span>
    </>
  );
  return (
    <>
      <header className="border-b border-line bg-paper">
        <div className="mx-auto flex max-w-3xl flex-wrap items-center justify-between gap-x-6 gap-y-3 px-6 py-4 sm:px-10">
          {/* Both links read the page's query to stay on the test link
              (survey-nav.tsx). Until that is known they are the plain
              links, which is also what a browser without scripts gets. */}
          <Suspense
            fallback={
              <Link href="/pm_workflow" className={HOME}>
                {title}
              </Link>
            }
          >
            <SurveyHomeLink className={HOME}>{title}</SurveyHomeLink>
          </Suspense>
          <nav aria-label="Survey" className="flex items-center gap-6">
            <Suspense
              fallback={
                <Link href="/pm_workflow/contact" className={NAV}>
                  Contact
                </Link>
              }
            >
              <SurveyContactLink className={NAV} />
            </Suspense>
            {linkedin ? (
              <a href={linkedin} target="_blank" rel="noopener noreferrer" className={NAV}>
                LinkedIn
              </a>
            ) : null}
          </nav>
        </div>
      </header>
      <main className="flex-1">{children}</main>
      <footer className="border-t border-line bg-paper">
        <div className="mx-auto max-w-3xl px-6 py-6 font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase sm:px-10">
          A survey of how project managers really work
        </div>
      </footer>
    </>
  );
}

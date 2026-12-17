import type { Metadata } from "next";
import Link from "next/link";

import { SITE_ORIGIN } from "@/lib/site";

import { testSuffix } from "../test-run";

export const metadata: Metadata = { title: "Thank you" };

// Shows the respondent their anonymous id, the one handle they have on
// their response. Removal goes through the survey's own Contact page
// (owner's decision, 2026-12-15: no page of the survey shows an email
// address). The link carries the id, so the form opens on a removal
// request with the id filled in and cannot get it wrong. After a run
// through the test link (FR-PMW-14) the page says it went in as a test.
// A removal request about it is labelled from the stored flag by the
// api; the contact link carries test=1 all the same, so the Contact
// page says it is a test and its way back is still the test link.
export default async function PmWorkflowThanks({
  searchParams,
}: {
  searchParams: Promise<{ id?: string; test?: string }>;
}) {
  const { id, test: testParam } = await searchParams;
  // Set by the form's own redirect after a test run, which always
  // writes test=1.
  const test = testParam === "1";
  const shown = id && /^pmw_[a-z2-7]{12}$/.test(id) ? id : "";
  const surveyAddress = `${SITE_ORIGIN.replace(/^https?:\/\//, "")}/pm_workflow`;
  return (
    <div className="mx-auto max-w-2xl px-6 py-24 sm:px-10 sm:py-32">
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">done</p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        Thank you. Your answers are in.
      </h1>
      <div className="mt-8 space-y-5 text-base leading-relaxed text-ink-2">
        {test ? (
          <p role="status" className="rounded-md border border-accent px-4 py-3 text-sm text-accent">
            Test run. This response was stored as a test and kept apart from the real responses.
          </p>
        ) : null}
        <p>
          Real accounts of how the work gets done are rare and worth a lot. Yours will be read alongside other project
          managers&apos; and used to shape tools that fit the job rather than the other way round.
        </p>
        {shown ? (
          <div className="rounded-md border border-line-strong bg-paper-2 px-5 py-4">
            <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Your response id</p>
            <p className="mt-2 font-mono text-lg text-ink select-all">{shown}</p>
            <p className="mt-2 text-sm text-ink-3">
              Keep this if you might want your response removed later. To remove it, send it through the{" "}
              <Link href={`/pm_workflow/contact?id=${shown}${testSuffix(test, "&")}`} className="text-accent">
                Contact page
              </Link>
              , which fills it in for you, and it will be deleted.
            </p>
          </div>
        ) : null}
        <p>
          If a colleague would have a different take on the draft, please pass the survey along:{" "}
          <Link href="/pm_workflow" className="text-accent">
            {surveyAddress}
          </Link>
        </p>
      </div>
    </div>
  );
}

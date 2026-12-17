import { Suspense } from "react";
import type { Metadata } from "next";

import { getTurnstileSiteKey } from "@/lib/turnstile";

import { loadPmwForm } from "./form-data";
import { SurveyLoader } from "./survey-loader";

// The PM workflow review (docs/fsd-pm-workflow.md). Public, recruited by
// link. It asks for no name; since 2026-12-16 it asks for the
// respondent's company (FR-PMW-20), so nothing here calls it anonymous
// any longer. The instrument comes from the api so the
// page and the validator can never disagree about what a task is.

const TITLE = "How do project managers really spend their week?";
const DESCRIPTION =
  "A draft of a construction PM's day, week, month and year. Mark it up to match how you really work. About 30 to 45 minutes.";

// noindex comes from the section's layout. The card image is the
// survey's own (opengraph-image.tsx beside this file), not the site's:
// the LinkedIn card is most respondents' first sight of the survey, and
// it should show what they are being asked to do.
export const metadata: Metadata = {
  title: { absolute: "PM workflow review" },
  description: DESCRIPTION,
  alternates: { canonical: "/pm_workflow" },
  openGraph: { type: "website", siteName: "PM workflow review", title: TITLE, description: DESCRIPTION, url: "/pm_workflow" },
  twitter: { card: "summary_large_image", title: TITLE, description: DESCRIPTION },
};

export const dynamic = "force-dynamic";

export default async function PmWorkflowPage() {
  const form = await loadPmwForm();
  return (
    <div className="mx-auto max-w-3xl px-6 py-20 sm:px-10 sm:py-28">
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">PM workflow review</p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        How does a project manager&apos;s week really go?
      </h1>
      <div className="mt-8 space-y-5 text-base leading-relaxed text-ink-2">
        {/* The owner's own words (his draft of 2026-12-15), edited for
            spelling and grammar only: what this is, why he is asking,
            and what the time buys. */}
        <p>
          I have laid out a very general set of tasks a project manager may do over the course of a week or a month. It
          is just a starting point, and by no means an exhaustive list. My intent is to better understand your workflows
          so that I can build better tools for you.
        </p>
        <p>
          Please review it and mark it up so it matches how you really work: keep what is correct, change what is close,
          remove what you never do, and add what is missing. There are no right or wrong answers here. The entire point
          is to better understand your workflows.
        </p>
        <p>
          I estimate it will take 30 to 45 minutes, and you can skip any portion. The better the data I can collect, the
          better the solutions I will be able to start building for you.
        </p>
      </div>
      {form ? (
        <Suspense>
          <SurveyLoader form={form} turnstileSiteKey={getTurnstileSiteKey()} />
        </Suspense>
      ) : (
        <p className="mt-10 rounded-md border border-signal bg-paper-2 px-5 py-4 text-sm text-ink-2">
          The survey is not available right now. Please try again in a few minutes.
        </p>
      )}
    </div>
  );
}

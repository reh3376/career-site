import { Suspense } from "react";
import type { Metadata } from "next";

import { callApi } from "@/lib/api-fetch";
import { OG_IMAGE } from "@/lib/site";
import { getTurnstileSiteKey } from "@/lib/turnstile";

import type { PmwForm } from "./form-types";
import { SurveyLoader } from "./survey-loader";

// The PM workflow review (docs/fsd-pm-workflow.md). Public, recruited by
// link, anonymous by default. The instrument comes from the api so the
// page and the validator can never disagree about what a task is.

const TITLE = "How do project managers really spend their week?";
const DESCRIPTION =
  "A draft of a construction PM's day, week, month and year. Mark it up to match how you really work. About 20 to 40 minutes, anonymous.";

export const metadata: Metadata = {
  title: "PM workflow review",
  description: DESCRIPTION,
  // Recruited by link, not by search, while collection is open.
  robots: { index: false, follow: false },
  alternates: { canonical: "/pm_workflow" },
  // The LinkedIn card is most respondents' first sight of the page.
  openGraph: { type: "website", title: TITLE, description: DESCRIPTION, url: "/pm_workflow", images: [OG_IMAGE] },
  twitter: { card: "summary_large_image", title: TITLE, description: DESCRIPTION, images: [OG_IMAGE.url] },
};

export const dynamic = "force-dynamic";

async function loadForm(): Promise<PmwForm | null> {
  try {
    const r = await callApi({ path: "/api/career.v1.PmWorkflowService/GetPmWorkflowForm", body: {} });
    if (!r.ok) return null;
    const body = (await r.json()) as Partial<PmwForm>;
    return body.formVersion && body.consentVersion ? (body as PmwForm) : null;
  } catch {
    return null;
  }
}

export default async function PmWorkflowPage() {
  const form = await loadForm();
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
        <p>
          Below is a rough draft of a typical week for a construction project manager running two to four active projects,
          with design-build commitments, meetings, new customers and bid packages on top. It is a starting point, not a
          standard.
        </p>
        <p>
          Please mark it up so it matches how you really work: keep what is right, change what is close, remove what you
          never do, and add what is missing. There are no right answers. Most people take 20 to 40 minutes, and you can skip
          anything.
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

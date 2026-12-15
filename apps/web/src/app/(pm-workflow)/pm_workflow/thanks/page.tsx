import type { Metadata } from "next";
import Link from "next/link";

import { SITE_ORIGIN } from "@/lib/site";

import { loadPmwForm } from "../form-data";

export const metadata: Metadata = { title: "Thank you" };

// Shows the respondent their anonymous id, the one handle they have on
// their response. Removal is by email to the address the consent text
// named (owner's decision, 2026-12-15): the survey links nowhere else on
// the site, so the site's contact page is not an option. The mail link
// carries the id, so asking takes one click and cannot get the id wrong.
export default async function PmWorkflowThanks({ searchParams }: { searchParams: Promise<{ id?: string }> }) {
  const { id } = await searchParams;
  const shown = id && /^pmw_[a-z2-7]{12}$/.test(id) ? id : "";
  const email = (await loadPmwForm())?.contactEmail ?? "";
  const removal = shown && email ? removalMailto(email, shown) : "";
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
        <p>
          Real accounts of how the work gets done are rare and worth a lot. Yours will be read alongside other project
          managers&apos; and used to shape tools that fit the job rather than the other way round.
        </p>
        {shown ? (
          <div className="rounded-md border border-line-strong bg-paper-2 px-5 py-4">
            <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Your response id</p>
            <p className="mt-2 font-mono text-lg text-ink select-all">{shown}</p>
            <p className="mt-2 text-sm text-ink-3">
              Keep this if you might want your response removed later.
              {removal ? (
                <>
                  {" "}
                  To remove it, email the id to{" "}
                  <a href={removal} className="text-accent">
                    {email}
                  </a>{" "}
                  and it will be deleted.
                </>
              ) : null}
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

function removalMailto(email: string, id: string): string {
  const subject = `Remove my PM workflow review response (${id})`;
  const body = `Please delete my response to the PM workflow review.\n\nMy response id (user_id): ${id}\n`;
  return `mailto:${email}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
}

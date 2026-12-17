import type { Metadata } from "next";

import { getSocialLinks } from "@/lib/social-links";
import { getTurnstileSiteKey } from "@/lib/turnstile";

import { ContactForm } from "./contact-form";

export const metadata: Metadata = { title: "Contact" };

// The survey's own contact page (FSD FR-PMW-15, owner's decision of
// 2026-12-15). The survey shows no email address. A respondent with a
// question, or who wants their response removed, writes here, and the
// api passes the message on to the owner. The site's /contact page is
// not used: it would lead out of this section, and it reads a signed-in
// member's session, which would file a removal request under their
// account.
//
// The thanks page links here with the respondent's id, which opens the
// form on a removal request with the id filled in.
export default async function PmWorkflowContact({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const id = typeof params.id === "string" && /^pmw_[a-z2-7]{12}$/.test(params.id) ? params.id : "";
  const about = id || params.about === "removal" ? "removal" : "question";
  // Opened from the test link (FR-PMW-14). A question sent from here is
  // labelled a test run; a message that names a response is labelled
  // from that response's own stored flag, whatever this says.
  const test = params.test === "1" || params.synthetic === "1";
  const { linkedin } = getSocialLinks();
  return (
    <div className="mx-auto max-w-2xl px-6 py-20 sm:px-10 sm:py-28">
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Contact</p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        Questions, or removing your response
      </h1>
      <div className="mt-8 space-y-5 text-base leading-relaxed text-ink-2">
        <p>
          Write here with a question or a comment about the survey, or to have your response removed. Messages go to
          the person running the survey, and nothing you send here is added to the survey data.
        </p>
      </div>
      {test ? (
        <p role="status" className="mt-8 rounded-md border border-accent px-4 py-3 text-sm text-accent">
          Test run. A message sent from here is labelled as a test.
        </p>
      ) : null}
      <ContactForm initialAbout={about} initialId={id} test={test} turnstileSiteKey={getTurnstileSiteKey()} />
      {linkedin ? (
        <p className="mt-12 border-t border-line pt-6 text-sm leading-relaxed text-ink-2">
          Prefer LinkedIn? You can also{" "}
          <a href={linkedin} target="_blank" rel="noopener noreferrer" className="text-accent">
            send a message there
          </a>
          . A LinkedIn message shows who you are, so use the form above for anything you would rather keep anonymous.
        </p>
      ) : null}
    </div>
  );
}

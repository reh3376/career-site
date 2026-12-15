import Link from "next/link";

// The survey's 404: one way forward, to the survey, and nowhere else on
// the site (FR-PMW-15).
export default function PmWorkflowNotFound() {
  return (
    <div className="mx-auto max-w-2xl px-6 py-24 sm:px-10 sm:py-32">
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">404</p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        That page is not part of the survey.
      </h1>
      <p className="mt-5 text-base leading-relaxed text-ink-2">
        The address may have a typo in it. The survey itself is one page, and any answers you have started are still
        saved in this browser.
      </p>
      <Link
        href="/pm_workflow"
        className="mt-8 inline-block rounded-md bg-accent px-6 py-3 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase no-underline"
      >
        Go to the survey
      </Link>
    </div>
  );
}

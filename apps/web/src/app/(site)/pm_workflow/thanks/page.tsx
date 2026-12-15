import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Thank you",
  robots: { index: false, follow: false },
};

// Shows the respondent their anonymous id, the one handle they have on
// their response: quoting it is how they ask for it to be removed.
export default async function PmWorkflowThanks({ searchParams }: { searchParams: Promise<{ id?: string }> }) {
  const { id } = await searchParams;
  const shown = id && /^pmw_[a-z2-7]{12}$/.test(id) ? id : "";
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
            <p className={"font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase"}>Your response id</p>
            <p className="mt-2 font-mono text-lg text-ink">{shown}</p>
            <p className="mt-2 text-sm text-ink-3">
              Keep this if you might want your response removed later. Send it through the{" "}
              <Link href="/contact" className="text-accent">
                contact page
              </Link>{" "}
              and it will be deleted.
            </p>
          </div>
        ) : null}
        <p>If a colleague would have a different take on the draft, please pass the link along.</p>
      </div>
    </div>
  );
}

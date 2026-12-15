"use client";

// The survey's error screen, inside its own chrome. Without it an error
// in the page would reach the framework's default screen. A respondent's
// draft lives in this browser, so the useful thing to say is that it
// is safe, and to offer a retry rather than a way off the survey.
export default function PmWorkflowError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <div className="mx-auto max-w-2xl px-6 py-24 sm:px-10 sm:py-32">
      <p className="font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase">Something went wrong</p>
      <h1
        className="font-display mt-3 text-4xl leading-[1.05] tracking-tight text-ink sm:text-5xl"
        style={{ fontVariationSettings: '"opsz" 120, "SOFT" 40' }}
      >
        The survey did not load.
      </h1>
      <p className="mt-5 text-base leading-relaxed text-ink-2">
        Any answers you have already given are saved in this browser and will be there when it does. Please try again
        in a moment.
      </p>
      <button
        type="button"
        onClick={() => retry()}
        className="mt-8 rounded-md bg-accent px-6 py-3 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase"
      >
        Try again
      </button>
    </div>
  );
}

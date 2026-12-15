// The survey's mark: a three-week lookahead with a redline through it.
//
// The lookahead is the schedule a construction PM actually runs a job
// from, and a redline is how the trade marks up a drawing it does not
// agree with. The survey asks for exactly that: take a draft of the
// work and mark it up until it is true. Ink follows the text colour, so
// the mark sits in either of the site's modes; the redline is the
// signal colour. icon.svg beside this file is the same drawing in fixed
// colours for the browser tab, which cannot read CSS.
export function PmwMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={className} aria-hidden="true" focusable="false">
      <g className="text-ink" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round">
        <rect x="3.5" y="5.5" width="25" height="22.5" rx="2.5" />
        <path d="M3.5 10.5h25M10 3.5v4M22 3.5v4" />
      </g>
      <g className="fill-ink-3">
        <rect x="7" y="13.5" width="10" height="2.6" rx="1.3" />
        <rect x="11.5" y="17.6" width="10.5" height="2.6" rx="1.3" />
        <rect x="7" y="21.7" width="6.5" height="2.6" rx="1.3" />
      </g>
      <path
        className="text-signal"
        d="M16.5 22.6l3.1 3.1 7.6-9.4"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.4"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

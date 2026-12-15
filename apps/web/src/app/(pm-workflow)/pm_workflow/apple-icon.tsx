import { ImageResponse } from "next/og";

// The survey's icon where iPhones, iPads, Safari and some link previews
// look for one (apple-touch-icon). Without this file /pm_workflow
// inherits the site's step-response icon, so a shared link would carry
// the site's mark beside the survey's card (FSD FR-PMW-19). The drawing
// is icon.svg's: the lookahead card with its redline check, on paper.
// Full bleed, because iOS rounds the corners itself. Generated at build
// time like the link card, so the PNG never drifts from the SVG.

export const size = { width: 180, height: 180 };
export const contentType = "image/png";

const INK = "#111417";
const INK_3 = "#7c828a";
const PAPER = "#f6f6f4";
const SIGNAL = "#c2410c";

export default function AppleIcon() {
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          background: PAPER,
        }}
      >
        <svg width="150" height="150" viewBox="0 0 32 32">
          <rect x="3.5" y="5.5" width="25" height="22.5" rx="2.5" fill="#ffffff" stroke={INK} strokeWidth="2" />
          <path d="M3.5 10.5h25M10 3.2v4.3M22 3.2v4.3" fill="none" stroke={INK} strokeWidth="2" strokeLinecap="round" />
          <rect x="7" y="13.4" width="10" height="2.8" rx="1.4" fill={INK_3} />
          <rect x="11.5" y="17.5" width="10.5" height="2.8" rx="1.4" fill={INK_3} />
          <rect x="7" y="21.6" width="6.5" height="2.8" rx="1.4" fill={INK_3} />
          <path
            d="M16.5 22.6l3.1 3.1 7.6-9.4"
            fill="none"
            stroke={SIGNAL}
            strokeWidth="3"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      </div>
    ),
    { ...size },
  );
}

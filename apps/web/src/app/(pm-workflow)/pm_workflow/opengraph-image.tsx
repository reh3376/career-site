import { ImageResponse } from "next/og";

// The card a LinkedIn post of /pm_workflow unfurls into: for most
// respondents, the first sight of the survey. It says what they are
// being asked to do, in the survey's own mark and colours rather than
// the site's photograph of a distillation tray, which is about the
// owner and not about them. Drawn with next/og's bundled face, because
// the site's fonts ship as WOFF2, which the renderer cannot read.

export const alt = "PM workflow review: how does a project manager's week really go?";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const INK = "#111417";
const INK_2 = "#3a3f45";
const INK_3 = "#7c828a";
const PAPER = "#f6f6f4";
const SIGNAL = "#c2410c";

export default function Image() {
  return new ImageResponse(
    (
      <div
        style={{
          width: "100%",
          height: "100%",
          display: "flex",
          flexDirection: "column",
          justifyContent: "space-between",
          background: PAPER,
          padding: "72px 80px",
          color: INK,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 24 }}>
          <svg width="88" height="88" viewBox="0 0 32 32">
            <rect x="3.5" y="5.5" width="25" height="22.5" rx="2.5" fill="#ffffff" stroke={INK} strokeWidth="1.6" />
            <path d="M3.5 10.5h25M10 3.5v4M22 3.5v4" fill="none" stroke={INK} strokeWidth="1.6" strokeLinecap="round" />
            <rect x="7" y="13.5" width="10" height="2.6" rx="1.3" fill={INK_3} />
            <rect x="11.5" y="17.6" width="10.5" height="2.6" rx="1.3" fill={INK_3} />
            <rect x="7" y="21.7" width="6.5" height="2.6" rx="1.3" fill={INK_3} />
            <path
              d="M16.5 22.6l3.1 3.1 7.6-9.4"
              fill="none"
              stroke={SIGNAL}
              strokeWidth="2.4"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
          <div style={{ fontSize: 30, letterSpacing: 6, color: INK_3 }}>PM WORKFLOW REVIEW</div>
        </div>
        <div style={{ display: "flex", flexDirection: "column", gap: 28 }}>
          <div style={{ fontSize: 76, lineHeight: 1.05, letterSpacing: -2, maxWidth: 1000 }}>
            How does a project manager&apos;s week really go?
          </div>
          <div style={{ fontSize: 32, lineHeight: 1.35, color: INK_2, maxWidth: 980 }}>
            Mark up a draft of a construction PM&apos;s day, week, month and year until it matches yours. About 20 to 40
            minutes, anonymous.
          </div>
        </div>
        <div style={{ display: "flex", height: 6, width: 160, background: SIGNAL, borderRadius: 3 }} />
      </div>
    ),
    { ...size },
  );
}

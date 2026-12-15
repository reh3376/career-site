import { NextRequest } from "next/server";
import { describe, expect, it } from "vitest";

import { anonymousRequest } from "./anonymous-request";

// What the proxy forwards to the renderer, as NextResponse.next encodes
// it: the names of the headers it overrode, and each one's new value.
function forwarded(res: Response): { names: string[]; get: (name: string) => string | null } {
  const names = (res.headers.get("x-middleware-override-headers") ?? "").split(",").filter(Boolean);
  return { names, get: (name) => res.headers.get(`x-middleware-request-${name}`) };
}

// The names proxy.ts passes: lib/session.ts SESSION_COOKIE and its own
// ANON_COOKIE. Literal here because lib/session.ts is server-only.
const IDENTITY = new Set(["career_site_session", "career_anon"]);

function visit(path: string, cookie: string, extra: Record<string, string> = {}): Response {
  const req = new NextRequest(`http://localhost${path}`, { headers: { cookie, ...extra } });
  return anonymousRequest(req, path, IDENTITY);
}

describe("the PM workflow review renders as if nobody were signed in (FR-PMW-16)", () => {
  it("forwards the request without the session or the visitor id, and keeps the rest", () => {
    const f = forwarded(visit("/pm_workflow", "career_site_session=s; ui_mode=ot; career_anon=v; theme=x"));
    expect(f.names).toContain("cookie");
    expect(f.get("cookie")).toBe("ui_mode=ot; theme=x");
  });

  it("drops the cookie header altogether when it held only identity", () => {
    const f = forwarded(visit("/pm_workflow/contact", "career_site_session=s; career_anon=v"));
    expect(f.names).not.toContain("cookie");
    expect(f.get("cookie")).toBeNull();
  });

  it("does not mistake a cookie that only starts with an identity name", () => {
    const f = forwarded(visit("/pm_workflow", "career_site_session_old=a; career_anonymous=b"));
    expect(f.get("cookie")).toBe("career_site_session_old=a; career_anonymous=b");
  });

  it("sets x-pathname itself, whatever the client sent", () => {
    const f = forwarded(visit("/pm_workflow/thanks", "", { "x-pathname": "/admin" }));
    expect(f.get("x-pathname")).toBe("/pm_workflow/thanks");
  });
});

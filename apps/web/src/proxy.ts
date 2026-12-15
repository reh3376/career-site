import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

import { anonymousRequest } from "@/lib/anonymous-request";
import { isMemberPath, isPublicPath, isUntrackedPath } from "@/lib/public-routes";
import { SESSION_COOKIE } from "@/lib/session";

// The access policy itself lives in lib/public-routes.ts, shared with
// robots.txt and the sitemap so the three cannot drift apart.
//
// This is an optimistic check on cookie presence so a signed-out
// visitor is sent to /login instead of seeing an empty page; the API
// enforces the real authorization on every data call, and server
// components re-validate the session where it matters. The gallery
// serves both audiences from one URL, so it is public here and filters
// its own content by session.

// First-party anonymous id for the product event stream
// (docs/events/README.md). Set on the first page load, HttpOnly so no
// script reads it, 13 months like a consent-free analytics cookie. The
// api reads it from the Cookie header on beacon calls; it never carries
// identity by itself and is blanked from old rows by a nightly job.
export const ANON_COOKIE = "career_anon";
const ANON_MAX_AGE = 60 * 60 * 24 * 400;

function withAnonId(request: NextRequest, res: NextResponse): NextResponse {
  if (request.cookies.get(ANON_COOKIE)?.value) return res;
  res.cookies.set(ANON_COOKIE, crypto.randomUUID(), {
    path: "/",
    maxAge: ANON_MAX_AGE,
    httpOnly: true,
    sameSite: "lax",
    secure: request.nextUrl.protocol === "https:",
  });
  return res;
}

// Cookies that say who the visitor is: the session, and the
// first-party id the event stream joins visits with. The PM workflow
// review's pages render without them (lib/anonymous-request.ts).
const IDENTITY_COOKIES: ReadonlySet<string> = new Set([SESSION_COOKIE, ANON_COOKIE]);

export function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;
  // Before anything else, so no branch below can mint an id there. Every
  // untracked path is public or a 404; none is a member page.
  if (isUntrackedPath(pathname)) return anonymousRequest(request, pathname, IDENTITY_COOKIES);
  if (isPublicPath(pathname)) return withAnonId(request, NextResponse.next());
  // A path that is neither public nor a member page does not exist, so
  // it gets a 404 rather than a sign-in wall followed by a 404. See
  // MEMBER_PATHS for why this is a list and not a catch-all.
  if (!isMemberPath(pathname)) {
    return withAnonId(request, NextResponse.next());
  }
  if (request.cookies.get(SESSION_COOKIE)?.value) {
    // The pathname travels to the server layout as a request header,
    // because a layout cannot otherwise know it, and the (site) layout
    // needs it to send a pilot-only participant back to the pilot from
    // any member page (lib/session-user isPilotOnly).
    const reqHeaders = new Headers(request.headers);
    reqHeaders.set("x-pathname", pathname);
    // Member pages are never indexed, whatever a crawler holds.
    const res = NextResponse.next({ request: { headers: reqHeaders } });
    res.headers.set("X-Robots-Tag", "noindex, nofollow");
    return withAnonId(request, res);
  }

  const login = new URL("/login", request.url);
  login.searchParams.set("next", pathname + request.nextUrl.search);
  return NextResponse.redirect(login);
}

export const config = {
  // Everything except the API proxy path, Next internals, and static
  // files (anything with an extension: favicon, images, fonts, robots).
  matcher: ["/((?!api/|_next/|.*\\..*).*)"],
};

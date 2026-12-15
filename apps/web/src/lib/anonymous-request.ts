import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

// The PM workflow review promises anonymity (FR-PMW-16), so its pages
// render as if nobody were signed in. The proxy hands its requests on
// through this, which removes the identity cookies before any server
// component sees the request; the browser keeps them, and nothing is
// set or cleared.
//
// It has to happen here, at the edge, because a page renders more than
// it shows. Next renders the root not-found into every page's payload,
// and that page drew the site header, which resolved a signed-in
// member's session and wrote their email address into the survey's page
// source. Removing the cookies covers that and anything like it later.
//
// x-pathname is set here, never taken from the client, so the root
// not-found can tell it is rendering for the survey and draw nothing of
// the site.
//
// No "@/" imports and nothing server-only, so the tests import it as is.
export function anonymousRequest(
  request: NextRequest,
  pathname: string,
  identityCookies: ReadonlySet<string>,
): NextResponse {
  const headers = new Headers(request.headers);
  const kept = (request.headers.get("cookie") ?? "")
    .split(";")
    .map((part) => part.trim())
    .filter((part) => part !== "" && !identityCookies.has(part.split("=", 1)[0].trim()));
  if (kept.length > 0) headers.set("cookie", kept.join("; "));
  else headers.delete("cookie");
  headers.set("x-pathname", pathname);
  return NextResponse.next({ request: { headers } });
}

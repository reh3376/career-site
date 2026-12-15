import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";

import { ContactService } from "@/gen/career/v1/contact_pb";
import { PmWorkflowService } from "@/gen/career/v1/pm_workflow_pb";

// The PM workflow review's browser clients (docs/fsd-pm-workflow.md).
//
// Relative base, like decision-test-client.ts: Caddy serves /api/* from
// this origin, so the request is first-party and needs no CORS.
//
// No cookies, ever. The survey shares an origin with the site, so by
// default a signed-in member's browser would send their session, and
// any visitor's browser its first-party id, with every answer and every
// message. No survey call needs either, and the survey promises
// anonymity, so they are left behind at the source rather than only
// ignored at the other end (FR-PMW-16).
const transport = createConnectTransport({
  baseUrl: "/api",
  fetch: (input, init) => fetch(input, { ...init, credentials: "omit" }),
});

export const pmWorkflowClient = createClient(PmWorkflowService, transport);

// The survey's own contact page (FR-PMW-15) writes through the site's
// contact service, under SUPPORT_CATEGORY_PM_WORKFLOW.
export const pmwContactClient = createClient(ContactService, transport);

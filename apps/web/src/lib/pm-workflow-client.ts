import { createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";

import { PmWorkflowService } from "@/gen/career/v1/pm_workflow_pb";

// The PM workflow review's browser client (docs/fsd-pm-workflow.md).
//
// Relative base, like decision-test-client.ts: Caddy serves /api/* from
// this origin, so the request is first-party and needs no CORS.
const transport = createConnectTransport({ baseUrl: "/api" });

export const pmWorkflowClient = createClient(PmWorkflowService, transport);

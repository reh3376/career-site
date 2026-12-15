import "server-only";

import { cache } from "react";

import { callApi } from "@/lib/api-fetch";

import type { PmwForm } from "./form-types";

// The instrument, fetched at most once per request. The layout needs
// the contact address for the header and the page needs the whole form;
// cache() makes that one api call rather than two. A failure is null
// rather than a throw: the header then shows no address and the page
// says the survey is unavailable, which beats an error screen.
export const loadPmwForm = cache(async (): Promise<PmwForm | null> => {
  try {
    const r = await callApi({ path: "/api/career.v1.PmWorkflowService/GetPmWorkflowForm", body: {} });
    if (!r.ok) return null;
    const body = (await r.json()) as Partial<PmwForm>;
    return body.formVersion && body.consentVersion ? (body as PmwForm) : null;
  } catch {
    return null;
  }
});

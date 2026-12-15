import "server-only";

import { cache } from "react";

import { callApi } from "@/lib/api-fetch";

import type { PmwForm } from "./form-types";

// The instrument, fetched at most once per request (cache() makes any
// second caller in the same render free). A failure is null rather than
// a throw: the page then says the survey is unavailable, which beats an
// error screen.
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

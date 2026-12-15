"use client";

import dynamic from "next/dynamic";

import type { PmwForm } from "./form-types";

// The form renders in the browser only: it restores the respondent's
// saved draft from localStorage on its first render, which the server
// cannot do. Nothing is lost by skipping the server render, because the
// page is noindex and the introduction above it is server-rendered.
const SurveyForm = dynamic(() => import("./survey-form").then((m) => m.SurveyForm), {
  ssr: false,
  loading: () => <p className="mt-10 text-sm text-ink-3">Loading the form...</p>,
});

export function SurveyLoader(props: { form: PmwForm; turnstileSiteKey: string }) {
  return <SurveyForm {...props} />;
}

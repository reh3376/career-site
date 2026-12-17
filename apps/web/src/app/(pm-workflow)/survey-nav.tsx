"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import type { ReactNode } from "react";

import { isTestRun, testSuffix } from "./pm_workflow/test-run";

// The header's two links to the survey's own pages. They are client
// components for one reason: a layout is not given the page's query, and
// on the test link (FSD FR-PMW-14) both must stay on it. A tester who
// opens Contact has their question labelled a test run, and one who goes
// back to the survey is still on the test link and not, without having
// chosen it, on the real one.

export function SurveyHomeLink({ className, children }: { className: string; children: ReactNode }) {
  const test = isTestRun(useSearchParams());
  return (
    <Link href={`/pm_workflow${testSuffix(test)}`} className={className}>
      {children}
    </Link>
  );
}

export function SurveyContactLink({ className }: { className: string }) {
  const test = isTestRun(useSearchParams());
  return (
    <Link href={`/pm_workflow/contact${testSuffix(test)}`} className={className}>
      Contact
    </Link>
  );
}

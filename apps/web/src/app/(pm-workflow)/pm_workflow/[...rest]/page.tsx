import { notFound } from "next/navigation";

// Any other address under /pm_workflow. Without this an unmatched URL
// falls through to the site's 404, which draws the site's header and
// links into the site (app/not-found.tsx), the one thing this section
// must not do. Thrown here, notFound() renders ../not-found.tsx inside
// the survey's own chrome instead.
export default function PmWorkflowUnknown() {
  notFound();
}

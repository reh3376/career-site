// The survey's test link (FSD FR-PMW-14): /pm_workflow?test=1 stores the
// response as a test run, which the console lists apart and exports only
// under its test scope, so testing the page never mixes with the real
// responses. ?synthetic=1, the name agents were given first, still
// works. Only "1" counts, so the rule is easy to state and to check.
export function isTestRun(params: { get(name: string): string | null }): boolean {
  return params.get("test") === "1" || params.get("synthetic") === "1";
}

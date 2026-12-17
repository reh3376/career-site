// The survey's test link (FSD FR-PMW-14): /pm_workflow?test=1 stores the
// response as a test run, which the console lists apart and exports only
// under its test scope, so testing the page never mixes with the real
// responses. ?synthetic=1, the name agents were given first, still
// works. Only "1" counts, so the rule is easy to state and to check.
export function isTestRun(params: { get(name: string): string | null }): boolean {
  return params.get("test") === "1" || params.get("synthetic") === "1";
}

// Where a draft in progress is kept on the device. The test link and
// the survey's own link keep separate drafts, so answers typed while
// testing never turn up in, or get sent as, a real response. The real
// key is the one the survey has always used, so a respondent's draft in
// progress survives this.
export function draftKey(formVersion: string | undefined, test: boolean): string {
  return test ? `pmw-draft:test:${formVersion}` : `pmw-draft:${formVersion}`;
}

// What to put on the end of one of the survey's own links so the test
// link stays the test link. Without it, a tester who opens the Contact
// page and comes back is on the survey's real link without having
// chosen to be, and the next thing they send is stored as a real
// response. joiner is "&" when the link already has a query.
export function testSuffix(test: boolean, joiner: "?" | "&" = "?"): string {
  return test ? `${joiner}test=1` : "";
}

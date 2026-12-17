# Architecture decision records

One record per resolved decision from the FSD (`docs/FSD.md` §14). The file number is the decision ID (`D-04` → `0004-…`), so the FSD table and the record match.

That invariant lapsed: 0028, 0029 and 0030 have no `D-` row in §14, because the decisions they record were taken outside the FSD's open-decisions table. Noted here on 2026-10-12 rather than papered over by inventing three rows after the fact. 0031 resumes it with `D-31`; 0032 opens `D-32` to `D-38` rather than resolving one, because it is a build decision whose open questions are listed in §14. Format: context, decision, consequences. A record is required whenever a technology in FSD §8.2 is replaced or a decision is reversed; the superseded record stays and points at its successor.

The reasoning in a record is historical and is not rewritten. Where a later change extended or superseded part of a decision, the record ends with a dated "Status update" section that says what changed and where the current behaviour lives.

| ADR | Decision | Status |
|---|---|---|
| [0002](0002-approval-gated-registration.md) | Approval-gated registration | Accepted 2026-09-19 |
| [0004](0004-go-api-with-python-sidecar.md) | Go API with a Python sidecar | Accepted 2026-09-18 |
| [0010](0010-repository-name-and-account.md) | Repository `reh3376/career-site` | Accepted 2026-09-18 |
| [0017](0017-connectrpc-transport.md) | ConnectRPC between browser and API | Accepted 2026-09-18 |
| [0020](0020-registration-whitelist-and-time-limited-access.md) | Registration whitelist and time-limited access | Accepted 2026-09-19 |
| [0027](0027-docs-discipline-and-public-repo-maturity.md) | Docs discipline and public-repo maturity | Accepted 2026-09-19 |
| [0028](0028-frontend-design-system.md) | Frontend design system: blueprint editorial | Accepted 2026-09-19 |
| [0029](0029-tenancy-seam.md) | A tenancy seam, not a tenancy layer | Accepted 2026-09-22 |
| [0030](0030-relational-collection-graph-analysis.md) | Collect in Postgres, analyse in a graph later | Accepted 2026-10-04 |
| [0031](0031-declared-controls-are-enforced-controls.md) | A declared control is an enforced control | Accepted 2026-10-12 |
| [0032](0032-generalise-the-reviewer-into-the-hiring-framework.md) | Generalise the JD reviewer into the hiring framework's Phase 0 | Accepted 2026-11-08 |
| [0033](0033-a-separately-built-service-behind-the-proxy.md) | Run a separately built service behind the site's proxy, at a path | Accepted 2026-11-27 |
| [0034](0034-a-service-auth-level-for-programs.md) | A fourth auth level for programs: a scoped service token, checked by the same interceptor | Accepted 2026-12-15 |
| [0035](0035-a-company-is-served-as-an-opaque-group.md) | A respondent's company is served as an opaque group; its name needs a scope of its own | Accepted 2026-12-16 |
| [0036](0036-a-query-is-compiled-against-the-codebook.md) | A query is compiled against the codebook; nothing a caller sends becomes SQL | Accepted 2026-12-16 |
| [0037](0037-a-grouped-answer-says-nothing-about-a-small-group.md) | A grouped answer says nothing about fewer than k respondents, and one scope reads summaries only | Proposed 2026-12-17 |

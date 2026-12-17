"use client";

import { useActionState, useState } from "react";
import { useFormStatus } from "react-dom";

import { createServiceTokenAction, type CreateState } from "./actions";

const initial: CreateState = {};

const FIELD =
  "mt-1 block w-full border border-line-strong bg-canvas px-2 py-1.5 font-mono text-sm text-ink outline-none focus:border-accent";
const LABEL = "font-mono uppercase tracking-[0.14em] text-ink-3";

// The two kinds of token. One reads responses, and summaries of them.
// The other reads summaries only: it is for handing to a holder the
// owner trusts, which should see figures and is never served a response.
// It is least privilege, not anonymity (ADR 0037).
const KINDS = [
  {
    value: "rows",
    label: "Responses",
    note: "Rows of responses, and summaries of them. Choose which responses below.",
  },
  {
    value: "summaries",
    label: "Summaries only",
    scope: "pmw.read.aggregate",
    note: "Counts, averages and the like for groups of respondents, from the responses you accepted. It is never served a response, a respondent's id, a company or anything a respondent typed, or a group smaller than the minimum group size (5 unless the server is set otherwise). Give it only to a holder you trust: the figures are not anonymous, and someone set on it can work out one respondent's answers from them.",
  },
] as const;

// What each scope lets a token that reads responses read, in the words
// the page uses.
const SCOPES = [
  {
    value: "pmw.read.curated",
    label: "Curated",
    note: "Responses you accepted. Every token that reads responses has this one.",
    required: true,
  },
  {
    value: "pmw.read.usable",
    label: "Usable",
    note: "Every real response you have not excluded, reviewed or not.",
    required: false,
  },
  {
    value: "pmw.read.test",
    label: "Test runs",
    note: "Responses made from the test link. Never mixed with real ones.",
    required: false,
  },
  {
    value: "pmw.read.company",
    label: "Company names",
    note: "Adds each respondent's company name and key to the rows the other scopes read. Without it a token sees only a group id that does not say which company.",
    required: false,
  },
];

// Makes a token. The token it returns is shown once, here, and the
// panel says so; reloading the page loses it, which is the point.
export function CreatePanel({ site }: { site: string }) {
  const [state, formAction] = useActionState(createServiceTokenAction, initial);
  const [copied, setCopied] = useState("");
  const [kind, setKind] = useState<"rows" | "summaries">("rows");

  async function copy(what: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(what);
      setTimeout(() => setCopied(""), 2000);
    } catch {
      setCopied("");
    }
  }

  // The address the console is open at, so the command works against
  // the server the token was made on. Only read after a token exists,
  // which is after a click, so the server's render never differs.
  const origin = state.plaintext && typeof window !== "undefined" ? window.location.origin : site;
  const example = state.plaintext
    ? [
        `curl -sS ${origin}/api/career.v1.PmDataService/GetPmDataManifest \\`,
        `  -H "Authorization: Bearer ${state.plaintext}" \\`,
        `  -H "Content-Type: application/json" \\`,
        `  -H "Connect-Protocol-Version: 1" \\`,
        `  -d '{}'`,
      ].join("\n")
    : "";

  return (
    <div className="border border-line-strong bg-paper-2 p-4">
      <form action={formAction} className="grid gap-4">
        <div className="grid gap-3 sm:grid-cols-[1fr_10rem]">
          <label className="block text-xs">
            <span className={LABEL}>name</span>
            <input
              type="text"
              name="name"
              required
              maxLength={80}
              placeholder="who or what will hold it, e.g. analysis-agent"
              className={FIELD}
            />
          </label>
          <label className="block text-xs">
            <span className={LABEL}>lasts</span>
            <select name="days" defaultValue="90" className={FIELD}>
              <option value="30">30 days</option>
              <option value="90">90 days</option>
              <option value="365">365 days</option>
            </select>
          </label>
        </div>

        <fieldset className="m-0 border-0 p-0">
          <legend className={"text-xs " + LABEL}>kind</legend>
          <div className="mt-2 grid gap-2">
            {KINDS.map((k) => (
              <label key={k.value} className="flex items-start gap-3 text-sm text-ink">
                <input
                  type="radio"
                  name="kind"
                  value={k.value}
                  checked={kind === k.value}
                  onChange={() => setKind(k.value)}
                  className="mt-1"
                />
                <span>
                  <span className="font-medium">{k.label}</span>
                  {"scope" in k ? (
                    <>
                      {" "}
                      <code className="font-mono text-xs text-ink-3">{k.scope}</code>
                    </>
                  ) : null}
                  <span className="block text-xs text-ink-3">{k.note}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>

        <fieldset
          className={"m-0 border-0 p-0" + (kind === "summaries" ? " opacity-50" : "")}
          disabled={kind === "summaries"}
          data-testid="row-scopes"
        >
          <legend className={"text-xs " + LABEL}>may read</legend>
          <div className="mt-2 grid gap-2">
            {SCOPES.map((s) => (
              <label key={s.value} className="flex items-start gap-3 text-sm text-ink">
                <input
                  type="checkbox"
                  name="scopes"
                  value={s.value}
                  defaultChecked={s.required}
                  disabled={s.required}
                  className="mt-1"
                />
                <span>
                  <span className="font-medium">{s.label}</span>{" "}
                  <code className="font-mono text-xs text-ink-3">{s.value}</code>
                  <span className="block text-xs text-ink-3">{s.note}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>

        <div className="grid gap-3 sm:grid-cols-[1fr_auto] sm:items-end">
          <label className="block text-xs">
            <span className={LABEL}>reason (optional)</span>
            <input
              type="text"
              name="reason"
              maxLength={1000}
              placeholder="what it is for"
              className={FIELD}
            />
          </label>
          <SubmitBtn />
        </div>
      </form>

      {state.error ? (
        <p
          role="alert"
          className="mt-3 border-l-2 border-signal bg-signal-soft/50 px-3 py-2 text-xs text-ink"
        >
          {state.error}
        </p>
      ) : null}

      {state.plaintext ? (
        <div className="mt-4 border-t border-line pt-4" data-testid="new-token">
          <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-signal">
            token · shown once · copy it now
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-3">
            <code
              data-testid="token-plaintext"
              className="select-all break-all border border-line-strong bg-canvas px-2 py-1 font-mono text-sm text-ink"
            >
              {state.plaintext}
            </code>
            <CopyBtn
              label={copied === "token" ? "Copied" : "Copy token"}
              onClick={() => copy("token", state.plaintext ?? "")}
            />
          </div>
          <dl className="mt-3 grid gap-1 font-mono text-xs sm:grid-cols-[6rem_1fr]">
            <dt className="text-ink-3">name</dt>
            <dd className="m-0 text-ink">{state.name}</dd>
            <dt className="text-ink-3">may read</dt>
            <dd className="m-0 text-ink">{(state.scopes ?? []).join(", ")}</dd>
            <dt className="text-ink-3">expires</dt>
            <dd className="m-0 text-ink">
              {state.expiresAt ? new Date(state.expiresAt).toISOString().slice(0, 10) : ""}
            </dd>
          </dl>
          <p className="mt-3 max-w-2xl text-xs leading-relaxed text-ink-3">
            Only a hash of this token is kept, so it cannot be shown
            again. If it is lost, revoke it below and make another. Send
            it in the Authorization header and nowhere else. A first
            call to check it works:
          </p>
          <pre className="mt-2 overflow-x-auto border border-line bg-canvas p-3 font-mono text-xs leading-relaxed text-ink-2">
            {example}
          </pre>
          <div className="mt-2">
            <CopyBtn
              label={copied === "curl" ? "Copied" : "Copy command"}
              onClick={() => copy("curl", example)}
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}

function CopyBtn({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="inline-flex h-[30px] items-center border border-accent px-3 font-mono text-[11px] uppercase tracking-[0.14em] text-accent hover:bg-accent hover:text-white"
    >
      {label}
    </button>
  );
}

function SubmitBtn() {
  const { pending } = useFormStatus();
  return (
    <button
      type="submit"
      disabled={pending}
      className="inline-flex h-[34px] items-center border border-accent bg-accent px-3 font-mono text-[11px] uppercase tracking-[0.14em] text-white hover:bg-accent-hover disabled:cursor-not-allowed disabled:opacity-50"
    >
      {pending ? "Creating…" : "Create token"}
    </button>
  );
}

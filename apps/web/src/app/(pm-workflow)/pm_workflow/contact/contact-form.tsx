"use client";

import { useState } from "react";
import Link from "next/link";

import { ConnectError } from "@connectrpc/connect";

import { Turnstile } from "@/components/turnstile";
import { SupportCategory } from "@/gen/career/v1/contact_pb";
import { pmwContactClient } from "@/lib/pm-workflow-client";

import { Choice } from "../choice";
import { FIELD } from "../field-style";
import { testSuffix } from "../test-run";

// The survey's own contact form (FSD FR-PMW-15). It writes through the
// contact service under the survey's category, which the api stores
// with no account, no address hash and no browser string, and sends on
// to the owner. A removal request carries the respondent's user_id; a
// question carries none unless the sender writes it in.

const LABEL = "font-mono text-[11px] tracking-[0.14em] text-ink-3 uppercase";

export type About = "question" | "removal";

// The shape pmworkflow.NewPublicID makes. Checked here so a typo is
// caught before the bot check spends its one-use token.
const ID_RE = /^pmw_[a-z2-7]{12}$/;

export function ContactForm({
  initialAbout,
  initialId,
  test,
  turnstileSiteKey,
}: {
  initialAbout: About;
  initialId: string;
  // The page was opened from the survey's test link.
  test: boolean;
  turnstileSiteKey: string;
}) {
  const [about, setAbout] = useState<About>(initialAbout);
  const [id, setId] = useState(initialId);
  const [message, setMessage] = useState("");
  const [reply, setReply] = useState("");
  const [token, setToken] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [sent, setSent] = useState<{ about: About; id: string; reply: string } | null>(null);

  async function send(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setError("");
    const cleanId = id.trim().toLowerCase();
    const body = message.trim();
    const address = reply.trim();
    if (about === "removal" && !ID_RE.test(cleanId)) {
      setError(
        "That user_id does not look right. It starts with pmw_ and has 12 more letters and digits, as shown on the thank-you page.",
      );
      return;
    }
    if (about === "question" && !body) {
      setError("Please write your message.");
      return;
    }
    setBusy(true);
    try {
      await pmwContactClient.submitContact({
        category: SupportCategory.PM_WORKFLOW,
        subject: about === "removal" ? "Remove my response" : "Question about the survey",
        message: body || "Please remove my response.",
        email: address,
        pmwRespondentId: about === "removal" ? cleanId : "",
        pmwTest: test,
        turnstileToken: token,
      });
      setSent({ about, id: cleanId, reply: address });
    } catch (err) {
      setError(err instanceof ConnectError ? err.rawMessage : "Sending failed. Please try again in a minute.");
      setAttempt((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  if (sent) {
    return (
      <div role="status" className="mt-10 rounded-md border border-line-strong bg-paper-2 px-5 py-4">
        <p className={LABEL}>Sent</p>
        {sent.about === "removal" ? (
          <p className="mt-2 text-base leading-relaxed text-ink-2">
            Your request is in. The response <span className="font-mono text-ink">{sent.id}</span> will be deleted.
          </p>
        ) : (
          <p className="mt-2 text-base leading-relaxed text-ink-2">
            Thank you for writing.
            {sent.reply ? (
              <>
                {" "}
                Any answer will go to <span className="text-ink">{sent.reply}</span>.
              </>
            ) : null}
          </p>
        )}
        <p className="mt-4 text-sm">
          <Link href={`/pm_workflow${testSuffix(test)}`} className="text-accent">
            Back to the survey
          </Link>
        </p>
      </div>
    );
  }

  return (
    <form onSubmit={send} className="mt-10 space-y-8" noValidate>
      <fieldset>
        <legend className={LABEL}>What is this about?</legend>
        <div className="mt-3 flex flex-wrap gap-2">
          <Choice name="about" checked={about === "question"} onChange={() => setAbout("question")}>
            A question or comment
          </Choice>
          <Choice name="about" checked={about === "removal"} onChange={() => setAbout("removal")}>
            Remove my response
          </Choice>
        </div>
      </fieldset>

      {about === "removal" ? (
        <label className="block">
          <span className={LABEL}>Your user_id</span>
          <input
            className={`${FIELD} mt-2 font-mono`}
            value={id}
            onChange={(e) => setId(e.target.value)}
            placeholder="pmw_..."
            maxLength={40}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            aria-describedby="id-help"
          />
          <span id="id-help" className="mt-2 block text-sm leading-relaxed text-ink-3">
            It was shown on the thank-you page after you submitted, and starts with pmw_. Lost it? Choose a question
            instead and say so. If you left an email address in the survey, give that same address below so your
            response can be found.
          </span>
        </label>
      ) : null}

      <label className="block">
        <span className={LABEL}>{about === "removal" ? "Anything to add? (optional)" : "Your message"}</span>
        <textarea
          className={`${FIELD} mt-2 min-h-32`}
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          maxLength={4000}
        />
      </label>

      <label className="block">
        <span className={LABEL}>Reply address (optional)</span>
        <input
          type="email"
          className={`${FIELD} mt-2`}
          value={reply}
          onChange={(e) => setReply(e.target.value)}
          maxLength={200}
          autoComplete="email"
          aria-describedby="reply-help"
        />
        <span id="reply-help" className="mt-2 block text-sm leading-relaxed text-ink-3">
          Only if you would like an answer. It is used to reply to this message and for nothing else, and it is never
          added to the survey data.
        </span>
      </label>

      <div>
        <Turnstile siteKey={turnstileSiteKey} action="pm-workflow-contact" resetOn={attempt} onToken={setToken} />
        {error ? (
          <p role="alert" className="mt-4 text-sm text-signal">
            {error}
          </p>
        ) : null}
        <button
          type="submit"
          disabled={busy}
          className="mt-6 rounded-md bg-accent px-8 py-3 font-mono text-[11px] tracking-[0.14em] text-canvas uppercase disabled:opacity-50"
        >
          {busy ? "Sending..." : "Send"}
        </button>
      </div>
    </form>
  );
}

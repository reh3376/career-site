"use server";

import { revalidatePath } from "next/cache";

import { callApi } from "@/lib/api-fetch";
import { getSessionCookie } from "@/lib/session";

// Server actions behind /admin/service-tokens (FSD FR-PMD-02). Each
// reports what the API said, so a refused creation can be read.

export type CreateState = {
  plaintext?: string;
  id?: string;
  name?: string;
  scopes?: string[];
  expiresAt?: string;
  error?: string;
};

// The scopes a token that reads responses can hold, in the contract's
// order. The first is on every such token: it is the scope that reads a
// row, and the others add to what it reads.
const SCOPES = ["pmw.read.curated", "pmw.read.usable", "pmw.read.test", "pmw.read.company"];
// The scope of the other kind of token, which holds it alone: one that
// reads summaries of groups and never a response.
const SUMMARIES = "pmw.read.aggregate";
const DAYS = [30, 90, 365];

async function readError(resp: Response): Promise<string> {
  let msg = `HTTP ${resp.status}`;
  try {
    const j = (await resp.json()) as { message?: string };
    if (j.message) msg = j.message;
  } catch {
    /* keep the status */
  }
  return msg;
}

// Creates a token. The plaintext comes back in the state for this one
// render and is stored nowhere: the server keeps only a hash of it.
export async function createServiceTokenAction(
  _prev: CreateState,
  formData: FormData,
): Promise<CreateState> {
  const name = String(formData.get("name") ?? "").trim().slice(0, 80);
  const reason = String(formData.get("reason") ?? "").trim().slice(0, 1000);
  const picked = new Set(formData.getAll("scopes").map(String));
  // What was ticked under the other kind is not sent with it: a
  // summaries-only token holds its one scope and nothing else.
  const scopes =
    formData.get("kind") === "summaries"
      ? [SUMMARIES]
      : SCOPES.filter((s) => s === SCOPES[0] || picked.has(s));
  const days = Number(formData.get("days") ?? 90);
  if (!name) return { error: "Give the token a name." };
  if (!DAYS.includes(days)) return { error: "A token lasts 30, 90 or 365 days." };

  const cookie = await getSessionCookie();
  if (!cookie) return { error: "Not signed in." };

  let resp: Response;
  try {
    resp = await callApi({
      path: "/api/career.v1.AdminService/CreateServiceToken",
      body: { name, scopes, expiresInDays: days, reason },
      cookie,
    });
  } catch (e) {
    return { error: e instanceof Error ? e.message : "The request did not reach the API." };
  }
  if (!resp.ok) return { error: await readError(resp) };

  const j = (await resp.json()) as {
    plaintext?: string;
    token?: { id?: string; name?: string; scopes?: string[]; expiresAt?: string };
  };
  revalidatePath("/admin/service-tokens", "layout");
  return {
    plaintext: j.plaintext,
    id: j.token?.id,
    name: j.token?.name,
    scopes: j.token?.scopes,
    expiresAt: j.token?.expiresAt,
  };
}

export async function revokeServiceTokenAction(formData: FormData): Promise<void> {
  const tokenId = String(formData.get("tokenId") ?? "");
  const reason = String(formData.get("reason") ?? "").trim().slice(0, 1000);
  if (!tokenId) return;
  const cookie = await getSessionCookie();
  if (!cookie) return;
  await callApi({
    path: "/api/career.v1.AdminService/RevokeServiceToken",
    body: { tokenId, reason },
    cookie,
  }).catch(() => undefined);
  revalidatePath("/admin/service-tokens", "layout");
}

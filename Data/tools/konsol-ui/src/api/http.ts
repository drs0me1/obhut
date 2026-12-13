// Requests to Konsol's root backend. Every /api/* request carries X-Konsol (the CSRF rule, DD-147/180); nothing is
// cached. Konsol is reached only over the tailnet (Caddy answers 403 elsewhere), so there is no sign-in: any
// failure is an ApiError carrying the backend's own message.
import type { Hata } from "./sema";

export class ApiError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export const KONSOL_HEADERS: Readonly<Record<string, string>> = Object.freeze({ "X-Konsol": "1" });

const isHata = (body: unknown): body is Hata =>
  typeof body === "object" && body !== null && typeof (body as { error?: unknown }).error === "string";

async function failure(res: Response): Promise<ApiError> {
  let body: unknown = null;
  try {
    body = await res.json();
  } catch {
    body = null;
  }
  return new ApiError(res.status, isHata(body) ? body.error : `Sunucu yanıtı: HTTP ${res.status}`);
}

async function reply(res: Response): Promise<unknown> {
  if (!res.ok) throw await failure(res);
  try {
    return await res.json();
  } catch {
    return null;
  }
}

export async function getJson(path: string): Promise<unknown> {
  return reply(await fetch(path, { headers: KONSOL_HEADERS, credentials: "same-origin", cache: "no-store" }));
}

/** POST with a JSON body; the backend refuses any other content type (body_json). */
export async function postJson(path: string, body: unknown): Promise<unknown> {
  return reply(
    await fetch(path, {
      method: "POST",
      headers: { ...KONSOL_HEADERS, "Content-Type": "application/json" },
      credentials: "same-origin",
      cache: "no-store",
      body: JSON.stringify(body),
    }),
  );
}

/** A file the page shows or saves once and forgets (a WireGuard QR code or device profile, which carry a
    private key): fetched only when asked, never from or into the browser's cache. The caller turns it into
    an object URL and revokes that right after use. */
export async function getBlob(path: string): Promise<Blob> {
  const res = await fetch(path, { headers: KONSOL_HEADERS, credentials: "same-origin", cache: "no-store" });
  if (!res.ok) throw await failure(res);
  return res.blob();
}

/** A plain-text reply (a journal: route flag text). */
export async function getText(path: string): Promise<string> {
  const res = await fetch(path, { headers: KONSOL_HEADERS, credentials: "same-origin", cache: "no-store" });
  if (!res.ok) throw await failure(res);
  return res.text();
}

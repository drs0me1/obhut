// How Paylaşımlar (phase 4b, DD-267) says things: a share's state, the address split for Infuse, the expiry, the
// rules the form checks before the server checks them again (panel/master_shares.py: USER_RE, parts(), the
// password rules) and the password generator.
import type { Paylasim, Paylasimlar } from "../../../api/sema";
import type { ShareDays } from "../../../api/paylasim";
import type { Tone } from "../../../components/ui/types";
import { dateTime } from "../../../format";

export const DURATIONS: readonly { days: ShareDays; text: string }[] = [
  { days: 1, text: "1 gün" },
  { days: 7, text: "7 gün" },
  { days: 30, text: "30 gün" },
  { days: 0, text: "Süresiz" },
];

export const PERMISSIONS: readonly { id: "ro" | "rw"; text: string }[] = [
  { id: "ro", text: "Salt okunur" },
  { id: "rw", text: "Okuma ve yazma" },
];

/** A share's state: open, closed (by the operator), its folder gone, its time up, or unusable otherwise. */
export function shareState(s: Pick<Paylasim, "enabled" | "available" | "expired" | "active">): { text: string; tone: Tone } {
  if (s.active) return { text: "Açık", tone: "ok" };
  if (!s.enabled) return { text: "Kapalı", tone: "neutral" };
  if (!s.available) return { text: "Klasör bulunamadı", tone: "danger" };
  if (s.expired) return { text: "Süresi doldu", tone: "warning" };
  return { text: "Kullanılamıyor", tone: "warning" };
}

export function expiryText(c: Pick<Paylasim, "expires" | "expired">): string {
  if (c.expires === null) return "Süresiz";
  return `${c.expired ? "Süresi doldu" : "Bitiş"} · ${dateTime(c.expires)}`;
}

export interface Endpoint {
  url: string;
  host: string;
  port: string;
  path: string;
}

/** The address as Infuse asks for it (WebDAV over plain HTTP inside Tailscale, host, port, path); null for no,
    a broken or a non-http address. */
export function endpointOf(url: string): Endpoint | null {
  if (!url) return null;
  let u: URL;
  try {
    u = new URL(url);
  } catch {
    return null;
  }
  if (u.protocol !== "http:") return null;
  return { url, host: u.hostname, port: u.port || "80", path: u.pathname };
}

/** The folder's place on the server ("/srv/Filmler"); just the share's path while the root is unknown. */
export function fullPath(root: string, path: string): string {
  const base = root.replace(/\/+$/, "");
  return base ? `${base}/${path}` : path;
}

/** A folder path as the share manager keeps it: no leading, trailing or doubled slashes. */
export const cleanPath = (path: string): string => path.split("/").filter(Boolean).join("/");

/** Why a folder cannot be shared, by the share manager's own rule (parts()); "" when it can. */
export function pathProblem(path: string): string {
  const parts = path.split("/").filter(Boolean);
  if (!parts.length) return "Paylaşılacak klasörü seçin.";
  // The code points below 32 and 127 (control characters), spelt out: the rule is the server's.
  const control = (p: string) => [...p].some((ch) => (ch.codePointAt(0) ?? 0) < 32 || ch.codePointAt(0) === 127);
  if (parts.length > 64 || parts.some((p) => p.startsWith(".") || p.includes("\\") || control(p) || new TextEncoder().encode(p).length > 255)) {
    return "Kök, gizli/iç klasörler ve geçersiz yollar paylaşılamaz.";
  }
  return "";
}

export const USER_RE = /^[A-Za-z0-9][A-Za-z0-9._-]{2,31}$/;

export function usernameProblem(name: string, items: readonly Paylasim[], own = ""): string {
  if (!name) return "Kullanıcı adını yazın.";
  if (!USER_RE.test(name)) return "Kullanıcı adı 3–32 harf/rakam veya . _ - içermeli; harf ya da rakamla başlamalı.";
  if (items.some((s) => s.id !== own && s.username.toLowerCase() === name.toLowerCase())) return "Bu kullanıcı adı başka bir paylaşımda kullanılıyor.";
  return "";
}

/** The share manager's password rules; on an edit an empty password keeps the saved one. */
export function passwordProblem(password: string, required: boolean): string {
  if (!password) return required ? "Parola yazın ya da üretin (en az 8 karakter)." : "";
  if (password.length < 8) return "Parola en az 8 karakter olmalı.";
  if (password.length > 256) return "Parola en çok 256 karakter olabilir.";
  if (password.includes(":") || [...password].some((ch) => (ch.codePointAt(0) ?? 0) < 32)) return "Parolada : ve kontrol karakteri olamaz.";
  return "";
}

/** 20 random bytes as 40 hexadecimal digits (getRandomValues works over plain HTTP too). */
export function generatePassword(): string {
  const values = new Uint8Array(20);
  crypto.getRandomValues(values);
  return Array.from(values, (v) => v.toString(16).padStart(2, "0")).join("");
}

const limit = (limits: Paylasimlar["limits"], key: string, fallback: number): number => {
  const v = limits[key];
  return typeof v === "number" && Number.isFinite(v) ? v : fallback;
};

/** The WebDAV listener's budgets in words (DD-180, DD-181), from the share manager's limits. */
export function limitsText(limits: Paylasimlar["limits"]): string {
  const failures = limit(limits, "auth_failures", 5);
  const window = limit(limits, "auth_window_seconds", 60);
  const block = Math.round(limit(limits, "auth_block_seconds", 300) / 60);
  return `Sınırlar: ${window} saniyede ${failures} hatalı giriş → ${block} dakika engel; en çok ${limit(limits, "tail_connections", 64)} eşzamanlı bağlantı.`;
}

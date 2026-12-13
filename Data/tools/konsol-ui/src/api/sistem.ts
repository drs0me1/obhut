// Sistem's reads and actions (DD-266, phase 4a): repair and its log, the update, the reboot and the backup (DD-306). Paths and shapes come from sema.ts (generated from
// panel/master_api.py); a reply without its expected shape is an error, and a list item without its
// expected fields is left out.
import {
  YOLLAR,
  type Guncelleme,
  type GuncellemeBasladi,
  type Onarim,
  type OnarimBasladi,
  type Yedek,
  type YenidenBaslatma,
} from "./sema";
import { ApiError, KONSOL_HEADERS, getJson, postJson } from "./http";
import { isObject, isText, shaped } from "./konsol";

const isNumber = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);

/** The backend's own words from an error reply, or the status. */
export async function errorOf(res: Response): Promise<string> {
  let body: unknown = null;
  try {
    body = await res.json();
  } catch {
    body = null;
  }
  return isObject(body) && isText(body.error) ? body.error : `Sunucu yanıtı: HTTP ${res.status}`;
}

export async function readRepairReport(): Promise<Onarim> {
  const value = shaped<Onarim>(await getJson(YOLLAR.onarim), (v) => typeof v.calisiyor === "boolean");
  const r = value.rapor;
  const report = isObject(r) && Array.isArray(r.adimlar) && isText(r.durum)
    ? { ...r, adimlar: r.adimlar.filter((s) => isObject(s) && isText(s.ad) && isText(s.durum)) }
    : null;
  return { ...value, kurulu: value.kurulu !== false, rapor: report };
}

export async function startRepairRun(kip: "onar" | "denetle"): Promise<OnarimBasladi> {
  return shaped(await postJson(YOLLAR.onarim_baslat, { kip }), (v) => isText(v.kip));
}

/** master-onar's journal for 72 hours or a week: a plain-text reply (route flag text). */
export async function readRepairLog(span: "72s" | "7g"): Promise<string> {
  const res = await fetch(`${YOLLAR.onarim_gunlugu}?sure=${span}`, { headers: KONSOL_HEADERS, credentials: "same-origin", cache: "no-store" });
  if (!res.ok) throw new ApiError(res.status, await errorOf(res));
  return res.text();
}

export function isUpdate(v: Record<string, unknown>): boolean {
  return isText(v.kurulu) && typeof v.yeni === "boolean" && isObject(v.is) && isText(v.is.durum);
}

export async function readUpdate(fresh = false): Promise<Guncelleme> {
  return shaped<Guncelleme>(await getJson(YOLLAR.guncelleme + (fresh ? "?yenile=1" : "")), isUpdate);
}

export async function startUpdate(surum: string, commit: string): Promise<GuncellemeBasladi> {
  return shaped(await postJson(YOLLAR.guncelleme_baslat, { surum, commit }), (v) => isText(v.surum));
}

export async function reboot(): Promise<YenidenBaslatma> {
  return shaped(await postJson(YOLLAR.yeniden_baslat, {}), (v) => isNumber(v.sure));
}

/** The backups on the server and the last backup run; a listed file without its fields is left out. */
export async function readBackups(): Promise<Yedek> {
  const value = shaped<Yedek>(await getJson(YOLLAR.yedek), (v) => typeof v.kurulu === "boolean" && Array.isArray(v.dosyalar));
  const job = value.is;
  return {
    ...value,
    is: isObject(job) && isText(job.durum) ? job : null,
    dosyalar: value.dosyalar.filter((f) => isObject(f) && isText(f.ad) && isNumber(f.boyut) && isNumber(f.tarih)),
  };
}

export async function startBackup(parola: string): Promise<void> {
  await postJson(YOLLAR.yedek_al, { parola });
}

/** A backup's download address: a plain link (the backend lets this read through without X-Konsol, same origin only). */
export function backupUrl(name: string): string {
  return YOLLAR.yedek_dosya.replace("{yedek}", encodeURIComponent(name));
}

// The settings transaction with its dry run (DD-258), through which the local names, the local domain and
// WireGuard's planned actions go, and the local names' read. Paths and shapes come from sema.ts (generated from
// panel/master_api.py); every reply is checked before a page shows it, and a list item without its expected
// fields is left out.
import {
  YOLLAR,
  type Adlar,
  type AyarIstegi,
  type AyarPlani,
  type AyarSonucu,
  type Tamam,
} from "./sema";
import { getJson, postJson } from "./http";
import { isObject, isText, shaped } from "./konsol";

const isList = Array.isArray;
const isNumber = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);
const isBool = (v: unknown): v is boolean => typeof v === "boolean";

function isPlan(v: unknown): v is AyarPlani {
  return isObject(v) && isText(v.revizyon) && isNumber(v.onay_sn) && isList(v.degisiklikler) && isList(v.etkiler) && isList(v.uyarilar) && isBool(v.uygulanabilir);
}

function cleanPlan(plan: AyarPlani): AyarPlani {
  return {
    ...plan,
    degisiklikler: plan.degisiklikler.filter((d) => isObject(d) && isText(d.alan) && isText(d.islem) && isText(d.nesne)),
    etkiler: plan.etkiler.filter(isText),
    uyarilar: plan.uyarilar.filter((u) => isObject(u) && isText(u.metin)),
  };
}

export async function planSettings(request: AyarIstegi): Promise<AyarPlani> {
  return cleanPlan(shaped<AyarPlani>(await postJson(YOLLAR.ayarlar_plan, request), isPlan));
}

export async function applySettings(request: AyarIstegi): Promise<AyarSonucu> {
  return shaped<AyarSonucu>(await postJson(YOLLAR.ayarlar_uygula, request), (v) => "pending" in v && (v.pending === null || isObject(v.pending)));
}

export async function confirmChange(id: string): Promise<Tamam> {
  return shaped<Tamam>(await postJson(YOLLAR.ayarlar_onayla, { id }), () => true);
}

export async function rollBackChange(id: string): Promise<Tamam> {
  return shaped<Tamam>(await postJson(YOLLAR.ayarlar_geri_al, { id }), () => true);
}

export async function discardChange(id: string): Promise<Tamam> {
  return shaped<Tamam>(await postJson(YOLLAR.ayarlar_birak, { id, confirm: "onayla" }), () => true);
}

export async function readNames(): Promise<Adlar> {
  const value = shaped<Adlar>(await getJson(YOLLAR.adlar), (v) => isText(v.revizyon) && isText(v.alan) && isList(v.adlar) && isList(v.kayitlar));
  return {
    ...value,
    // The managed names are read-only (Konsol's and the download service's).
    adlar: value.adlar.filter((a) => isObject(a) && isText(a.ad)),
    kayitlar: value.kayitlar.filter((r) => isObject(r) && isText(r.name) && isText(r.target) && isBool(r.enabled)),
    yonlendirme: value.yonlendirme === true,
    sunucular: isList(value.sunucular) ? value.sunucular.filter(isText) : [],
    hatalar: isList(value.hatalar) ? value.hatalar.filter(isText) : [],
  };
}

// Tüneller (DD-299): the tunnel hub's machines (agents) and tunnels (rules) under /api/konsol/tunel. The backend
// passes the hub's own shapes through; a new or reinstalled machine's reply carries only its install commands
// (a one-time code, 15 minutes), never its token. Paths and shapes come from sema.ts; {name} and {kural} are
// filled in encoded.
import { YOLLAR, type Tunel, type TunelAjani, type TunelKuralIstegi, type TunelKurulum, type TunelTanima } from "./sema";
import { getJson, postJson } from "./http";
import { isObject, isText, shaped } from "./konsol";

function at(template: string, params: { name?: string; kural?: string }): string {
  return template.replace(/\{(name|kural)\}/g, (_: string, key: "name" | "kural") => encodeURIComponent(params[key] ?? ""));
}

function isAgent(v: unknown): v is TunelAjani {
  return isObject(v) && isText(v.name) && typeof v.online === "boolean" && Array.isArray(v.services);
}

/** The hub, its machines and its tunnels. */
export async function readTunel(): Promise<Tunel> {
  const v = shaped<Tunel>(await getJson(YOLLAR.tunel), (d) => isObject(d.merkez) && Array.isArray(d.ajanlar) && Array.isArray(d.kurallar));
  return { merkez: v.merkez, ajanlar: v.ajanlar.filter(isAgent), kurallar: v.kurallar.filter((r) => isObject(r) && isText(r.id)) };
}

const isInstall = (d: Record<string, unknown>) => isText(d.name) && isObject(d.install) && isText(d.install.linux);

/** A new machine: its install commands. */
export async function addAgent(name: string): Promise<TunelKurulum> {
  return shaped<TunelKurulum>(await postJson(YOLLAR.tunel_ajan_ekle, { name }), isInstall);
}

/** New install commands for a machine; its old key works until the new one connects. */
export async function reinstallAgent(name: string): Promise<TunelKurulum> {
  return shaped<TunelKurulum>(await postJson(at(YOLLAR.tunel_ajan_kur, { name }), {}), isInstall);
}

export async function removeAgent(name: string): Promise<void> {
  await postJson(at(YOLLAR.tunel_ajan_kaldir, { name }), {});
}

/** The machine's display name ("" removes it). */
export async function labelAgent(name: string, label: string): Promise<void> {
  await postJson(at(YOLLAR.tunel_ajan_etiket, { name }), { label });
}

/** Reads the machine's listening services again (up to 15 s). */
export async function scanAgent(name: string): Promise<TunelAjani> {
  return shaped<TunelAjani>(await postJson(at(YOLLAR.tunel_ajan_tara, { name }), {}), (d) => isAgent(d));
}

/** Asks what one of the machine's ports is. */
export async function probeAgent(name: string, addr: string): Promise<TunelTanima> {
  return shaped<TunelTanima>(await postJson(at(YOLLAR.tunel_ajan_tani, { name }), { addr }), (d) => isText(d.kind));
}

export async function addRule(rule: TunelKuralIstegi): Promise<void> {
  await postJson(YOLLAR.tunel_kural_ekle, rule);
}

export async function updateRule(id: string, rule: TunelKuralIstegi): Promise<void> {
  await postJson(at(YOLLAR.tunel_kural_degistir, { kural: id }), rule);
}

export async function removeRule(id: string): Promise<void> {
  await postJson(at(YOLLAR.tunel_kural_kaldir, { kural: id }), {});
}

// İndirme (generation 3, DD-295): the download service's view, its actions, the image check and update, and its
// journal. Paths and shapes come from sema.ts (generated from panel/master_api.py); a reply without its expected
// shape is an error.
import { YOLLAR, type Indirme, type IndirmeEylemi, type IndirmeImaji } from "./sema";
import { ApiError, KONSOL_HEADERS, getJson, postJson } from "./http";
import { isObject, isText, shaped } from "./konsol";
import { errorOf } from "./sistem";

/** The service, its address, the torrent port, the pinned image and the image update's state. */
export async function readIndirme(): Promise<Indirme> {
  const v = shaped<Indirme>(await getJson(YOLLAR.indirme), (d) => isText(d.durum) && isObject(d.torrent));
  const g = v.guncelleme;
  return {
    ...v,
    adres: isText(v.adres) ? v.adres : "",
    imaj: isText(v.imaj) ? v.imaj : "",
    kanal: isText(v.kanal) ? v.kanal : "",
    guncelleniyor: v.guncelleniyor === true,
    guncelleme: isObject(g) && isText(g.durum) ? { durum: g.durum, mesaj: isText(g.mesaj) ? g.mesaj : "", bitis: typeof g.bitis === "number" ? g.bitis : null } : null,
  };
}

/** Start, stop, restart, open or close the torrent port; the reply comes when the service has settled (up to
    about five minutes). */
export async function actIndirme(eylem: IndirmeEylemi["eylem"]): Promise<void> {
  await postJson(YOLLAR.indirme_eylem, { eylem });
}

/** Whether the image's channel has a newer image than the pinned one (asks the registry: slow). */
export async function checkImage(): Promise<IndirmeImaji> {
  return shaped<IndirmeImaji>(await getJson(YOLLAR.indirme_imaj), (d) => d.durum === "guncel" || d.durum === "yeni" || d.durum === "denetlenemedi");
}

/** Starts the image update as a job of its own; `guncelleniyor` in the view follows it. */
export async function startImageUpdate(): Promise<void> {
  await postJson(YOLLAR.indirme_imaj_guncelle, {});
}

/** The service's journal, its last 400 lines: a plain-text reply. */
export async function readIndirmeLog(): Promise<string> {
  const res = await fetch(YOLLAR.indirme_gunlugu, { headers: KONSOL_HEADERS, credentials: "same-origin", cache: "no-store" });
  if (!res.ok) throw new ApiError(res.status, await errorOf(res));
  return res.text();
}

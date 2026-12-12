// Git (DD-301): the Git server's view and its actions. Paths and shapes come from sema.ts (generated from
// panel/master_api.py); a reply without its expected shape is an error.
import { YOLLAR, type Git, type GitEylemi } from "./sema";
import { postJson, getJson } from "./http";
import { isText, shaped } from "./konsol";

/** The service, its address, its version and how many repositories it keeps. */
export async function readGit(): Promise<Git> {
  const v = shaped<Git>(await getJson(YOLLAR.git), (d) => isText(d.durum));
  return { ...v, adres: isText(v.adres) ? v.adres : "", surum: isText(v.surum) ? v.surum : "", depolar: typeof v.depolar === "number" ? v.depolar : null };
}

/** Start, stop or restart; the reply comes when the service has settled. */
export async function actGit(eylem: GitEylemi["eylem"]): Promise<void> {
  await postJson(YOLLAR.git_eylem, { eylem });
}

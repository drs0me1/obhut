// The server's live facts as the shell shows them (DD-258, DD-286/287): the sidebar's cards and Genel (DD-298) read
// the same values. Each value is checked: an event may carry only part of the object.
import { computed } from "vue";
import { checkLevel, live, type Level } from "./live";
import { UNKNOWN, bytes, fold, shortVersion, uptime } from "./format";

const num = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);

export const hostLine = computed(() => {
  const k = live.kaynaklar;
  if (!k?.host) return UNKNOWN;
  return k.domain ? `${k.host} · panel.${k.domain}` : k.host;
});

export const tailscale = computed<{ level: Level | "unknown"; text: string; detail: string }>(() => {
  const check = live.saglik?.checks.find((c) => c.id === "tailscale" || fold(c.name ?? "") === "tailscale");
  if (check) {
    const level = checkLevel(check.status);
    const text = level === "ok" ? "Tailscale bağlı" : level === "warning" ? "Tailscale: dikkat" : "Tailscale: sorun var";
    return { level, text, detail: check.detail ?? "" };
  }
  const k = live.kaynaklar;
  if (k) return k.net?.tailscale ? { level: "ok", text: "Tailscale bağlı", detail: k.net.tailscale } : { level: "warning", text: "Tailscale adresi yok", detail: "" };
  return { level: "unknown", text: `Tailscale ${UNKNOWN}`, detail: "" };
});

export const cpu = computed(() => {
  const v = live.kaynaklar?.cpu;
  return num(v) ? v : null;
});
export const cores = computed(() => (num(live.kaynaklar?.cores) ? `${live.kaynaklar.cores} çekirdek` : UNKNOWN));
export const memory = computed(() => {
  const m = live.kaynaklar?.mem;
  if (!m || !num(m.total) || !num(m.used) || m.total <= 0) return null;
  return { text: `${bytes(m.used)} / ${bytes(m.total)}`, value: (100 * m.used) / m.total };
});
export const disk = computed(() => {
  const d = live.kaynaklar?.disk;
  if (!d || !num(d.total) || !num(d.free) || d.total <= 0) return null;
  const used = Math.max(0, d.total - d.free);
  return { text: `${bytes(used)} / ${bytes(d.total)}`, value: (100 * used) / d.total };
});

/** The system, how long it has been up, its addresses. */
export const serverFacts = computed(() => {
  const k = live.kaynaklar;
  const text = (v: unknown) => (typeof v === "string" && v ? v : UNKNOWN);
  return { os: text(k?.os), uptime: uptime(k?.uptime), tailscale: text(k?.net?.tailscale), wan: text(k?.net?.wan) };
});

// DD-260: the version people see ("1.0.0"); the build number ("v2-242") when the server names none.
export const version = computed(
  () => live.kaynaklar?.surum || live.guncelleme?.kurulu_surum || shortVersion(live.kaynaklar?.version || live.guncelleme?.kurulu),
);
export const update = computed<{ text: string; fresh: boolean } | null>(() => {
  const g = live.guncelleme;
  if (!g) return null;
  if (g.hata) return { text: "denetlenemedi", fresh: false };
  return g.yeni === true ? { text: "yeni sürüm var", fresh: true } : { text: "güncel", fresh: false };
});

// The shell's live data (DD-258). Every value starts unknown (null) and is shown as "—" until the server
// answers; a failed read keeps the last known value. The event stream (api/olaylar.ts) pushes resources,
// health, running jobs and the pending settings change. When the stream is unavailable (404, 503, no
// ReadableStream) or keeps failing, the same data is polled: resources every 10 s, health every 60 s, jobs
// and the pending change every 5 s. The update check is read every 60 s in both modes, and again whenever an
// update job starts or ends. Hidden pages do not poll. `ayarSurumu` rises whenever the saved settings may have
// changed (a change committed, confirmed or rolled back), so pages that show them read them again.
import { computed, reactive } from "vue";
import {
  YOLLAR,
  type Bekleyen,
  type BekleyenDegisiklik,
  type Guncelleme,
  type Islem,
  type Islemler,
  type Kaynaklar,
  type Saglik,
  type SaglikDurumu,
} from "./api/sema";
import { getJson } from "./api/http";
import { isObject, isText } from "./api/konsol";
import { openEvents } from "./api/olaylar";

export type Connection = "baslangic" | "canli" | "yeniden" | "yoklama";
export type Level = "ok" | "warning" | "danger";

export const live = reactive({
  kaynaklar: null as Kaynaklar | null,
  /** The server's clock minus this browser's, in seconds (from kaynaklar.read_at). */
  offset: 0,
  saglik: null as Saglik | null,
  islemler: null as Islem[] | null,
  /** undefined: not read yet; null: no pending change. */
  bekleyen: undefined as BekleyenDegisiklik | null | undefined,
  /** Date.now() when bekleyen.seconds was read; the banner counts down from there. */
  bekleyenAt: 0,
  guncelleme: null as Guncelleme | null,
  /** Rises when the saved settings may have changed; pages that show settings read them again. */
  ayarSurumu: 0,
  connection: "baslangic" as Connection,
});

type Key = "kaynaklar" | "saglik" | "islemler" | "bekleyen" | "guncelleme";

const PATHS: Record<Key, string> = {
  kaynaklar: YOLLAR.kaynaklar,
  saglik: YOLLAR.saglik,
  islemler: YOLLAR.etkinlik,
  bekleyen: YOLLAR.bekleyen,
  guncelleme: YOLLAR.guncelleme,
};

function isJob(v: unknown): v is Islem {
  return isObject(v) && isText(v.id) && isText(v.ad) && isText(v.tur) && isText(v.durum);
}

/** Health levels: "ok", "warn" and everything else ("bad", or a status this shell does not know). */
export function checkLevel(status: SaglikDurumu | string): Level {
  return status === "ok" ? "ok" : status === "warn" ? "warning" : "danger";
}

let jobSignature: string | null = null;

const apply: Record<Key, (data: unknown) => void> = {
  kaynaklar(data) {
    if (!isObject(data)) return;
    live.kaynaklar = data as unknown as Kaynaklar;
    if (typeof data.read_at === "number" && Number.isFinite(data.read_at)) live.offset = data.read_at - Date.now() / 1000;
  },
  saglik(data) {
    if (isObject(data) && Array.isArray(data.checks)) {
      const checks = data.checks.filter((c): c is Saglik["checks"][number] => isObject(c) && isText(c.status));
      live.saglik = { ...(data as unknown as Saglik), checks };
    }
  },
  islemler(data) {
    if (!isObject(data) || !Array.isArray(data.items)) return;
    const items = (data as unknown as Islemler).items.filter(isJob);
    live.islemler = items;
    // A job that started, ended or failed may change the version or health.
    const signature = items.map((j) => `${j.tur}:${j.id}:${j.durum}`).sort().join("|");
    if (jobSignature !== null && signature !== jobSignature) {
      if (/(^|\|)guncelleme:/.test(signature + "|" + jobSignature)) void refresh("guncelleme", true);
      if (/(^|\|)onarim:/.test(signature + "|" + jobSignature)) void refresh("saglik", true);
    }
    jobSignature = signature;
  },
  bekleyen(data) {
    if (!isObject(data) || !("bekleyen" in data)) return;
    const value = (data as unknown as Bekleyen).bekleyen;
    setPending(isObject(value) && isText(value.phase) ? value : null);
  },
  guncelleme(data) {
    if (isObject(data)) live.guncelleme = data as unknown as Guncelleme;
  },
};

// A read that started before a newer stream event arrived must not overwrite it.
const generation: Record<Key, number> = { kaynaklar: 0, saglik: 0, islemler: 0, bekleyen: 0, guncelleme: 0 };
const inflight = new Set<Key>();
// A read asked for because something changed (a job started or ended) while the same read is under way
// runs once more when it ends, so it cannot miss the change; a timer's read is simply skipped.
const again = new Set<Key>();

async function refresh(key: Key, changed = false): Promise<void> {
  if (inflight.has(key)) {
    if (changed) again.add(key);
    return;
  }
  inflight.add(key);
  const before = generation[key];
  try {
    const data = await getJson(PATHS[key]);
    if (generation[key] === before) apply[key](data);
  } catch {
    // a failed read keeps the last known value
  } finally {
    inflight.delete(key);
    if (again.delete(key)) void refresh(key, true);
  }
}

/** The pending settings change as the server or an apply reply reported it. Its end (confirmed, rolled
    back or discarded) means the saved settings may differ from what a page shows. */
export function setPending(value: BekleyenDegisiklik | null): void {
  const before = live.bekleyen;
  live.bekleyen = value;
  live.bekleyenAt = Date.now();
  generation.bekleyen += 1;
  if (before && !value) settingsChanged();
}

/** Something changed the saved settings (a change committed at once, or a pending one ended). */
export function settingsChanged(): void {
  live.ayarSurumu += 1;
}

// Timers: the slow reads run always; the fast ones only while the stream is not delivering.
const ALWAYS: [Key, number][] = [["guncelleme", 60000]];
const FALLBACK: [Key, number][] = [["kaynaklar", 10000], ["saglik", 60000], ["islemler", 5000], ["bekleyen", 5000]];
const timers = new Map<Key, number>();
let polling: "" | "yok" | "kopuk" = "";

function every(key: Key, ms: number): void {
  const old = timers.get(key);
  if (old !== undefined) clearInterval(old);
  timers.set(key, window.setInterval(() => {
    if (!document.hidden) void refresh(key);
  }, ms));
}

function startPolling(reason: "yok" | "kopuk"): void {
  live.connection = "yoklama";
  if (polling) {
    if (reason === "yok") polling = "yok";
    return;
  }
  polling = reason;
  for (const [key, ms] of FALLBACK) {
    every(key, ms);
    void refresh(key);
  }
}

function stopPolling(): void {
  if (polling !== "kopuk") return;
  polling = "";
  for (const [key] of FALLBACK) {
    const timer = timers.get(key);
    if (timer !== undefined) clearInterval(timer);
    timers.delete(key);
  }
}

const STREAM_KEYS = new Set<string>(["kaynaklar", "saglik", "islemler", "bekleyen"]);
// Consecutive stream failures after which the page polls while the stream keeps retrying.
const FAILURES_BEFORE_POLLING = 3;

let started = false;

export function startLive(): void {
  if (started) return;
  started = true;
  for (const key of Object.keys(PATHS) as Key[]) void refresh(key);
  for (const [key, ms] of ALWAYS) every(key, ms);
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) return;
    for (const [key] of ALWAYS) void refresh(key);
    if (polling) for (const [key] of FALLBACK) void refresh(key);
  });
  openEvents({
    open() {
      stopPolling();
      if (!polling) live.connection = "canli";
    },
    event(name, data) {
      if (!STREAM_KEYS.has(name)) return;
      const key = name as Key;
      generation[key] += 1;
      apply[key](data);
    },
    lost(failures) {
      if (failures >= FAILURES_BEFORE_POLLING) startPolling("kopuk");
      else if (!polling) live.connection = "yeniden";
    },
    unavailable() {
      startPolling("yok");
    },
  });
}

// ---- derived values

/** The server's clock now, in Unix seconds. */
export const serverNow = (): number => Date.now() / 1000 + live.offset;

export const health = computed(() => {
  const s = live.saglik;
  if (!s) return null;
  let danger = 0;
  let warning = 0;
  for (const check of s.checks) {
    const level = checkLevel(check.status);
    if (level === "danger") danger += 1;
    else if (level === "warning") warning += 1;
  }
  return { danger, warning };
});

export const runningJobs = computed(() => (live.islemler ?? []).filter((j) => j.durum === "calisiyor"));
export const finishedJobs = computed(() => (live.islemler ?? []).filter((j) => j.durum !== "calisiyor"));

<!-- Servisler → İndirme (generation 3, DD-295, DD-302, DD-303): the download service, in two columns: the service
     and its log on the left, the torrent port and the image on the right. Its state in words, "qBittorrent'i aç"
     (its tailnet address, a new tab) or Başlat, and Yeniden başlat / Durdur in the "⋯" menu (each answers when the
     service has settled, up to about five minutes; the error stays in the service's card), the torrent port (opening publishes it on
     the internet and asks first; closing acts at once; both restart the service), the image (the pinned digest and
     its channel; "Güncellemeleri denetle" asks the registry only on a click; "Güncelle" asks first and runs as a job
     the page follows through `guncelleniyor`) and the journal on demand. A waiting button stays focusable
     (aria-disabled), and when the one used goes away (Başlat once the service runs, the menu once it stops) the
     focus moves to the first button left. The view is read every 10 s while the tab
     is visible, every 2 s while the service or the image update is changing. While it runs, the card's figure tiles show the
     container's use: CPU as a share of the whole server and the network's speed come from two reads in a row, so
     they read "Ölçülüyor…" just after the page opens or the service restarts. -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Icon } from "../components/icons";
import CopyButton from "../components/ui/CopyButton.vue";
import MetricTile from "../components/ui/MetricTile.vue";
import Modal from "../components/ui/Modal.vue";
import MoreMenu from "../components/ui/MoreMenu.vue";
import StatusPill from "../components/ui/StatusPill.vue";
import Switch from "../components/ui/Switch.vue";
import { actIndirme, checkImage, readIndirme, readIndirmeLog, startImageUpdate } from "../api/indirme";
import type { Indirme, IndirmeEylemi, IndirmeImaji } from "../api/sema";
import { serverNow } from "../live";
import { UNKNOWN, bytes, dateTime } from "../format";
import { STATES, UNKNOWN_STATE } from "./indirme-durum";

const view = ref<Indirme | null>(null);
const loadError = ref("");
const note = ref("");
let loading = false;
let timer: number | undefined;

async function load(): Promise<void> {
  if (loading) return;
  loading = true;
  try {
    view.value = await readIndirme();
    loadError.value = "";
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : String(err);
  } finally {
    loading = false;
  }
}

// ---- the service's state in words
const state = computed(() => (view.value ? STATES[view.value.durum] ?? UNKNOWN_STATE : null));
const up = computed(() => ["active", "activating", "reloading"].includes(view.value?.durum ?? ""));
const down = computed(() => ["inactive", "failed"].includes(view.value?.durum ?? ""));
const changing = computed(() => ["activating", "deactivating", "reloading"].includes(view.value?.durum ?? ""));

// ---- the container's use while it runs
const use = computed(() => view.value?.kullanim ?? null);
const MEASURING = "Ölçülüyor…";
function share(value: number): string {
  return "%" + (value < 10 ? value.toFixed(1).replace(".", ",") : Math.round(value));
}
const rate = (value: number) => bytes(value) + "/sn";

// ---- the actions: one at a time; each answers when the service has settled
type Area = "servis" | "torrent";
const busy = ref<IndirmeEylemi["eylem"] | "">("");
const errors = ref<Record<Area, string>>({ servis: "", torrent: "" });
const updating = computed(() => view.value?.guncelleniyor === true);
const locked = computed(() => Boolean(busy.value) || updating.value);

const DONE: Record<IndirmeEylemi["eylem"], string> = {
  baslat: "qBittorrent başlatıldı.",
  durdur: "qBittorrent durduruldu.",
  "yeniden-baslat": "qBittorrent yeniden başlatıldı.",
  "torrent-ac": "Torrent portu internete açıldı.",
  "torrent-kapat": "Torrent portu kapatıldı.",
};
const BUSY: Record<IndirmeEylemi["eylem"], string> = {
  baslat: "Başlatılıyor…",
  durdur: "Durduruluyor…",
  "yeniden-baslat": "Yeniden başlatılıyor…",
  "torrent-ac": "Açılıyor…",
  "torrent-kapat": "Kapatılıyor…",
};

const serviceActions = ref<HTMLElement | null>(null);
const serviceBusy = computed(() => busy.value === "baslat" || busy.value === "durdur" || busy.value === "yeniden-baslat");

async function act(eylem: IndirmeEylemi["eylem"], area: Area): Promise<boolean> {
  if (locked.value) return false;
  busy.value = eylem;
  errors.value[area] = "";
  note.value = "";
  try {
    await actIndirme(eylem);
    note.value = DONE[eylem];
    return true;
  } catch (err) {
    errors.value[area] = err instanceof Error ? err.message : String(err);
    return false;
  } finally {
    busy.value = "";
    await load();
    // Başlat goes once the service runs, Durdur once it stops: the focus moves to the action line's first button.
    await nextTick();
    if (area === "servis" && document.activeElement === document.body) serviceActions.value?.querySelector<HTMLElement>("button")?.focus();
  }
}

// ---- the torrent port: opening asks first (it publishes the port on the internet)
const torrentAsk = ref(false);
const torrentBusy = computed(() => busy.value === "torrent-ac" || busy.value === "torrent-kapat");
function setTorrent(on: boolean): void {
  if (locked.value) return;
  if (on) torrentAsk.value = true;
  else void act("torrent-kapat", "torrent");
}
async function openTorrent(): Promise<void> {
  torrentAsk.value = false;
  await act("torrent-ac", "torrent");
}

// ---- the image
const digest = computed(() => {
  const pinned = view.value?.imaj ?? "";
  const at = pinned.indexOf("@");
  return at < 0 ? "" : pinned.slice(at + 1);
});
const shortDigest = computed(() => {
  const d = digest.value;
  const [algo, hex] = d.includes(":") ? d.split(":", 2) : ["", d];
  return hex ? `${algo ? algo + ":" : ""}${hex.slice(0, 12)}` : "";
});

const check = ref<IndirmeImaji | null>(null);
const checking = ref(false);
const checkError = ref("");
async function runCheck(): Promise<void> {
  if (checking.value || updating.value) return;
  checking.value = true;
  checkError.value = "";
  try {
    check.value = await checkImage();
  } catch (err) {
    check.value = null;
    checkError.value = err instanceof Error ? err.message : String(err);
  } finally {
    checking.value = false;
  }
}
const checkLine = computed<{ text: string; tone: "" | "ok" | "warn" }>(() => {
  if (checking.value) return { text: "Kanal denetleniyor…", tone: "" };
  if (checkError.value) return { text: `Denetlenemedi: ${checkError.value}`, tone: "warn" };
  const c = check.value;
  if (!c) return { text: "Kanalda yeni imaj olup olmadığı denetlenmedi.", tone: "" };
  if (c.durum === "guncel") return { text: "İmaj güncel.", tone: "ok" };
  if (c.durum === "yeni") return { text: "Kanalda yeni bir imaj var.", tone: "warn" };
  return { text: `Denetlenemedi: ${c.hata || "sunucu bir neden bildirmedi"}`, tone: "warn" };
});

// The update this page follows: started here, or found running. Its end is read from `guncelleme` once
// `guncelleniyor` turns false; a record still saying "calisiyor" then is a run that was cut off.
const updateAsk = ref(false);
const updateSending = ref(false);
const updateError = ref("");
const followed = ref(false);
const startedAt = ref(0);
const updateResult = ref<{ ok: boolean; text: string } | null>(null);

watch(updating, (on, before) => {
  if (on) {
    followed.value = true;
    updateResult.value = null;
    return;
  }
  if (!before || !followed.value) return;
  followed.value = false;
  const g = view.value?.guncelleme;
  const fresh = !startedAt.value || (typeof g?.bitis === "number" && g.bitis >= startedAt.value - 5);
  if (g && fresh && g.durum === "tamam") updateResult.value = { ok: true, text: g.mesaj || "İmaj güncellendi." };
  else if (g && fresh && g.durum === "hata") updateResult.value = { ok: false, text: `Güncelleme başarısız: ${g.mesaj || "sunucu bir neden bildirmedi"}` };
  else updateResult.value = { ok: false, text: "Güncelleme yarıda kaldı; sonucu okunamadı. İmajı yeniden denetleyin." };
  note.value = updateResult.value.text;
  // The check's answer was about the image before the update.
  check.value = null;
  checkError.value = "";
});
// A failed run from before this page was opened.
const lastFailure = computed(() => {
  const g = view.value?.guncelleme;
  return !updating.value && !updateResult.value && g?.durum === "hata" && g.mesaj ? g : null;
});

function askUpdate(): void {
  if (locked.value) return;
  updateError.value = "";
  updateAsk.value = true;
}
async function confirmUpdate(): Promise<void> {
  if (updateSending.value) return;
  updateSending.value = true;
  updateError.value = "";
  try {
    await startImageUpdate();
    updateAsk.value = false;
    startedAt.value = serverNow();
    followed.value = true;
    updateResult.value = null;
    note.value = "İmaj güncellemesi başladı.";
    if (view.value) view.value = { ...view.value, guncelleniyor: true };
  } catch (err) {
    updateError.value = err instanceof Error ? err.message : String(err);
  } finally {
    updateSending.value = false;
    void load();
  }
}

// ---- the journal, on demand
const log = ref<string | null>(null);
const logOpen = ref(false);
const logLoading = ref(false);
const logError = ref("");
const logBox = ref<HTMLElement | null>(null);
async function loadLog(): Promise<void> {
  if (logLoading.value) return;
  logOpen.value = true;
  logLoading.value = true;
  logError.value = "";
  try {
    log.value = (await readIndirmeLog()).trimEnd();
    await nextTick();
    if (logBox.value) logBox.value.scrollTop = logBox.value.scrollHeight;
  } catch (err) {
    logError.value = err instanceof Error ? err.message : String(err);
  } finally {
    logLoading.value = false;
  }
}

// ---- reading: every 10 s, every 2 s while something changes; not while the browser tab is hidden
function schedule(): void {
  clearTimeout(timer);
  const fast = updating.value || changing.value;
  timer = window.setTimeout(() => {
    if (!document.hidden) void load().finally(schedule);
    else schedule();
  }, fast ? 2000 : 10000);
}
function onVisibility(): void {
  if (!document.hidden) void load();
}
watch([updating, changing], schedule);
onMounted(() => {
  void load();
  schedule();
  document.addEventListener("visibilitychange", onVisibility);
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  document.removeEventListener("visibilitychange", onVisibility);
});
</script>

<template>
  <div class="indirme-page" data-testid="indirme">
    <p class="sr-only" role="status">{{ note }}</p>
    <p v-if="note" class="action-note" aria-hidden="true" data-testid="indirme-note">{{ note }}</p>
    <div v-if="loadError" class="form-error indirme-load-error" role="alert" data-testid="indirme-load-error">
      <span>{{ loadError }}</span>
      <button type="button" class="btn btn-secondary btn-sm fit" data-testid="indirme-retry" @click="load"><Icon name="refresh" :size="16" />Yeniden dene</button>
    </div>

    <div v-if="view && state" class="split">
      <div class="split-main">
        <section class="card" aria-labelledby="indirme-baslik" data-testid="indirme-service">
          <div class="card-head">
            <h2 id="indirme-baslik" class="card-title card-title-pill">
              qBittorrent <StatusPill :tone="state.tone" :dot="state.tone === 'ok'" data-testid="indirme-state">{{ state.text }}</StatusPill>
            </h2>
            <div ref="serviceActions" class="card-actions">
              <a v-if="up && view.adres" class="btn btn-primary" :href="view.adres" target="_blank" rel="noopener" data-testid="indirme-open">
                <Icon name="open" :size="18" />qBittorrent'i aç
              </a>
              <button v-if="!up" type="button" class="btn btn-primary" :aria-disabled="locked || undefined" :aria-busy="busy === 'baslat' || undefined" data-eylem="baslat" @click="act('baslat', 'servis')">
                <Icon name="play" :size="16" />{{ busy === "baslat" ? BUSY.baslat : "Başlat" }}
              </button>
              <MoreMenu v-if="!down" label="qBittorrent'in diğer eylemleri" :busy="busy === 'yeniden-baslat' || busy === 'durdur'">
                <button type="button" class="menu-item" role="menuitem" tabindex="-1" :aria-disabled="locked || undefined" data-eylem="yeniden-baslat" @click="act('yeniden-baslat', 'servis')">
                  <Icon name="refresh" :size="16" />Yeniden başlat
                </button>
                <button type="button" class="menu-item menu-item-danger" role="menuitem" tabindex="-1" :aria-disabled="locked || undefined" data-eylem="durdur" @click="act('durdur', 'servis')">
                  <Icon name="stop" :size="16" />Durdur
                </button>
              </MoreMenu>
            </div>
          </div>
          <p class="indirme-line" data-testid="indirme-line">{{ state.line }}</p>
          <div v-if="use" class="metrics" data-testid="indirme-kullanim">
            <MetricTile label="İndirme" :value="use.indirme_hizi === null ? MEASURING : rate(use.indirme_hizi)" note="şu anki hız" value-id="kullanim-indirme" />
            <MetricTile label="Yükleme" :value="use.yukleme_hizi === null ? MEASURING : rate(use.yukleme_hizi)" note="şu anki hız" value-id="kullanim-yukleme" />
            <MetricTile label="İşlemci" :value="use.islemci === null ? MEASURING : share(use.islemci)" note="sunucunun tamamına göre" value-id="kullanim-islemci" />
            <MetricTile label="Bellek" :value="bytes(use.bellek)" note="servisin kullandığı" value-id="kullanim-bellek" />
          </div>
          <p v-if="use" class="meter-note" data-testid="kullanim-toplam">Servis açıldığından beri: indirilen {{ bytes(use.alinan) }} · yüklenen {{ bytes(use.gonderilen) }}</p>
          <p v-if="view.adres" class="meter-note">Adres: <span class="mono wrap" data-testid="indirme-address">{{ view.adres }}</span> · yalnız tailnet'ten.</p>
          <p v-if="serviceBusy" class="meter-note" data-testid="indirme-busy">{{ BUSY[busy as "baslat"] }} Servis hazır olana kadar bekleniyor; birkaç dakika sürebilir.</p>
          <p v-if="errors.servis" class="form-error" role="alert" data-testid="indirme-error">{{ errors.servis }}</p>
        </section>

        <section class="card log-card" aria-labelledby="gunluk-baslik" data-testid="indirme-log">
          <div class="card-head">
            <h2 id="gunluk-baslik" class="card-title">Günlük</h2>
            <div class="card-actions">
              <CopyButton v-if="log" :text="log" label="Günlük" />
              <button type="button" class="btn btn-secondary btn-sm" :aria-disabled="logLoading || undefined" data-testid="log-load" @click="loadLog">
                <Icon :name="logOpen ? 'refresh' : 'lines'" :size="16" />{{ logLoading ? "Okunuyor…" : logOpen ? "Yenile" : "Göster" }}
              </button>
            </div>
          </div>
          <p v-if="!logOpen" class="meter-note">Servisin son 400 satırı; parola satırları ayıklanır.</p>
          <p v-if="logError" class="form-error" role="alert" data-testid="log-error">{{ logError }}</p>
          <pre v-if="logOpen && log !== null" ref="logBox" class="log indirme-log" tabindex="0" aria-label="qBittorrent günlüğü" data-testid="log-text">{{ log || "Günlükte satır yok." }}</pre>
          <p v-else-if="logOpen && logLoading" class="meter-note">Okunuyor…</p>
        </section>
      </div>

      <div class="split-side">
        <section class="card" aria-labelledby="torrent-baslik" data-testid="indirme-torrent">
          <div class="card-head">
            <h2 id="torrent-baslik" class="card-title">Torrent portu</h2>
            <div class="card-actions">
              <Switch
                :model-value="view.torrent.acik"
                :label="`Torrent portu ${view.torrent.port}`"
                hide-label
                :disabled="locked && !torrentBusy"
                :busy="torrentBusy"
                describedby="torrent-durum"
                data-testid="torrent-switch"
                @update:model-value="setTorrent"
              />
            </div>
          </div>
          <p id="torrent-durum" class="indirme-line" data-testid="torrent-state">
            <template v-if="torrentBusy && busy">{{ BUSY[busy] }}</template>
            <template v-else-if="view.torrent.acik">Port <span class="mono">{{ view.torrent.port }}</span> (TCP ve UDP) internete açık; eşler bu sunucuya bağlanabilir.</template>
            <template v-else>Port <span class="mono">{{ view.torrent.port }}</span> kapalı; indirmeler sürer, ama gelen bağlantı olmaz.</template>
          </p>
          <p class="meter-note">Açmak ya da kapatmak qBittorrent'i yeniden başlatır.</p>
          <p v-if="errors.torrent" class="form-error" role="alert" data-testid="torrent-error">{{ errors.torrent }}</p>
        </section>

        <section class="card" aria-labelledby="imaj-baslik" data-testid="indirme-image">
          <h2 id="imaj-baslik" class="card-title">İmaj</h2>
          <dl class="facts">
            <dt>Kanal</dt>
            <dd class="mono wrap" data-testid="image-channel">{{ view.kanal || UNKNOWN }}</dd>
            <dt>Kurulu</dt>
            <dd class="indirme-digest">
              <span class="mono wrap" :title="digest || undefined" data-testid="image-digest">{{ shortDigest || UNKNOWN }}</span>
              <CopyButton v-if="digest" :text="view.imaj" label="İmaj" />
            </dd>
          </dl>
          <p class="indirme-check" :class="{ 'ok-text': checkLine.tone === 'ok', 'warn-text': checkLine.tone === 'warn' }" data-testid="image-check">{{ checkLine.text }}</p>
          <div v-if="updating" class="update-stage" data-testid="image-updating">
            <span class="spinner" aria-hidden="true"></span><strong>İmaj güncelleniyor…</strong>
          </div>
          <p v-else-if="updateResult" class="notice" :class="updateResult.ok ? 'notice-ok' : 'notice-danger'" data-testid="image-result">
            <Icon :name="updateResult.ok ? 'check' : 'xcircle'" class="notice-icon" /><span>{{ updateResult.text }}</span>
          </p>
          <p v-else-if="lastFailure" class="notice notice-warning" role="note" data-testid="image-last-failure">
            <Icon name="alert" class="notice-icon" /><span>Son güncelleme başarısız<template v-if="lastFailure.bitis"> ({{ dateTime(lastFailure.bitis) }})</template>: {{ lastFailure.mesaj }}</span>
          </p>
          <div class="action-line">
            <button type="button" class="btn btn-secondary" :aria-disabled="checking || updating || undefined" data-testid="image-check-run" @click="runCheck">
              <Icon name="refresh" :size="16" />{{ checking ? "Denetleniyor…" : "Güncellemeleri denetle" }}
            </button>
            <button type="button" class="btn" :class="check?.durum === 'yeni' ? 'btn-primary' : 'btn-secondary'" :aria-disabled="locked || undefined" data-testid="image-update" @click="askUpdate">
              <Icon name="update" :size="16" />Güncelle
            </button>
          </div>
        </section>
      </div>
    </div>
    <section v-else-if="!loadError" class="card" aria-label="İndirme">
      <p class="meter-note" role="status">Okunuyor…</p>
    </section>

    <Modal :open="torrentAsk" :title="view ? `Torrent portu ${view.torrent.port} internete açılsın mı?` : ''" description="qBittorrent yeniden başlar" @close="torrentAsk = false">
      <ul v-if="view" class="modal-list" data-testid="torrent-ask">
        <li><Icon name="globe" :size="18" /><span>Port {{ view.torrent.port }} (TCP ve UDP) sunucunun internet adresinde yayınlanır; herkes bu porta bağlanabilir.</span></li>
        <li><Icon name="refresh" :size="18" /><span>qBittorrent yeniden başlar; süren aktarımlar kısa bir süre durur.</span></li>
        <li><Icon name="lock" :size="18" /><span>qBittorrent'in arayüzü yalnız tailnet'te kalır.</span></li>
      </ul>
      <template #actions>
        <button type="button" class="btn btn-secondary" data-autofocus @click="torrentAsk = false">Vazgeç</button>
        <button type="button" class="btn btn-primary" data-testid="torrent-go" @click="openTorrent">Portu aç</button>
      </template>
    </Modal>

    <Modal :open="updateAsk" title="qBittorrent'in imajı güncellensin mi?" :description="view?.kanal || ''" @close="updateAsk = false">
      <ul class="modal-list" data-testid="update-ask">
        <li><Icon name="download" :size="18" /><span>Kanalın en yeni imajı indirilir.</span></li>
        <li><Icon name="refresh" :size="18" /><span>İmaj değiştiyse qBittorrent yeniden başlar; süren aktarımlar kısa bir süre durur.</span></li>
        <li><Icon name="folder" :size="18" /><span>Ayarlar ve indirilen dosyalar korunur.</span></li>
      </ul>
      <p v-if="updateError" class="form-error" role="alert" data-testid="update-ask-error">{{ updateError }}</p>
      <template #actions>
        <button type="button" class="btn btn-secondary" data-autofocus @click="updateAsk = false">Vazgeç</button>
        <button type="button" class="btn btn-primary" :disabled="updateSending" data-testid="update-go" @click="confirmUpdate">{{ updateSending ? "Başlatılıyor…" : "Güncelle" }}</button>
      </template>
    </Modal>
  </div>
</template>

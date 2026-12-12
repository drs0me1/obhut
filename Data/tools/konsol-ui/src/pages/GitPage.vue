<!-- Servisler → Git (DD-301, DD-302): the Git server (Gitea). Its state in words, "Gitea'yı aç" (its tailnet address, a new tab),
     Başlat / Durdur / Yeniden başlat (each answers when the service has settled; the error stays under the buttons),
     its version and how many repositories it keeps. Gitea keeps its own accounts; the agents reach it through
     tunnels whose target is the server itself (Bağlantı → Tüneller). The view is read every 10 s while the tab is
     visible, every 2 s while the service is changing. -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { Icon } from "../components/icons";
import StatusPill from "../components/ui/StatusPill.vue";
import { actGit, readGit } from "../api/git";
import type { Git, GitEylemi } from "../api/sema";
import { UNKNOWN } from "../format";
import { GIT_STATES, GIT_UNKNOWN } from "./git-durum";

const view = ref<Git | null>(null);
const loadError = ref("");
const note = ref("");
let loading = false;
let timer: number | undefined;

async function load(): Promise<void> {
  if (loading) return;
  loading = true;
  try {
    view.value = await readGit();
    loadError.value = "";
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : String(err);
  } finally {
    loading = false;
  }
}

const state = computed(() => (view.value ? GIT_STATES[view.value.durum] ?? GIT_UNKNOWN : null));
const up = computed(() => ["active", "activating", "reloading"].includes(view.value?.durum ?? ""));
const down = computed(() => ["inactive", "failed"].includes(view.value?.durum ?? ""));
const changing = computed(() => ["activating", "deactivating", "reloading"].includes(view.value?.durum ?? ""));

const busy = ref<GitEylemi["eylem"] | "">("");
const error = ref("");
const DONE: Record<GitEylemi["eylem"], string> = {
  baslat: "Gitea başlatıldı.",
  durdur: "Gitea durduruldu.",
  "yeniden-baslat": "Gitea yeniden başlatıldı.",
};
const BUSY: Record<GitEylemi["eylem"], string> = {
  baslat: "Başlatılıyor…",
  durdur: "Durduruluyor…",
  "yeniden-baslat": "Yeniden başlatılıyor…",
};
const actions = ref<HTMLElement | null>(null);

async function act(eylem: GitEylemi["eylem"]): Promise<void> {
  if (busy.value) return;
  busy.value = eylem;
  error.value = "";
  note.value = "";
  try {
    await actGit(eylem);
    note.value = DONE[eylem];
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err);
  } finally {
    busy.value = "";
    const had = actions.value?.contains(document.activeElement);
    await load();
    // The button used may be gone (Başlat once the service runs): keep the focus in the row.
    if (had && !actions.value?.contains(document.activeElement)) actions.value?.querySelector<HTMLElement>("a, button")?.focus();
  }
}

function schedule(): void {
  clearTimeout(timer);
  timer = window.setTimeout(() => {
    if (!document.hidden) void load().finally(schedule);
    else schedule();
  }, changing.value ? 2000 : 10000);
}
function onVisibility(): void {
  if (!document.hidden) void load();
}
watch(changing, schedule);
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
  <div class="git-page" data-testid="git">
    <p class="sr-only" role="status">{{ note }}</p>
    <p v-if="note" class="action-note" aria-hidden="true" data-testid="git-note">{{ note }}</p>
    <div v-if="loadError" class="form-error indirme-load-error" role="alert" data-testid="git-load-error">
      <span>{{ loadError }}</span>
      <button type="button" class="btn btn-secondary btn-sm fit" data-testid="git-retry" @click="load"><Icon name="refresh" :size="16" />Yeniden dene</button>
    </div>
    <section v-if="view && state" class="card" aria-labelledby="git-baslik" data-testid="git-service">
      <div class="card-head">
        <h2 id="git-baslik" class="card-title">Gitea</h2>
        <div class="card-actions"><StatusPill :tone="state.tone" :dot="state.tone === 'ok'" data-testid="git-state">{{ state.text }}</StatusPill></div>
      </div>
      <p class="indirme-line" data-testid="git-line">{{ state.line }}</p>
      <div ref="actions" class="action-line">
        <a v-if="view.adres" class="btn btn-primary" :href="view.adres" target="_blank" rel="noopener" data-testid="git-open">
          <Icon name="open" :size="18" />Gitea'yı aç
        </a>
        <button v-if="!up" type="button" class="btn btn-secondary" :aria-disabled="Boolean(busy) || undefined" :aria-busy="busy === 'baslat' || undefined" data-eylem="baslat" @click="act('baslat')">
          <Icon name="play" :size="16" />{{ busy === "baslat" ? BUSY.baslat : "Başlat" }}
        </button>
        <button v-if="!down" type="button" class="btn btn-secondary" :aria-disabled="Boolean(busy) || undefined" :aria-busy="busy === 'yeniden-baslat' || undefined" data-eylem="yeniden-baslat" @click="act('yeniden-baslat')">
          <Icon name="refresh" :size="16" />{{ busy === "yeniden-baslat" ? BUSY["yeniden-baslat"] : "Yeniden başlat" }}
        </button>
        <button v-if="!down" type="button" class="btn btn-danger-quiet" :aria-disabled="Boolean(busy) || undefined" :aria-busy="busy === 'durdur' || undefined" data-eylem="durdur" @click="act('durdur')">
          <Icon name="stop" :size="16" />{{ busy === "durdur" ? BUSY.durdur : "Durdur" }}
        </button>
      </div>
      <dl class="facts">
        <dt>Depolar</dt>
        <dd data-testid="git-depolar">{{ view.depolar === null ? UNKNOWN : view.depolar }}</dd>
        <dt>Sürüm</dt>
        <dd class="mono" data-testid="git-surum">{{ view.surum || UNKNOWN }}</dd>
      </dl>
      <p v-if="view.adres" class="meter-note">Adres: <span class="mono wrap" data-testid="git-address">{{ view.adres }}</span> · yalnız tailnet'ten; giriş Gitea'nın kendi hesaplarıyladır.</p>
      <p class="meter-note">
        Başka makinelerden ajanla ulaşmak için hedefi sunucunun kendisi olan bir tünel kurun:
        <RouterLink to="/baglanti?sekme=tuneller">Bağlantı → Tüneller</RouterLink>.
      </p>
      <p v-if="busy" class="meter-note">Servis hazır olana kadar bekleniyor; birkaç dakika sürebilir.</p>
      <p v-if="error" class="form-error" role="alert" data-testid="git-error">{{ error }}</p>
    </section>
  </div>
</template>

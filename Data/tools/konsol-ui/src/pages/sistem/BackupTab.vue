<!-- Sistem → Yedek (DD-306): the backups on the server (newest first, with their size and SHA-256) and "İndir", a
     plain link the backend streams (several GB: never fetched into the page); "Yedek al…" asks for the passphrase
     twice and says that the Git server stops while its data is read. The run is followed in İşlemler (the "yedek"
     job) and here. Restoring stays on the terminal: a clean install, then `sudo obhut geri-yukle`. -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Icon } from "../../components/icons";
import EmptyState from "../../components/ui/EmptyState.vue";
import Field from "../../components/ui/Field.vue";
import Modal from "../../components/ui/Modal.vue";
import { backupUrl, readBackups, startBackup } from "../../api/sistem";
import { live, serverNow } from "../../live";
import { UNKNOWN, bytes, dateTime, since } from "../../format";
import type { Yedek } from "../../api/sema";

const MIN = 12;
const data = ref<Yedek | null>(null);
const readError = ref("");
const note = ref("");

async function load(): Promise<void> {
  try {
    data.value = await readBackups();
    readError.value = "";
  } catch (err) {
    readError.value = err instanceof Error ? err.message : String(err);
  }
}

const job = computed(() => (live.islemler ?? []).find((j) => j.tur === "yedek") ?? null);
const starting = ref(false);
const running = computed(() => starting.value || job.value?.durum === "calisiyor" || Boolean(data.value?.calisiyor));
const stage = computed(() => (job.value?.durum === "calisiyor" ? job.value.adim : "") || data.value?.is?.adim || "Başlatılıyor");
const failure = computed(() => (!running.value && data.value?.is?.durum === "hata" ? data.value.is.mesaj : ""));

// The list changes when a run ends; while one runs it is read every 5 s too (the stream may miss its end).
watch(() => job.value?.durum, (now, before) => {
  if (before === "calisiyor" && now !== "calisiyor") void load();
});
let pollTimer: number | undefined;
watch(running, (on) => {
  clearInterval(pollTimer);
  pollTimer = on ? window.setInterval(() => {
    if (!document.hidden) void load().then(() => {
      if (!data.value?.calisiyor && job.value?.durum !== "calisiyor") starting.value = false;
    });
  }, 5000) : undefined;
}, { immediate: true });

// ---- the passphrase
const askOpen = ref(false);
const first = ref("");
const second = ref("");
const tried = ref(false);
const sending = ref(false);
const sendError = ref("");
const problem = computed(() => {
  if (first.value.length < MIN) return `Parola en az ${MIN} karakter olmalı.`;
  if (first.value !== second.value) return "İki parola aynı değil.";
  return "";
});

function ask(): void {
  first.value = "";
  second.value = "";
  tried.value = false;
  sendError.value = "";
  askOpen.value = true;
}

function close(): void {
  askOpen.value = false;
  first.value = "";
  second.value = "";
}

async function submit(): Promise<void> {
  if (sending.value) return;
  tried.value = true;
  sendError.value = "";
  if (problem.value) return;
  sending.value = true;
  try {
    await startBackup(first.value);
    close();
    starting.value = true;
    note.value = "Yedek alınıyor; bu sayfa açık kalabilir.";
    void load();
  } catch (err) {
    sendError.value = err instanceof Error ? err.message : String(err);
  } finally {
    sending.value = false;
  }
}

onMounted(() => void load());
onBeforeUnmount(() => clearInterval(pollTimer));
</script>

<template>
  <div class="system-tab" data-testid="backup-tab">
    <p v-if="readError" class="form-error" role="alert" data-testid="backup-read-error">{{ readError }}</p>
    <section class="card" aria-labelledby="yedek-baslik" :aria-busy="running" data-testid="backup">
      <div class="card-head">
        <h2 id="yedek-baslik" class="card-title">Yedek</h2>
        <div class="card-actions">
          <button type="button" class="btn btn-primary btn-sm" :disabled="!data?.kurulu || running" data-testid="backup-open" @click="ask">
            <Icon name="box" :size="16" />Yedek al…
          </button>
        </div>
      </div>
      <p class="card-text">
        Ayarlar, Git sunucusunun tüm verisi (hesaplar ve tokenlar dahil), tünel merkezi (makineler ve tüneller), WireGuard
        dosyaları, paylaşımlar ve İndirme'nin ayarları tek bir şifreli dosyada. İndirilenler ve torrentler yedeğe girmez. Sunucuda en yeni {{ data?.tut ?? 2 }} yedek tutulur.
      </p>
      <p v-if="data && !data.kurulu" class="notice notice-warning" role="note" data-testid="backup-missing">
        <Icon name="alert" class="notice-icon" /><span>Yedek kurulu değil; kurulumu terminalden bir kez yeniden çalıştırın.</span>
      </p>
      <p class="sr-only" role="status">{{ running ? stage : note }}</p>
      <p v-if="running" class="update-stage" aria-hidden="true"><span class="spinner"></span><strong data-testid="backup-stage">{{ stage }}</strong></p>
      <p v-if="running" class="meter-note">Git sunucusu verisi okunurken birkaç dakika durur, sonra kendiliğinden açılır.</p>
      <p v-if="failure" class="notice notice-danger" role="alert" data-testid="backup-failed"><Icon name="xcircle" class="notice-icon" /><span>Son yedek alınamadı: {{ failure }}</span></p>
    </section>

    <section v-if="data" class="card" aria-labelledby="yedekler-baslik" data-testid="backup-list">
      <h2 id="yedekler-baslik" class="card-title">Sunucudaki yedekler</h2>
      <ul v-if="data.dosyalar.length" class="backup-list">
        <li v-for="f in data.dosyalar" :key="f.ad" class="backup-item" :data-yedek="f.ad">
          <div class="backup-text">
            <strong class="mono">{{ f.ad }}</strong>
            <span class="cell-note">{{ dateTime(f.tarih) }} ({{ since(f.tarih, serverNow()) }}) · {{ bytes(f.boyut) }}</span>
            <span class="cell-note">SHA-256 <span class="mono backup-digest">{{ f.sha256 || UNKNOWN }}</span></span>
          </div>
          <a class="btn btn-secondary btn-sm" :href="backupUrl(f.ad)" :download="f.ad" :aria-label="`İndir: ${f.ad}`" data-testid="backup-download">
            <Icon name="download" :size="16" />İndir
          </a>
        </li>
      </ul>
      <EmptyState v-else title="Henüz yedek yok" text="Yedek al ile ilk yedeği oluşturun." icon="box" />
      <p class="meter-note">
        Geri yüklemek için yeni sunucuyu aynı yerel alan adıyla kurun, sonra dosyayı sunucuya kopyalayıp
        <span class="mono">sudo obhut geri-yukle DOSYA</span> çalıştırın (ya da Mac'te <span class="mono">yedek.command</span>).
      </p>
    </section>

    <Modal :open="askOpen" variant="sheet" title="Yedek alınsın mı?" description="Yedek sunucuya yazılır; sonra buradan indirirsiniz." @close="close">
      <ul class="modal-list">
        <li><Icon name="clock" :size="18" /><span>Git sunucusu verisi okunurken birkaç dakika durur; açık depo işlemleri o sırada beklemelidir.</span></li>
        <li><Icon name="lock" :size="18" /><span>Yedek bu parolayla şifrelenir. Parola sunucuda saklanmaz; o olmadan yedek açılmaz.</span></li>
      </ul>
      <form id="yedek-formu" class="form-stack" novalidate @submit.prevent="submit">
        <Field v-slot="{ id, describedby, invalid }" label="Parola" :hint="`En az ${MIN} karakter.`" :error="tried && first.length < MIN ? problem : ''">
          <input :id="id" v-model="first" class="input" type="password" autocomplete="new-password" :disabled="sending"
                 :aria-describedby="describedby" :aria-invalid="invalid || undefined" data-autofocus data-testid="backup-pass" />
        </Field>
        <Field v-slot="{ id, describedby, invalid }" label="Parola (yeniden)" :error="tried && first.length >= MIN ? problem : ''">
          <input :id="id" v-model="second" class="input" type="password" autocomplete="new-password" :disabled="sending"
                 :aria-describedby="describedby" :aria-invalid="invalid || undefined" data-testid="backup-pass2" />
        </Field>
      </form>
      <p v-if="sendError" class="form-error" role="alert" data-testid="backup-error">{{ sendError }}</p>
      <template #actions>
        <button type="button" class="btn btn-secondary" :disabled="sending" @click="close">Vazgeç</button>
        <button type="submit" form="yedek-formu" class="btn btn-primary" :disabled="sending" data-testid="backup-go">
          {{ sending ? "Başlatılıyor…" : "Yedek al" }}
        </button>
      </template>
    </Modal>
  </div>
</template>

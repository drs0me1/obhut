<!-- Bağlantı → Genel ad (DD-305): the internet name tunnel agents and WireGuard devices dial instead of the server's
     WAN IPv4. It shows the name, the address its DNS record gives and the server's own; changing or removing it asks
     first, since the tunnel hub restarts (tunnels drop for a few seconds) and devices need their WireGuard profile
     again. A name is accepted only when it already points at this server. Konsol and the shares stay on the tailnet. -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { Icon } from "../../components/icons";
import Field from "../../components/ui/Field.vue";
import Modal from "../../components/ui/Modal.vue";
import StatusPill from "../../components/ui/StatusPill.vue";
import { readPublicName, setPublicName } from "../../api/tunel";
import { baglantiRoute } from "../../sections";
import { UNKNOWN } from "../../format";
import type { GenelAd } from "../../api/sema";

const data = ref<GenelAd | null>(null);
const readError = ref("");
const draft = ref("");
const note = ref("");

async function load(): Promise<void> {
  try {
    data.value = await readPublicName();
    readError.value = "";
  } catch (err) {
    readError.value = err instanceof Error ? err.message : String(err);
  }
}

const target = computed(() => draft.value.trim().toLowerCase().replace(/\.$/, ""));
const same = computed(() => target.value === (data.value?.ad ?? ""));

// ---- the confirmation: one sheet for a new name and for removing it
const askOpen = ref(false);
const pending = ref("");
const sending = ref(false);
const sendError = ref("");

function ask(name: string): void {
  pending.value = name;
  sendError.value = "";
  askOpen.value = true;
}

async function apply(): Promise<void> {
  if (sending.value) return;
  sending.value = true;
  sendError.value = "";
  try {
    const r = await setPublicName(pending.value);
    data.value = r;
    draft.value = "";
    askOpen.value = false;
    note.value = !r.degisti
      ? "Değişiklik yok."
      : `${r.ad ? `Genel ad ${r.ad} oldu` : "Genel ad kaldırıldı"}. Tünel merkezi yeniden başladı; sunucudaki ${r.profiller} WireGuard profili güncellendi.`;
  } catch (err) {
    sendError.value = err instanceof Error ? err.message : String(err);
  } finally {
    sending.value = false;
  }
}

onMounted(() => void load());
</script>

<template>
  <div class="system-tab" data-testid="public-name-tab">
    <p v-if="readError" class="form-error" role="alert" data-testid="public-name-read-error">{{ readError }}</p>
    <section class="card" aria-labelledby="genel-ad-baslik" data-testid="public-name">
      <div class="card-head">
        <h2 id="genel-ad-baslik" class="card-title">Genel ad</h2>
        <div v-if="data?.ad" class="card-actions">
          <StatusPill :tone="data.dogru ? 'ok' : 'warning'" :dot="data.dogru" data-testid="public-name-pill">
            {{ data.dogru ? "Bu sunucuyu gösteriyor" : "Başka yeri gösteriyor" }}
          </StatusPill>
        </div>
      </div>
      <p class="card-text">
        Tünel ajanları ve WireGuard cihazları sunucuya bu adla bağlanır; sunucu taşınınca yalnız adın DNS kaydı değişir.
        Ajanlar her bağlantıda sunucunun güncel IP'sini de yedek adres olarak alır: ad çalışmazsa IP'den bağlanırlar.
        Konsol ve paylaşımlar Tailscale içinde kalır, bu ada bağlı değildir.
      </p>
      <dl class="facts">
        <dt>Ad</dt>
        <dd class="mono wrap" data-testid="public-name-value">{{ data ? data.ad || "Yok" : UNKNOWN }}</dd>
        <dt>DNS kaydı</dt>
        <dd class="mono wrap" data-testid="public-name-dns">{{ data?.ad ? data.cozum.join(", ") || "Kayıt yok" : "—" }}</dd>
        <dt>Sunucu IPv4</dt>
        <dd class="mono wrap" data-testid="public-name-wan">{{ data?.wan || UNKNOWN }}</dd>
      </dl>
      <p v-if="data && !data.ad" class="meter-note">Ad yokken ajanlar ve WireGuard cihazları sunucunun genel IPv4'ünü kullanır.</p>
      <p v-else-if="data && !data.dogru" class="notice notice-warning" role="note" data-testid="public-name-mismatch">
        <Icon name="alert" class="notice-icon" />
        <span>DNS'teki A kaydı bu sunucunun adresini ({{ data.wan }}) göstermiyor; ajanlar bu adla bağlanamaz. Kaydı düzeltin (proxy kapalı).</span>
      </p>
      <p class="sr-only" role="status">{{ note }}</p>
      <p v-if="note" class="notice notice-ok" data-testid="public-name-note"><Icon name="check" class="notice-icon" /><span>{{ note }}</span></p>
    </section>

    <section v-if="data" class="card" aria-labelledby="genel-ad-degistir-baslik" data-testid="public-name-edit">
      <h2 id="genel-ad-degistir-baslik" class="card-title">{{ data.ad ? "Adı değiştir" : "Ad ekle" }}</h2>
      <form class="form-stack" novalidate @submit.prevent="target && !same && ask(target)">
        <Field v-slot="{ id, describedby, invalid }" label="Yeni ad" :hint="`Önce DNS'te A kaydını ${data.wan || 'sunucunun genel IPv4 adresi'} yapın; ad ancak bu sunucuyu gösterince kaydedilir.`">
          <input :id="id" v-model="draft" class="input mono" type="text" inputmode="url" autocomplete="off" spellcheck="false"
                 placeholder="tunel.example.com" :aria-describedby="describedby" :aria-invalid="invalid || undefined" data-testid="public-name-input" />
        </Field>
        <div class="action-line">
          <button type="submit" class="btn btn-primary" :disabled="!target || same" data-testid="public-name-save">Kaydet…</button>
          <button v-if="data.ad" type="button" class="btn btn-secondary" data-testid="public-name-remove" @click="ask('')">Adı kaldır…</button>
        </div>
      </form>
      <p class="meter-note">Terminalde aynısı: <span class="mono">sudo obhut genel-ad AD</span>. Ajanlar: <RouterLink :to="baglantiRoute('tuneller')">Tüneller</RouterLink>.</p>
    </section>

    <Modal :open="askOpen" variant="sheet" :title="pending ? `Genel ad ${pending} olsun mu?` : 'Genel ad kaldırılsın mı?'"
           :description="pending ? 'Ad, bu sunucuyu gösterdiği denetlenerek kaydedilir.' : 'Ajanlar ve WireGuard cihazları yeniden genel IPv4 ile bağlanır.'"
           @close="askOpen = false">
      <ul class="modal-list">
        <li><Icon name="refresh" :size="18" /><span>Tünel merkezi yeniden başlar; tüneller birkaç saniye kesilir. Bağlanan her ajan yeni adresi yedek adres olarak alır.</span></li>
        <li><Icon name="shield" :size="18" /><span>Sunucudaki WireGuard profilleri güncellenir; cihazlardaki profiller eski adresi tutar, onları yeniden verin.</span></li>
      </ul>
      <p v-if="sendError" class="form-error" role="alert" data-testid="public-name-error">{{ sendError }}</p>
      <template #actions>
        <button type="button" class="btn btn-secondary" :disabled="sending" @click="askOpen = false">Vazgeç</button>
        <button type="button" class="btn btn-primary" :disabled="sending" data-testid="public-name-go" @click="apply">
          {{ sending ? "Kaydediliyor…" : pending ? "Kaydet" : "Kaldır" }}
        </button>
      </template>
    </Modal>
  </div>
</template>

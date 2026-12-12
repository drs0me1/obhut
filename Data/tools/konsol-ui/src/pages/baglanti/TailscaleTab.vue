<!-- Bağlantı → Tailscale: the node's state as Sistem → Sağlık reads it (running, online, the key's expiry), its tailnet
     addresses, whether the admin console has approved it as an exit node, the names Konsol and İndirme answer at, and
     the two things only the Tailscale admin console does: approving the exit node and the split DNS for the local domain. Read-only; nothing here changes the node. -->
<script setup lang="ts">
import { computed } from "vue";
import { RouterLink } from "vue-router";
import { Icon } from "../../components/icons";
import StatusPill from "../../components/ui/StatusPill.vue";
import type { Tone } from "../../components/ui/types";
import { checkLevel, live, type Level } from "../../live";
import { tailscaleAdmin } from "../../links";
import { systemRoute, baglantiRoute } from "../../sections";
import { UNKNOWN } from "../../format";

const TONE: Record<Level, { text: string; tone: Tone }> = {
  ok: { text: "Bağlı", tone: "ok" },
  warning: { text: "Dikkat", tone: "warning" },
  danger: { text: "Sorun var", tone: "danger" },
};

const check = computed(() => live.saglik?.checks.find((c) => c.id === "tailscale") ?? null);
const state = computed(() => (check.value ? TONE[checkLevel(check.value.status)] : null));
const exitNode = computed(() => live.saglik?.checks.find((c) => c.id === "exitnode") ?? null);
const exitApproved = computed(() => exitNode.value?.status === "ok");
const domain = computed(() => live.kaynaklar?.domain || "");
const net = computed(() => live.kaynaklar?.net);
const names = computed(() =>
  domain.value
    ? [
        { id: "panel", label: "Konsol", value: "panel." + domain.value },
        { id: "indir", label: "qBittorrent", value: "indir." + domain.value },
      ]
    : [],
);
</script>

<template>
  <div class="system-tab" data-testid="tailscale-tab">
    <section class="card" aria-labelledby="ts-baslik" data-testid="ts-state">
      <div class="card-head">
        <h2 id="ts-baslik" class="card-title">Tailscale</h2>
        <div v-if="state" class="card-actions"><StatusPill :tone="state.tone" :dot="state.tone === 'ok'" data-testid="ts-pill">{{ state.text }}</StatusPill></div>
      </div>
      <p class="meter-note" data-testid="ts-detail">{{ check ? check.detail : live.saglik ? "Tailscale denetimi okunamadı." : "Okunuyor…" }}</p>
      <dl class="facts">
        <dt>IPv4</dt>
        <dd class="mono wrap" data-testid="ts-ipv4">{{ net?.tailscale || UNKNOWN }}</dd>
        <dt>IPv6</dt>
        <dd class="mono wrap">{{ net?.tailscale6 || UNKNOWN }}</dd>
        <dt>Exit node</dt>
        <dd data-testid="ts-exit">
          <StatusPill v-if="exitNode" :tone="exitApproved ? 'ok' : 'warning'">{{ exitApproved ? "Onaylı" : "Onay bekliyor" }}</StatusPill>
          <span class="cell-note">{{ exitNode ? (exitApproved ? "Cihazlar internete bu sunucu üzerinden çıkabilir." : "Yönetim konsolunda onaylanana kadar hiçbir cihaz bu sunucudan çıkamaz.") : UNKNOWN }}</span>
        </dd>
        <template v-for="n in names" :key="n.id">
          <dt>{{ n.label }}</dt>
          <dd class="mono wrap" :data-ad="n.id">{{ n.value }}</dd>
        </template>
      </dl>
      <p class="meter-note">Adlar tailnet'teki cihazlarda, yönetim konsolunda .{{ domain || UNKNOWN }} için bölünmüş DNS bu sunucuyu gösterdiğinde çözülür. Ayrıntı: <RouterLink :to="baglantiRoute('adlar')">Yerel adlar</RouterLink>.</p>
      <p v-if="state && state.tone !== 'ok'" class="meter-note">Durum her dakika yenilenir; onarım için <RouterLink :to="systemRoute('saglik')">Sistem → Sağlık</RouterLink>.</p>
    </section>

    <section class="card" aria-labelledby="ts-yonetim-baslik" data-testid="ts-admin">
      <h2 id="ts-yonetim-baslik" class="card-title">Yönetim konsolu</h2>
      <p class="meter-note">Hesap, çıkış düğümü onayı ve bölünmüş DNS Tailscale'in yönetim konsolunda değişir; Konsol bunlara dokunmaz.</p>
      <div class="action-line">
        <a class="btn btn-secondary" :href="tailscaleAdmin('machines')" target="_blank" rel="noopener" data-testid="ts-machines">
          <Icon name="open" :size="16" />Cihazlar ve çıkış düğümü
        </a>
        <a class="btn btn-secondary" :href="tailscaleAdmin('dns')" target="_blank" rel="noopener" data-testid="ts-dns">
          <Icon name="open" :size="16" />DNS
        </a>
      </div>
    </section>
  </div>
</template>

<!-- The sidebar (DD-258): wordmark and server, the five sections (Sistem with the health checks that need attention)
     and, at the foot, the resources card (the CPU, the memory, the disk of the user area, whose path Dosyalar →
     Depolama names; DD-287). The server's facts and the Tailscale connection are in Genel and Bağlantı. -->
<script setup lang="ts">
import { computed } from "vue";
import { RouterLink, useRoute } from "vue-router";
import { Icon } from "./icons";
import Wordmark from "./Wordmark.vue";
import UsageBar from "./ui/UsageBar.vue";
import { SECTIONS, type SectionId } from "../sections";
import { health } from "../live";
import { UNKNOWN, percent } from "../format";
import { cores, cpu, disk, hostLine, memory } from "../server";

const route = useRoute();
const current = (id: SectionId) => (route.name === id ? "page" : undefined);

interface Badge {
  text: string;
  level: "neutral" | "warning" | "danger";
  label: string;
}

const badges = computed<Partial<Record<SectionId, Badge>>>(() => {
  const out: Partial<Record<SectionId, Badge>> = {};
  const h = health.value;
  if (h && h.danger + h.warning > 0) {
    const parts = [h.danger ? `${h.danger} hata` : "", h.warning ? `${h.warning} uyarı` : ""].filter(Boolean);
    out.sistem = { text: String(h.danger + h.warning), level: h.danger ? "danger" : "warning", label: parts.join(", ") };
  }
  return out;
});
</script>

<template>
  <div class="side">
    <RouterLink to="/genel" class="brand">
      <Wordmark class="brand-mark" />
      <span class="brand-host" data-testid="host">{{ hostLine }}</span>
    </RouterLink>
    <nav class="side-nav" aria-label="Ana menü">
      <ul class="nav-list">
        <li v-for="s in SECTIONS" :key="s.id">
          <RouterLink :to="'/' + s.id" class="nav-item" :data-nav="s.id" :aria-current="current(s.id)">
            <Icon :name="s.icon" />
            <span class="nav-label">{{ s.title }}</span>
            <template v-if="badges[s.id]">
              <span class="badge" :class="'badge-' + badges[s.id]!.level" :data-badge="s.id" aria-hidden="true">{{ badges[s.id]!.text }}</span>
              <span class="sr-only">, {{ badges[s.id]!.label }}</span>
            </template>
          </RouterLink>
        </li>
      </ul>
    </nav>
    <div class="side-card side-meters" data-testid="side-resources">
      <span class="side-card-title">Kaynaklar</span>
      <div class="meter-row">
        <div class="meter-line"><span>İşlemci</span><strong data-testid="cpu">{{ cpu === null ? UNKNOWN : percent(cpu) }}</strong></div>
        <UsageBar :value="cpu" />
        <span class="meter-note">{{ cores }}</span>
      </div>
      <div class="meter-row">
        <div class="meter-line"><span>Bellek</span><strong data-testid="memory">{{ memory ? memory.text : UNKNOWN }}</strong></div>
        <UsageBar :value="memory ? memory.value : null" />
      </div>
      <div class="meter-row">
        <div class="meter-line"><span>Disk</span><strong data-testid="disk">{{ disk ? disk.text : UNKNOWN }}</strong></div>
        <UsageBar :value="disk ? disk.value : null" />
      </div>
    </div>
  </div>
</template>

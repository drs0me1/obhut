<!-- Genel (DD-298, DD-303; Konsol's first page): the server at a glance, from reads other pages already make. What
     needs attention, only when something does (the health checks that are not ok, each with a link to the tab that
     settles it; nothing is run from here); four figure tiles (CPU, memory, disk, uptime); a card for each service,
     İndirme, Git and Paylaşımlar, whose head leads to its tab, with two figures and "aç"; the connections (Tailscale,
     WireGuard, Tüneller) as rows that lead to their tabs, beside the server's facts and version (on a phone these
     replace the sidebar's cards). İndirme, Paylaşımlar and WireGuard are read on
     opening and every 15 s while the tab is visible; health and resources come from the live store. -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { Icon } from "../components/icons";
import Card from "../components/ui/Card.vue";
import StatusPill from "../components/ui/StatusPill.vue";
import MetricTile from "../components/ui/MetricTile.vue";
import type { Tone } from "../components/ui/types";
import { readIndirme } from "../api/indirme";
import { readGit } from "../api/git";
import { readShares } from "../api/paylasim";
import { readWgState } from "../api/wireguard";
import { readTunel } from "../api/tunel";
import type { Git, Indirme, Paylasimlar, Tunel, WireGuard } from "../api/sema";
import { checkLevel, live, serverNow } from "../live";
import { UNKNOWN, bytes, percent } from "../format";
import { baglantiRoute, filesRoute, servislerRoute, systemRoute } from "../sections";
import { cores, cpu, disk, memory, serverFacts, tailscale, update, version } from "../server";
import { STATES, UNKNOWN_STATE } from "./indirme-durum";
import { GIT_STATES, GIT_UNKNOWN } from "./git-durum";
import { shareState } from "./dosyalar/paylasim/share";
import { onlineCount } from "./wireguard/wg";

const indirme = ref<Indirme | null>(null);
const git = ref<Git | null>(null);
const shares = ref<Paylasimlar | null>(null);
const wg = ref<WireGuard | null>(null);
const tunel = ref<Tunel | null>(null);
const failed = ref<string[]>([]);

const errorText = (err: unknown) => (err instanceof Error ? err.message : String(err));

async function load(): Promise<void> {
  if (document.hidden) return;
  const errors: string[] = [];
  await Promise.all([
    readIndirme().then((v) => (indirme.value = v), (e) => errors.push("İndirme: " + errorText(e))),
    readGit().then((v) => (git.value = v), (e) => errors.push("Git: " + errorText(e))),
    readShares().then((v) => (shares.value = v), (e) => errors.push("Paylaşımlar: " + errorText(e))),
    readWgState().then((v) => (wg.value = v), (e) => errors.push("WireGuard: " + errorText(e))),
    readTunel().then((v) => (tunel.value = v), (e) => errors.push("Tüneller: " + errorText(e))),
  ]);
  failed.value = errors;
}

let timer: number | undefined;
onMounted(() => {
  void load();
  timer = window.setInterval(() => void load(), 15000);
});
onBeforeUnmount(() => window.clearInterval(timer));

// ---- what needs attention: each check that is not ok, with the tab that settles it
const TONE: Record<string, { tone: Tone; text: string }> = {
  danger: { tone: "danger", text: "Sorun var" },
  warning: { tone: "warning", text: "Dikkat" },
};

function placeOf(id: string, detail: string): { to: string; label: string } {
  if (id === "tailscale" || id === "exitnode") return { to: baglantiRoute("tailscale"), label: "Tailscale" };
  if (id.startsWith("disk:")) return { to: filesRoute("depolama"), label: "Depolama" };
  if (id === "reboot") return { to: systemRoute("sunucu"), label: "Sunucu" };
  if (id === "units" && detail.includes("indirme")) return { to: servislerRoute("indirme"), label: "İndirme" };
  if (id === "units" && detail.includes("master-git")) return { to: servislerRoute("git"), label: "Git" };
  if (id === "units" && detail.includes("tunel")) return { to: baglantiRoute("tuneller"), label: "Tüneller" };
  return { to: systemRoute("saglik"), label: "Sağlık" };
}

const attention = computed(() =>
  (live.saglik?.checks ?? [])
    .map((c) => ({ c, level: checkLevel(c.status) }))
    .filter((x) => x.level !== "ok")
    .sort((a, b) => (a.level === b.level ? 0 : a.level === "danger" ? -1 : 1))
    .map((x) => ({ ...x, ...TONE[x.level]!, place: placeOf(x.c.id, x.c.detail ?? "") })),
);

// ---- the download service
const service = computed(() => (indirme.value ? STATES[indirme.value.durum] ?? UNKNOWN_STATE : null));
const gitService = computed(() => (git.value ? GIT_STATES[git.value.durum] ?? GIT_UNKNOWN : null));

// ---- the shares that are open
const openShares = computed(() => (shares.value?.items ?? []).filter((s) => s.active));
const otherShares = computed(() => (shares.value?.items.length ?? 0) - openShares.value.length);

// ---- WireGuard: off, no network, or how many devices are connected
const wireguard = computed<{ text: string; tone: Tone; line: string } | null>(() => {
  const w = wg.value;
  if (!w) return null;
  if (!w.networks.length) return { text: "Ağ yok", tone: "neutral", line: "Kurulu ağ yok; WireGuard kapalı." };
  if (w.durduruldu) return { text: "Kapalı", tone: "neutral", line: `${w.networks.length} ağ · WireGuard kapalı` };
  const active = w.networks.filter((n) => n.active);
  const devices = active.reduce((sum, n) => sum + n.peers.length, 0);
  const online = active.reduce((sum, n) => sum + onlineCount(n, serverNow()), 0);
  return {
    text: active.length ? "Açık" : "Ağlar kapalı",
    tone: active.length ? "ok" : "neutral",
    line: `${active.length} / ${w.networks.length} ağ açık · ${online} / ${devices} cihaz bağlı`,
  };
});
// ---- Tüneller: how many machines are online, how many tunnels are on
const tunnels = computed<{ text: string; tone: Tone; line: string } | null>(() => {
  const t = tunel.value;
  if (!t) return null;
  if (!t.ajanlar.length) return { text: "Makine yok", tone: "neutral", line: "Eklenmiş makine yok." };
  const online = t.ajanlar.filter((a) => a.online).length;
  const on = t.kurallar.filter((r) => r.enabled).length;
  return {
    text: online ? "Bağlı" : "Bağlı makine yok",
    tone: online ? "ok" : "warning",
    line: `${online} / ${t.ajanlar.length} makine çevrimiçi · ${on} / ${t.kurallar.length} tünel açık`,
  };
});
// ---- the download speed while it runs
const speed = computed(() => {
  const v = indirme.value?.kullanim?.indirme_hizi;
  return typeof v === "number" ? bytes(v) + "/sn" : UNKNOWN;
});
const tsTone = computed<Tone>(() => (tailscale.value.level === "unknown" ? "neutral" : tailscale.value.level));
</script>

<template>
  <div class="page-body genel-page">
    <Card v-if="attention.length" title="Dikkat" data-testid="genel-dikkat">
      <template #actions>
        <StatusPill :tone="attention[0]!.tone">{{ attention.length }} konu</StatusPill>
      </template>
      <ul class="genel-list" aria-label="Dikkat isteyen denetimler">
        <li v-for="x in attention" :key="x.c.id" class="genel-item" :data-denetim="x.c.id" :data-durum="x.c.status">
          <StatusPill :tone="x.tone">{{ x.text }}</StatusPill>
          <span class="genel-item-text">
            <strong>{{ x.c.name || x.c.id }}</strong>
            <span class="cell-note">{{ x.c.detail || UNKNOWN }}</span>
          </span>
          <RouterLink :to="x.place.to" class="btn btn-secondary btn-sm">{{ x.place.label }}</RouterLink>
        </li>
      </ul>
    </Card>

    <p v-for="f in failed" :key="f" class="form-error" role="alert">{{ f }}</p>

    <div class="metrics" data-testid="genel-kaynaklar">
      <MetricTile label="İşlemci" :value="cpu === null ? UNKNOWN : percent(cpu)" :note="cores" :bar="cpu" value-id="genel-islemci" />
      <MetricTile label="Bellek" :value="memory ? percent(memory.value) : UNKNOWN" :note="memory ? memory.text : undefined" :bar="memory ? memory.value : null" value-id="genel-bellek" />
      <MetricTile label="Disk" :value="disk ? percent(disk.value) : UNKNOWN" :note="disk ? disk.text : undefined" :bar="disk ? disk.value : null" value-id="genel-disk" />
      <MetricTile label="Açık kalma" :value="serverFacts.uptime" :note="'Obhut ' + version" value-id="genel-acik" />
    </div>

    <div class="genel-services">
      <section class="card svc" aria-labelledby="genel-indirme-baslik" data-testid="genel-indirme">
        <RouterLink :to="servislerRoute('indirme')" class="svc-head">
          <span class="svc-icon" aria-hidden="true"><Icon name="download" :size="18" /></span>
          <h2 id="genel-indirme-baslik" class="card-title">İndirme</h2>
          <StatusPill v-if="service" :tone="service.tone" :dot="service.tone === 'ok'">{{ service.text }}</StatusPill>
          <Icon name="chevron" :size="16" class="svc-chevron" />
        </RouterLink>
        <div class="svc-nums">
          <div><strong data-testid="genel-hiz">{{ speed }}</strong><span>indirme hızı</span></div>
          <div v-if="indirme" data-testid="genel-torrent">
            <strong>{{ indirme.torrent.acik ? "Açık" : "Kapalı" }}</strong><span>torrent portu {{ indirme.torrent.port }}</span>
          </div>
        </div>
        <div class="card-actions-row">
          <a v-if="indirme?.adres" class="btn btn-primary btn-sm" :href="indirme.adres" target="_blank" rel="noopener">
            <Icon name="open" :size="18" />qBittorrent'i aç
          </a>
        </div>
      </section>

      <section class="card svc" aria-labelledby="genel-git-baslik" data-testid="genel-git">
        <RouterLink :to="servislerRoute('git')" class="svc-head">
          <span class="svc-icon" aria-hidden="true"><Icon name="branch" :size="18" /></span>
          <h2 id="genel-git-baslik" class="card-title">Git</h2>
          <StatusPill v-if="gitService" :tone="gitService.tone" :dot="gitService.tone === 'ok'">{{ gitService.text }}</StatusPill>
          <Icon name="chevron" :size="16" class="svc-chevron" />
        </RouterLink>
        <div class="svc-nums">
          <div><strong data-testid="genel-depolar">{{ git && git.depolar !== null ? git.depolar : UNKNOWN }}</strong><span>depo</span></div>
          <div><strong class="mono">{{ git?.surum || UNKNOWN }}</strong><span>sürüm</span></div>
        </div>
        <div class="card-actions-row">
          <a v-if="git?.adres" class="btn btn-secondary btn-sm" :href="git.adres" target="_blank" rel="noopener">
            <Icon name="open" :size="18" />Gitea'yı aç
          </a>
        </div>
      </section>

      <section class="card svc" aria-labelledby="genel-paylasim-baslik" data-testid="genel-paylasimlar">
        <RouterLink :to="filesRoute('paylasimlar')" class="svc-head">
          <span class="svc-icon" aria-hidden="true"><Icon name="share" :size="18" /></span>
          <h2 id="genel-paylasim-baslik" class="card-title">Paylaşımlar</h2>
          <Icon name="chevron" :size="16" class="svc-chevron" />
        </RouterLink>
        <div class="svc-nums">
          <div><strong data-testid="genel-acik-paylasim">{{ shares ? openShares.length : UNKNOWN }}</strong><span>açık</span></div>
          <div><strong>{{ shares ? otherShares : UNKNOWN }}</strong><span>kapalı ya da süresi dolmuş</span></div>
        </div>
        <ul v-if="openShares.length" class="svc-list" aria-label="Açık paylaşımlar">
          <li v-for="s in openShares" :key="s.id" class="cell-note">
            <strong>{{ s.name }}</strong> · {{ s.permission === "rw" ? "okuma ve yazma" : "salt okunur" }} · {{ shareState(s).text }}
          </li>
        </ul>
      </section>
    </div>

    <div class="genel-lower">
      <section class="card" aria-labelledby="genel-baglanti-baslik" data-testid="genel-baglanti">
        <h2 id="genel-baglanti-baslik" class="card-title">Bağlantı</h2>
        <div class="link-rows">
          <RouterLink :to="baglantiRoute('tailscale')" class="link-row" data-testid="genel-tailscale">
            <span class="link-row-name">Tailscale<span class="cell-note">{{ tailscale.detail || "Sunucuya tailnet'ten ulaşılır." }}</span></span>
            <StatusPill :tone="tsTone" :dot="tsTone === 'ok'">{{ tailscale.text }}</StatusPill>
            <Icon name="chevron" :size="16" class="svc-chevron" />
          </RouterLink>
          <RouterLink :to="baglantiRoute('wireguard')" class="link-row" data-testid="genel-wireguard">
            <span class="link-row-name">WireGuard<span class="cell-note">{{ wireguard ? wireguard.line : UNKNOWN }}</span></span>
            <StatusPill v-if="wireguard" :tone="wireguard.tone">{{ wireguard.text }}</StatusPill>
            <Icon name="chevron" :size="16" class="svc-chevron" />
          </RouterLink>
          <RouterLink :to="baglantiRoute('tuneller')" class="link-row" data-testid="genel-tuneller">
            <span class="link-row-name">Tüneller<span class="cell-note">{{ tunnels ? tunnels.line : UNKNOWN }}</span></span>
            <StatusPill v-if="tunnels" :tone="tunnels.tone">{{ tunnels.text }}</StatusPill>
            <Icon name="chevron" :size="16" class="svc-chevron" />
          </RouterLink>
        </div>
      </section>

      <section class="card svc" aria-labelledby="genel-sunucu-baslik" data-testid="genel-sunucu">
        <RouterLink :to="systemRoute('sunucu')" class="svc-head">
          <span class="svc-icon" aria-hidden="true"><Icon name="server" :size="18" /></span>
          <h2 id="genel-sunucu-baslik" class="card-title">Sunucu</h2>
          <Icon name="chevron" :size="16" class="svc-chevron" />
        </RouterLink>
        <dl class="facts">
          <dt>Sistem</dt>
          <dd>{{ serverFacts.os }}</dd>
          <dt>Tailscale</dt>
          <dd class="mono">{{ serverFacts.tailscale }}</dd>
          <dt>İnternet</dt>
          <dd class="mono">{{ serverFacts.wan }}</dd>
          <dt>Obhut</dt>
          <dd data-testid="genel-surum">{{ version }}<template v-if="update"> · {{ update.text }}</template></dd>
        </dl>
      </section>
    </div>
  </div>
</template>

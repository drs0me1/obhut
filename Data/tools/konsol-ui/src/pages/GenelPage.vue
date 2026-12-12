<!-- Genel (DD-298; Konsol's first page): the server at a glance, from reads other pages already make. What needs
     attention (the health checks that are not ok, each with a link to the tab that settles it; nothing is run from
     here), the download service (its state, the torrent port, "qBittorrent'i aç"), the folder shares that are open,
     the connections (Tailscale from the health checks, WireGuard's networks and devices) and the server (resources,
     facts, version; on a phone this replaces the sidebar's cards). İndirme, Paylaşımlar and WireGuard are read on
     opening and every 15 s while the tab is visible; health and resources come from the live store. -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { Icon } from "../components/icons";
import Card from "../components/ui/Card.vue";
import StatusPill from "../components/ui/StatusPill.vue";
import UsageBar from "../components/ui/UsageBar.vue";
import type { Tone } from "../components/ui/types";
import { readIndirme } from "../api/indirme";
import { readGit } from "../api/git";
import { readShares } from "../api/paylasim";
import { readWgState } from "../api/wireguard";
import { readTunel } from "../api/tunel";
import type { Git, Indirme, Paylasimlar, Tunel, WireGuard } from "../api/sema";
import { checkLevel, live, serverNow } from "../live";
import { UNKNOWN, clock, percent } from "../format";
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
const tsTone = computed<Tone>(() => (tailscale.value.level === "unknown" ? "neutral" : tailscale.value.level));
</script>

<template>
  <div class="page-body genel-page">
    <Card title="Dikkat" data-testid="genel-dikkat">
      <template #actions>
        <StatusPill v-if="live.saglik" :tone="attention.length ? attention[0]!.tone : 'ok'" :dot="!attention.length">
          {{ attention.length ? `${attention.length} konu` : "Her şey yolunda" }}
        </StatusPill>
      </template>
      <p v-if="!live.saglik" class="muted">Denetimler okunuyor…</p>
      <ul v-else-if="attention.length" class="genel-list" aria-label="Dikkat isteyen denetimler">
        <li v-for="x in attention" :key="x.c.id" class="genel-item" :data-denetim="x.c.id" :data-durum="x.c.status">
          <StatusPill :tone="x.tone">{{ x.text }}</StatusPill>
          <span class="genel-item-text">
            <strong>{{ x.c.name || x.c.id }}</strong>
            <span class="cell-note">{{ x.c.detail || UNKNOWN }}</span>
          </span>
          <RouterLink :to="x.place.to" class="btn btn-secondary btn-sm">{{ x.place.label }}</RouterLink>
        </li>
      </ul>
      <p v-else class="muted" data-testid="genel-yolunda">Bütün denetimler sorunsuz · son denetim {{ clock(live.saglik.read_at) }}</p>
    </Card>

    <p v-for="f in failed" :key="f" class="form-error" role="alert">{{ f }}</p>

    <div class="genel-grid">
      <Card title="İndirme" data-testid="genel-indirme">
        <template #actions>
          <StatusPill v-if="service" :tone="service.tone" :dot="service.tone === 'ok'">{{ service.text }}</StatusPill>
        </template>
        <p>{{ service ? service.line : "Okunuyor…" }}</p>
        <p v-if="indirme" class="muted" data-testid="genel-torrent">
          Torrent portu {{ indirme.torrent.port }}: {{ indirme.torrent.acik ? "internete açık" : "kapalı" }}
        </p>
        <div class="card-actions-row">
          <a v-if="indirme?.adres" class="btn btn-primary btn-sm" :href="indirme.adres" target="_blank" rel="noopener">
            <Icon name="open" :size="18" />qBittorrent'i aç
          </a>
          <RouterLink :to="servislerRoute('indirme')" class="btn btn-secondary btn-sm">İndirme</RouterLink>
        </div>
      </Card>

      <Card title="Git" data-testid="genel-git">
        <template #actions>
          <StatusPill v-if="gitService" :tone="gitService.tone" :dot="gitService.tone === 'ok'">{{ gitService.text }}</StatusPill>
        </template>
        <p>{{ gitService ? gitService.line : "Okunuyor…" }}</p>
        <p v-if="git && git.depolar !== null" class="muted" data-testid="genel-depolar">{{ git.depolar }} depo</p>
        <div class="card-actions-row">
          <a v-if="git?.adres" class="btn btn-primary btn-sm" :href="git.adres" target="_blank" rel="noopener">
            <Icon name="open" :size="18" />Gitea'yı aç
          </a>
          <RouterLink :to="servislerRoute('git')" class="btn btn-secondary btn-sm">Git</RouterLink>
        </div>
      </Card>

      <Card title="Paylaşımlar" data-testid="genel-paylasimlar">
        <template #actions>
          <StatusPill v-if="shares" :tone="openShares.length ? 'ok' : 'neutral'">{{ openShares.length }} açık</StatusPill>
        </template>
        <ul v-if="openShares.length" class="genel-shares">
          <li v-for="s in openShares" :key="s.id">
            <strong>{{ s.name }}</strong>
            <span class="muted">{{ s.permission === "rw" ? "okuma ve yazma" : "salt okunur" }} · {{ shareState(s).text }}</span>
          </li>
        </ul>
        <p v-else-if="shares" class="muted">Açık paylaşım yok.</p>
        <p v-if="otherShares > 0" class="muted">{{ otherShares }} paylaşım kapalı ya da süresi dolmuş.</p>
        <div class="card-actions-row">
          <RouterLink :to="filesRoute('paylasimlar')" class="btn btn-secondary btn-sm">Paylaşımlar</RouterLink>
        </div>
      </Card>

      <Card title="Bağlantı" data-testid="genel-baglanti">
        <dl class="facts">
          <dt>Tailscale</dt>
          <dd><StatusPill :tone="tsTone" :dot="tsTone === 'ok'">{{ tailscale.text }}</StatusPill></dd>
          <dt>WireGuard</dt>
          <dd>
            <StatusPill v-if="wireguard" :tone="wireguard.tone">{{ wireguard.text }}</StatusPill>
            <span v-if="wireguard" class="cell-note">{{ wireguard.line }}</span>
            <template v-else>{{ UNKNOWN }}</template>
          </dd>
          <dt>Tüneller</dt>
          <dd data-testid="genel-tuneller">
            <StatusPill v-if="tunnels" :tone="tunnels.tone">{{ tunnels.text }}</StatusPill>
            <span v-if="tunnels" class="cell-note">{{ tunnels.line }}</span>
            <template v-else>{{ UNKNOWN }}</template>
          </dd>
        </dl>
        <div class="card-actions-row">
          <RouterLink :to="baglantiRoute('tailscale')" class="btn btn-secondary btn-sm">Tailscale</RouterLink>
          <RouterLink :to="baglantiRoute('wireguard')" class="btn btn-secondary btn-sm">WireGuard</RouterLink>
          <RouterLink :to="baglantiRoute('tuneller')" class="btn btn-secondary btn-sm">Tüneller</RouterLink>
        </div>
      </Card>

      <Card title="Sunucu" data-testid="genel-sunucu">
        <div class="genel-meters">
          <div class="meter-row">
            <div class="meter-line"><span>İşlemci</span><strong>{{ cpu === null ? UNKNOWN : percent(cpu) }}</strong></div>
            <UsageBar :value="cpu" />
            <span class="meter-note">{{ cores }}</span>
          </div>
          <div class="meter-row">
            <div class="meter-line"><span>Bellek</span><strong>{{ memory ? memory.text : UNKNOWN }}</strong></div>
            <UsageBar :value="memory ? memory.value : null" />
          </div>
          <div class="meter-row">
            <div class="meter-line"><span>Disk</span><strong>{{ disk ? disk.text : UNKNOWN }}</strong></div>
            <UsageBar :value="disk ? disk.value : null" />
          </div>
        </div>
        <dl class="facts">
          <dt>Sistem</dt>
          <dd>{{ serverFacts.os }}</dd>
          <dt>Açık kalma</dt>
          <dd>{{ serverFacts.uptime }}</dd>
          <dt>Tailscale</dt>
          <dd class="mono">{{ serverFacts.tailscale }}</dd>
          <dt>İnternet</dt>
          <dd class="mono">{{ serverFacts.wan }}</dd>
          <dt>Obhut</dt>
          <dd data-testid="genel-surum">{{ version }}<template v-if="update"> · {{ update.text }}</template></dd>
        </dl>
        <div class="card-actions-row">
          <RouterLink :to="systemRoute('sunucu')" class="btn btn-secondary btn-sm">Sunucu</RouterLink>
        </div>
      </Card>
    </div>
  </div>
</template>

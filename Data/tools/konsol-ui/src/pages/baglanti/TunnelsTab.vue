<!-- Bağlantı → Tüneller (DD-299): the tunnel hub (Transmitter) built into the server. A machine runs the agent and
     connects out to the hub on TCP 443; a tunnel listens on one machine and carries each connection to an address
     another machine reaches. Adding a machine shows its install commands (a one-time code for 15 minutes);
     removing one takes the typed word, because its tunnels go with it. One change at a time; every change reads
     the whole view again. -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { Icon } from "../../components/icons";
import ConfirmWord from "../../components/ui/ConfirmWord.vue";
import CopyButton from "../../components/ui/CopyButton.vue";
import EmptyState from "../../components/ui/EmptyState.vue";
import Field from "../../components/ui/Field.vue";
import Modal from "../../components/ui/Modal.vue";
import StatusPill from "../../components/ui/StatusPill.vue";
import Switch from "../../components/ui/Switch.vue";
import type { Tone } from "../../components/ui/types";
import { addAgent, addRule, labelAgent, probeAgent, readTunel, reinstallAgent, removeAgent, removeRule, scanAgent, updateRule } from "../../api/tunel";
import type { Tunel, TunelAjani, TunelKuralGorunumu, TunelKuralIstegi, TunelKurulum, TunelServisi } from "../../api/sema";
import { UNKNOWN, clock, since } from "../../format";

const message = (err: unknown) => (err instanceof Error ? err.message : String(err));
const seconds = (iso: string | undefined) => (iso ? Date.parse(iso) / 1000 : null);

// ---- the view
const view = ref<Tunel | null>(null);
const loadError = ref("");
const busy = ref(false);
const note = ref("");
const error = ref("");
const now = ref(Date.now() / 1000);
let seq = 0;

async function load(): Promise<void> {
  if (busy.value) return;
  const mine = ++seq;
  try {
    const value = await readTunel();
    if (mine !== seq) return;
    view.value = value;
    loadError.value = "";
  } catch (err) {
    if (mine === seq) loadError.value = message(err);
  }
}

let timer = 0;
const onVisibility = () => {
  if (!document.hidden) void load();
};
onMounted(() => {
  void load();
  timer = window.setInterval(() => {
    now.value = Date.now() / 1000;
    if (!document.hidden) void load();
  }, 15000);
  document.addEventListener("visibilitychange", onVisibility);
});
onBeforeUnmount(() => {
  clearInterval(timer);
  document.removeEventListener("visibilitychange", onVisibility);
});

const agents = computed(() => view.value?.ajanlar ?? []);
const rules = computed(() => view.value?.kurallar ?? []);
const online = computed(() => agents.value.filter((a) => a.online).length);
const hubAddress = computed(() => (view.value?.merkez.hub_url ?? "").replace(/^wss:\/\//, ""));
// DD-301: the server itself as a target (the hub dials it); only the addresses it lists are reachable.
const serverAgent = computed(() => view.value?.merkez.server_agent ?? "");
const serverTargets = computed(() => view.value?.merkez.server_targets ?? []);
const toServer = computed(() => Boolean(serverAgent.value) && fRule.value.target_agent === serverAgent.value);
const nameOf = (agent: string) => {
  if (agent && agent === serverAgent.value) return "Bu sunucu";
  const a = agents.value.find((x) => x.name === agent);
  return a?.label || agent;
};

/** Runs one change; on success the note says what happened and the view is read again. */
async function write(run: () => Promise<unknown>, done: string): Promise<boolean> {
  if (busy.value) return false;
  busy.value = true;
  error.value = "";
  note.value = "";
  seq += 1;
  try {
    await run();
    note.value = done;
    return true;
  } catch (err) {
    error.value = message(err);
    return false;
  } finally {
    busy.value = false;
    void load();
  }
}

// ---- machines
function agentState(a: TunelAjani): { tone: Tone; text: string } {
  if (!a.online) return { tone: "neutral", text: "Çevrimdışı" };
  return { tone: "ok", text: "Çevrimiçi" };
}
function agentSub(a: TunelAjani): string {
  const parts = [a.label ? a.name : "", a.os ?? "", a.version ? "sürüm " + a.version : ""].filter(Boolean);
  return parts.join(" · ");
}
const lastSeen = (a: TunelAjani) => (a.online ? "şimdi" : a.last_seen ? since(seconds(a.last_seen), now.value) : "hiç bağlanmadı");

type Panel =
  | { kind: "ajan-ekle" }
  | { kind: "kurulum"; install: TunelKurulum; again: boolean }
  | { kind: "etiket"; agent: TunelAjani }
  | { kind: "servisler"; agent: TunelAjani }
  | { kind: "ajan-kaldir"; agent: TunelAjani }
  | { kind: "kural"; rule: TunelKuralGorunumu | null }
  | { kind: "kural-kaldir"; rule: TunelKuralGorunumu };
const panel = ref<Panel | null>(null);
const confirmed = ref(false);
const fName = ref("");
const fLabel = ref("");
const formError = ref("");

function open(p: Panel): void {
  error.value = "";
  formError.value = "";
  confirmed.value = false;
  if (p.kind === "ajan-ekle") fName.value = "";
  if (p.kind === "etiket") fLabel.value = p.agent.label ?? "";
  if (p.kind === "kural") fillRule(p.rule);
  panel.value = p;
}
function close(): void {
  if (!busy.value) panel.value = null;
}

const NAME = /^[a-z0-9][a-z0-9-]{0,31}$/;
async function submitAgent(): Promise<void> {
  const name = fName.value.trim();
  if (!NAME.test(name)) {
    formError.value = "Küçük harf, rakam ve tire; en çok 32 karakter.";
    return;
  }
  let install: TunelKurulum | null = null;
  if (await write(async () => (install = await addAgent(name)), `${name} eklendi; kurulum komutunu makinede çalıştırın.`) && install) {
    panel.value = { kind: "kurulum", install, again: false };
  } else formError.value = error.value;
}

async function reinstall(a: TunelAjani): Promise<void> {
  let install: TunelKurulum | null = null;
  if (await write(async () => (install = await reinstallAgent(a.name)), `${a.label || a.name} için yeni kurulum komutu hazır.`) && install) {
    panel.value = { kind: "kurulum", install, again: true };
  }
}

async function submitLabel(a: TunelAjani): Promise<void> {
  const label = fLabel.value.trim();
  if (await write(() => labelAgent(a.name, label), label ? `${a.name} artık “${label}” olarak görünüyor.` : `${a.name} görünen adı kaldırıldı.`)) {
    panel.value = null;
  } else formError.value = error.value;
}

async function scan(a: TunelAjani): Promise<void> {
  let fresh: TunelAjani | null = null;
  const ok = await write(async () => (fresh = await scanAgent(a.name)), `${a.label || a.name} servisleri yeniden okundu.`);
  // The hub's reply is the live agent without its display name (that is the hub's state file's).
  if (ok && fresh && panel.value?.kind === "servisler") panel.value = { kind: "servisler", agent: { ...(fresh as TunelAjani), label: a.label } };
}

const probes = ref<Record<string, string>>({});
async function probe(a: TunelAjani, s: TunelServisi): Promise<void> {
  const key = a.name + " " + s.addr;
  probes.value = { ...probes.value, [key]: "Soruluyor…" };
  try {
    const r = await probeAgent(a.name, s.addr);
    probes.value = { ...probes.value, [key]: [r.kind, r.detail].filter(Boolean).join(" · ") || "tanınmadı" };
  } catch (err) {
    probes.value = { ...probes.value, [key]: message(err) };
  }
}
const serviceText = (s: TunelServisi) => [s.label, s.container ? "kapsayıcı " + s.container : "", s.process].filter(Boolean).join(" · ") || s.proto;

async function confirmRemoveAgent(a: TunelAjani): Promise<void> {
  if (await write(() => removeAgent(a.name), `${a.label || a.name} ve tünelleri kaldırıldı.`)) panel.value = null;
}

// ---- tunnels
const fRule = ref<TunelKuralIstegi>({ name: "", listen_agent: "", listen: "", target_agent: "", target: "", enabled: true });

function fillRule(rule: TunelKuralGorunumu | null, service?: { agent: string; addr: string }): void {
  const first = agents.value[0]?.name ?? "";
  fRule.value = rule
    ? { name: rule.name ?? "", listen_agent: rule.listen_agent, listen: rule.listen, target_agent: rule.target_agent, target: rule.target, enabled: rule.enabled }
    : { name: "", listen_agent: first, listen: "", target_agent: service?.agent ?? first, target: service?.addr ?? "", enabled: true };
}

function tunnelTo(a: TunelAjani, s: TunelServisi): void {
  const port = s.addr.slice(s.addr.lastIndexOf(":") + 1);
  open({ kind: "kural", rule: null });
  fillRule(null, { agent: a.name, addr: "127.0.0.1:" + port });
  fRule.value.name = s.label || "";
}

async function submitRule(): Promise<void> {
  const r = { ...fRule.value, name: fRule.value.name.trim(), listen: fRule.value.listen.trim(), target: fRule.value.target.trim() };
  if (!r.listen_agent || !r.target_agent || !r.listen || !r.target) {
    formError.value = "Dinleyen ve hedef makineyi, iki adresi de girin.";
    return;
  }
  const editing = panel.value?.kind === "kural" ? panel.value.rule : null;
  const done = `${r.name || r.listen} tüneli ${editing ? "kaydedildi" : "eklendi"}.`;
  if (await write(() => (editing ? updateRule(editing.id, r) : addRule(r)), done)) panel.value = null;
  else formError.value = error.value;
}

function ruleBody(rule: TunelKuralGorunumu, enabled: boolean): TunelKuralIstegi {
  return { name: rule.name ?? "", listen_agent: rule.listen_agent, listen: rule.listen, target_agent: rule.target_agent, target: rule.target, enabled };
}
function toggleRule(rule: TunelKuralGorunumu, on: boolean): void {
  void write(() => updateRule(rule.id, ruleBody(rule, on)), `${rule.name || rule.listen} tüneli ${on ? "açıldı" : "kapatıldı"}.`);
}

function ruleState(r: TunelKuralGorunumu): { tone: Tone; text: string } {
  if (!r.enabled) return { tone: "neutral", text: "Kapalı" };
  if (r.error) return { tone: "danger", text: "Hata" };
  if (!r.listen_online) return { tone: "warning", text: "Dinleyen çevrimdışı" };
  if (!r.target_online) return { tone: "warning", text: "Hedef çevrimdışı" };
  return { tone: "ok", text: "Çalışıyor" };
}

async function confirmRemoveRule(r: TunelKuralGorunumu): Promise<void> {
  if (await write(() => removeRule(r.id), `${r.name || r.listen} tüneli kaldırıldı.`)) panel.value = null;
}

const panelTitle = computed(() => {
  const p = panel.value;
  if (!p) return "";
  switch (p.kind) {
    case "ajan-ekle":
      return "Makine ekle";
    case "kurulum":
      return `${p.install.name}: kurulum`;
    case "etiket":
      return `${p.agent.name}: görünen ad`;
    case "servisler":
      return `${p.agent.label || p.agent.name}: servisler`;
    case "ajan-kaldir":
      return `“${p.agent.label || p.agent.name}” kaldırılsın mı?`;
    case "kural":
      return p.rule ? "Tüneli düzenle" : "Tünel ekle";
    case "kural-kaldir":
      return `“${p.rule.name || p.rule.listen}” tüneli kaldırılsın mı?`;
  }
  return "";
});
const tunnelsOf = (a: TunelAjani) => rules.value.filter((r) => r.listen_agent === a.name || r.target_agent === a.name).length;
</script>

<template>
  <div class="tunnels" data-testid="tunnels">
    <section class="card" aria-labelledby="tunel-merkez" data-testid="tunnel-hub">
      <div class="card-head">
        <h2 id="tunel-merkez" class="card-title">Tünel merkezi</h2>
        <button type="button" class="btn btn-primary btn-sm" :disabled="!view || busy" data-testid="tunnel-add-agent" @click="open({ kind: 'ajan-ekle' })">
          <Icon name="plus" :size="16" />Makine ekle
        </button>
      </div>
      <dl v-if="view" class="facts">
        <dt>Adres</dt>
        <dd class="mono">{{ hubAddress || UNKNOWN }}</dd>
        <dt>Makineler</dt>
        <dd data-testid="tunnel-online">{{ online }}/{{ agents.length }} çevrimiçi</dd>
        <dt>Tüneller</dt>
        <dd>{{ rules.length }}</dd>
        <dt>Sürüm</dt>
        <dd class="mono">{{ view.merkez.version }}</dd>
      </dl>
      <p class="meter-note">Makineler bu adrese TCP 443 ile bağlanır; sertifika parmak iziyle doğrulanır. Tüneller makineler arasında taşınır, sunucunun kendisinde port açılmaz.</p>
    </section>

    <p class="sr-only" role="status">{{ busy ? "Kaydediliyor…" : note }}</p>
    <p v-if="note && !busy" class="action-note" aria-hidden="true" data-testid="tunnel-note">{{ note }}</p>
    <p v-if="loadError" class="form-error" role="alert" data-testid="tunnel-load-error">Tünel merkezi okunamadı: {{ loadError }}</p>
    <p v-if="error && !panel" class="form-error" role="alert" data-testid="tunnel-error">{{ error }}</p>

    <template v-if="view">
      <section v-if="!agents.length" class="card" aria-label="Makine yok" data-testid="tunnel-empty">
        <EmptyState title="Henüz makine yok" text="Bir makineyi eklemek için kurulum komutunu o makinede çalıştırın; makine sunucuya kendisi bağlanır, makinenin ağında port açmak gerekmez." icon="tailnet">
          <button type="button" class="btn btn-primary" :disabled="busy" @click="open({ kind: 'ajan-ekle' })"><Icon name="plus" :size="18" />Makine ekle</button>
        </EmptyState>
      </section>

      <section v-else class="card" aria-labelledby="tunel-makineler" data-testid="tunnel-agents">
        <div class="card-head">
          <h3 id="tunel-makineler" class="card-title">Makineler</h3>
        </div>
        <div class="table-wrap">
          <table class="data-table tunnel-table">
            <thead>
              <tr>
                <th scope="col">Makine</th>
                <th scope="col">Durum</th>
                <th scope="col">Son görülme</th>
                <th scope="col">Servis</th>
                <th scope="col"><span class="sr-only">Eylemler</span></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in agents" :key="a.name" :class="{ 'row-off': !a.online }" :data-makine="a.name">
                <th scope="row" class="col-main">
                  <strong>{{ a.label || a.name }}</strong>
                  <span v-if="agentSub(a)" class="cell-sub">{{ agentSub(a) }}</span>
                </th>
                <td data-label="Durum"><StatusPill :tone="agentState(a).tone" :dot="a.online">{{ agentState(a).text }}</StatusPill></td>
                <td data-label="Son görülme">{{ lastSeen(a) }}</td>
                <td data-label="Servis">
                  <button type="button" class="btn btn-secondary btn-sm" :disabled="!a.online && !a.services.length" data-eylem="servisler" @click="open({ kind: 'servisler', agent: a })">
                    {{ a.services.length }} servis
                  </button>
                </td>
                <td class="col-act">
                  <span class="row-actions">
                    <button type="button" class="icon-btn" :disabled="busy || !a.online" :aria-label="`${a.name} servislerini yeniden oku`" :title="`${a.name} servislerini yeniden oku`" data-eylem="tara" @click="scan(a)"><Icon name="refresh" :size="18" /></button>
                    <button type="button" class="icon-btn" :disabled="busy" :aria-label="`${a.name} görünen adı`" :title="`${a.name} görünen adı`" data-eylem="etiket" @click="open({ kind: 'etiket', agent: a })"><Icon name="pencil" :size="18" /></button>
                    <button type="button" class="icon-btn" :disabled="busy" :aria-label="`${a.name} için yeni kurulum komutu`" :title="`${a.name} için yeni kurulum komutu`" data-eylem="kur" @click="reinstall(a)"><Icon name="key" :size="18" /></button>
                    <button type="button" class="icon-btn" :disabled="busy" :aria-label="`${a.name} makinesini kaldır`" :title="`${a.name} makinesini kaldır`" data-eylem="kaldir" @click="open({ kind: 'ajan-kaldir', agent: a })"><Icon name="trash" :size="18" /></button>
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="agents.length" class="card" aria-labelledby="tunel-tuneller" data-testid="tunnel-rules">
        <div class="card-head">
          <h3 id="tunel-tuneller" class="card-title">Tüneller</h3>
          <button type="button" class="btn btn-primary btn-sm" :disabled="busy" data-testid="tunnel-add-rule" @click="open({ kind: 'kural', rule: null })">
            <Icon name="plus" :size="16" />Tünel ekle
          </button>
        </div>
        <p v-if="!rules.length" class="meter-note" data-testid="tunnel-no-rules">Henüz tünel yok. Bir makinenin servisinden ya da Tünel ekle'den açabilirsiniz.</p>
        <div v-else class="table-wrap">
          <table class="data-table tunnel-table">
            <thead>
              <tr>
                <th scope="col">Tünel</th>
                <th scope="col">Açık</th>
                <th scope="col">Durum</th>
                <th scope="col"><span class="sr-only">Eylemler</span></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in rules" :key="r.id" :class="{ 'row-off': !r.enabled }" :data-tunel="r.id">
                <th scope="row" class="col-main">
                  <strong>{{ r.name || r.listen }}</strong>
                  <span class="cell-sub mono">{{ nameOf(r.listen_agent) }} {{ r.listen }} → {{ nameOf(r.target_agent) }} {{ r.target }}</span>
                  <span v-if="r.error" class="cell-note warn-text">{{ r.error }}</span>
                </th>
                <td data-label="Açık">
                  <Switch :model-value="r.enabled" :label="`${r.name || r.listen} tüneli açık`" hide-label :disabled="busy" @update:model-value="toggleRule(r, $event)" />
                </td>
                <td data-label="Durum"><StatusPill :tone="ruleState(r).tone" :dot="ruleState(r).tone === 'ok'">{{ ruleState(r).text }}</StatusPill></td>
                <td class="col-act">
                  <span class="row-actions">
                    <button type="button" class="icon-btn" :disabled="busy" :aria-label="`${r.name || r.listen} tünelini düzenle`" :title="`${r.name || r.listen} tünelini düzenle`" data-eylem="duzenle" @click="open({ kind: 'kural', rule: r })"><Icon name="pencil" :size="18" /></button>
                    <button type="button" class="icon-btn" :disabled="busy" :aria-label="`${r.name || r.listen} tünelini kaldır`" :title="`${r.name || r.listen} tünelini kaldır`" data-eylem="kaldir" @click="open({ kind: 'kural-kaldir', rule: r })"><Icon name="trash" :size="18" /></button>
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
    <p v-else-if="!loadError" class="meter-note">Tünel merkezi okunuyor…</p>

    <Modal :open="panel !== null" :title="panelTitle" @close="close">
      <template v-if="panel?.kind === 'ajan-ekle'">
        <Field v-slot="{ id, describedby, invalid }" label="Makinenin adı" hint="Küçük harf, rakam ve tire. Tünellerde ve makinedeki ayar dosyasında bu ad geçer; sonra değişmez, görünen ad ayrıca verilebilir." :error="formError">
          <input :id="id" v-model="fName" class="input" type="text" maxlength="32" autocomplete="off" spellcheck="false" placeholder="ör. ofis, ev-nas"
            :aria-describedby="describedby" :aria-invalid="invalid || undefined" data-autofocus @keydown.enter.prevent="submitAgent" />
        </Field>
      </template>

      <template v-else-if="panel?.kind === 'kurulum'">
        <p class="meter-note">
          Komut {{ clock(seconds(panel.install.install.expires_at)) }} saatine kadar, tek kez çalışır. Yönetici olarak çalıştırın; ajan bir sistem servisi olarak kurulur ve
          sunucunun sertifikasını parmak iziyle doğrular.<template v-if="panel.again"> Makinenin eski anahtarı, yeni kurulum bağlanınca geçersiz olur.</template>
        </p>
        <Field v-slot="{ id }" label="Linux ve macOS (terminal)">
          <div class="install-command">
            <code :id="id" class="mono wrap" data-testid="install-linux">{{ panel.install.install.linux }}</code>
            <CopyButton :text="panel.install.install.linux" label="Linux ve macOS komutu" />
          </div>
        </Field>
        <Field v-slot="{ id }" label="Windows (yönetici PowerShell)">
          <div class="install-command">
            <code :id="id" class="mono wrap" data-testid="install-windows">{{ panel.install.install.windows }}</code>
            <CopyButton :text="panel.install.install.windows" label="Windows komutu" />
          </div>
        </Field>
      </template>

      <template v-else-if="panel?.kind === 'etiket'">
        <Field v-slot="{ id, describedby, invalid }" label="Görünen ad" hint="Yalnız Konsol'da görünür; boş bırakılırsa makinenin adı görünür." :error="formError">
          <input :id="id" v-model="fLabel" class="input" type="text" maxlength="40" autocomplete="off" :placeholder="panel.agent.name"
            :aria-describedby="describedby" :aria-invalid="invalid || undefined" data-autofocus @keydown.enter.prevent="submitLabel(panel.agent)" />
        </Field>
      </template>

      <template v-else-if="panel?.kind === 'servisler'">
        <p class="meter-note">
          Makinede dinleyen portlar<template v-if="panel.agent.scanned_at">, {{ since(seconds(panel.agent.scanned_at), now) }} okundu</template>. Tanı, portun ne olduğunu makineye sorar.
        </p>
        <p v-if="!panel.agent.services.length" class="meter-note">Dinleyen servis bildirilmedi.</p>
        <ul v-else class="service-list" data-testid="tunnel-services">
          <li v-for="s in panel.agent.services" :key="s.proto + s.addr">
            <span class="cell-stack">
              <span class="mono">{{ s.proto }} {{ s.addr }}</span>
              <span class="cell-sub">{{ probes[panel.agent.name + ' ' + s.addr] || serviceText(s) }}</span>
            </span>
            <span class="row-actions">
              <button type="button" class="btn btn-secondary btn-sm" :disabled="!panel.agent.online" @click="probe(panel.agent, s)">Tanı</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="tunnelTo(panel.agent, s)">Tünel aç</button>
            </span>
          </li>
        </ul>
      </template>

      <template v-else-if="panel?.kind === 'ajan-kaldir'">
        <ul class="modal-list">
          <li><Icon name="key" :size="18" /><span>Makinenin anahtarı geçersiz olur; ajan bir daha bağlanamaz.</span></li>
          <li><Icon name="lines" :size="18" /><span>Bu makineyi kullanan {{ tunnelsOf(panel.agent) }} tünel de silinir.</span></li>
          <li><Icon name="info" :size="18" /><span>Makinedeki ajan servisi kendiliğinden kaldırılmaz.</span></li>
        </ul>
        <ConfirmWord v-model:confirmed="confirmed" />
        <p v-if="error" class="form-error" role="alert">{{ error }}</p>
      </template>

      <template v-else-if="panel?.kind === 'kural'">
        <Field v-slot="{ id }" label="Ad" optional>
          <input :id="id" v-model="fRule.name" class="input" type="text" maxlength="64" autocomplete="off" placeholder="ör. Ofis SSH" data-autofocus />
        </Field>
        <Field v-slot="{ id }" label="Dinleyen makine" hint="Bağlantıların girdiği makine.">
          <select :id="id" v-model="fRule.listen_agent" class="input">
            <option v-for="a in agents" :key="a.name" :value="a.name">{{ a.label || a.name }}</option>
          </select>
        </Field>
        <Field v-slot="{ id }" label="Dinleme adresi" hint="ör. 2222 ya da 127.0.0.1:2222; adres verilmezse yalnız makinenin kendisi bağlanabilir (127.0.0.1).">
          <input :id="id" v-model="fRule.listen" class="input mono" type="text" autocomplete="off" spellcheck="false" placeholder="127.0.0.1:2222" />
        </Field>
        <Field v-slot="{ id }" label="Hedef makine" hint="Bağlantıyı hedef adrese açan makine.">
          <select :id="id" v-model="fRule.target_agent" class="input" @change="toServer && !serverTargets.includes(fRule.target) && (fRule.target = serverTargets[0] ?? '')">
            <option v-for="a in agents" :key="a.name" :value="a.name">{{ a.label || a.name }}</option>
            <option v-if="serverAgent && serverTargets.length" :value="serverAgent">Bu sunucu</option>
          </select>
        </Field>
        <Field v-if="toServer" v-slot="{ id }" label="Hedef adresi" hint="Sunucuda tünelle yalnız Gitea'ya ulaşılır.">
          <select :id="id" v-model="fRule.target" class="input mono">
            <option v-for="t in serverTargets" :key="t" :value="t">{{ t }}</option>
          </select>
        </Field>
        <Field v-else v-slot="{ id }" label="Hedef adresi" hint="Hedef makinenin ulaştığı adres, ör. 127.0.0.1:22 ya da 192.0.2.10:3389.">
          <input :id="id" v-model="fRule.target" class="input mono" type="text" autocomplete="off" spellcheck="false" placeholder="127.0.0.1:22" />
        </Field>
        <Switch v-model="fRule.enabled" label="Tünel açık" />
        <p v-if="formError" class="form-error" role="alert">{{ formError }}</p>
      </template>

      <template v-else-if="panel?.kind === 'kural-kaldir'">
        <p class="mono">{{ nameOf(panel.rule.listen_agent) }} {{ panel.rule.listen }} → {{ nameOf(panel.rule.target_agent) }} {{ panel.rule.target }}</p>
        <p class="meter-note">Tünelden geçen bağlantılar kesilir.</p>
        <p v-if="error" class="form-error" role="alert">{{ error }}</p>
      </template>

      <template #actions>
        <template v-if="panel?.kind === 'kurulum' || panel?.kind === 'servisler'">
          <button v-if="panel.kind === 'servisler'" type="button" class="btn btn-secondary" :disabled="busy || !panel.agent.online" @click="scan(panel.agent)"><Icon name="refresh" :size="16" />Yeniden oku</button>
          <button type="button" class="btn btn-primary" @click="close">Kapat</button>
        </template>
        <template v-else>
          <button type="button" class="btn btn-secondary" :disabled="busy" @click="close">Vazgeç</button>
          <button v-if="panel?.kind === 'ajan-ekle'" type="button" class="btn btn-primary" :disabled="busy" data-testid="tunnel-agent-go" @click="submitAgent">{{ busy ? "Ekleniyor…" : "Ekle" }}</button>
          <button v-else-if="panel?.kind === 'etiket'" type="button" class="btn btn-primary" :disabled="busy" @click="submitLabel(panel.agent)">Kaydet</button>
          <button v-else-if="panel?.kind === 'ajan-kaldir'" type="button" class="btn btn-danger" :disabled="busy || !confirmed" data-testid="tunnel-agent-remove" @click="confirmRemoveAgent(panel.agent)">Makineyi kaldır</button>
          <button v-else-if="panel?.kind === 'kural'" type="button" class="btn btn-primary" :disabled="busy" data-testid="tunnel-rule-go" @click="submitRule">{{ panel.rule ? "Kaydet" : "Tünel ekle" }}</button>
          <button v-else-if="panel?.kind === 'kural-kaldir'" type="button" class="btn btn-danger" :disabled="busy" @click="confirmRemoveRule(panel.rule)">Tüneli kaldır</button>
        </template>
      </template>
    </Modal>
  </div>
</template>

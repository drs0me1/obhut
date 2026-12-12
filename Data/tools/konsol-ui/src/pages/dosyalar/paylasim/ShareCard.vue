<!-- One folder share (DD-192): the folder, its state, the account (copyable), Düzenle and Kaldır, and its access:
     the switch, the permission and the duration, saved at once (the page asks first where the server needs an
     acknowledgement: read/write). When it cannot be used, the server's reason; the address with copy and the
     fields Infuse asks for. Every control is off while a change is being saved. -->
<script setup lang="ts">
import { computed, useId } from "vue";
import { Icon } from "../../../components/icons";
import CopyButton from "../../../components/ui/CopyButton.vue";
import Field from "../../../components/ui/Field.vue";
import StatusPill from "../../../components/ui/StatusPill.vue";
import Switch from "../../../components/ui/Switch.vue";
import type { Paylasim } from "../../../api/sema";
import type { ShareDays } from "../../../api/paylasim";
import { DURATIONS, PERMISSIONS, endpointOf, expiryText, fullPath, shareState } from "./share";

const props = defineProps<{ share: Paylasim; root: string; busy: boolean; error: string }>();
const emit = defineEmits<{
  toggle: [on: boolean];
  permission: [value: "ro" | "rw"];
  days: [value: ShareDays];
  edit: [];
  remove: [];
}>();

const titleId = useId();
const reasonId = useId();
const state = computed(() => shareState(props.share));
const endpoint = computed(() => endpointOf(props.share.url));
// A share whose folder is gone cannot be turned on from here.
const blocked = computed(() => !props.share.enabled && !props.share.available);

function onPermission(event: Event): void {
  const el = event.target as HTMLSelectElement;
  const value = el.value as "ro" | "rw";
  // The select shows the saved value until the server answers (or the question is declined).
  el.value = props.share.permission;
  if (value !== props.share.permission) emit("permission", value);
}

const durationValue = computed(() => (props.share.expires === null ? "0" : "keep"));

function onDays(event: Event): void {
  const el = event.target as HTMLSelectElement;
  const raw = el.value;
  el.value = durationValue.value;
  if (raw === "keep") return;
  const days = Number(raw) as ShareDays;
  if (days === 0 && props.share.expires === null) return;
  emit("days", days);
}
</script>

<template>
  <article class="card share-card" :aria-labelledby="titleId" :data-paylasim="share.id">
    <div class="share-top">
      <span class="share-icon" aria-hidden="true"><Icon name="folder" :size="20" /></span>
      <div class="share-title">
        <h3 :id="titleId" class="card-title wrap">{{ share.name }}</h3>
        <span class="mono wrap muted" data-testid="share-path">{{ fullPath(root, share.path) }}</span>
      </div>
      <StatusPill :tone="state.tone" :dot="state.tone === 'ok'" data-testid="share-state">{{ state.text }}</StatusPill>
      <span class="row-actions share-actions">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" :aria-label="`${share.name} paylaşımını düzenle`" data-eylem="duzenle" @click="emit('edit')">
          <Icon name="pencil" :size="16" />Düzenle
        </button>
        <button type="button" class="btn btn-danger-quiet btn-sm" :disabled="busy" :aria-label="`${share.name} paylaşımını kaldır`" data-eylem="kaldir" @click="emit('remove')">
          <Icon name="trash" :size="16" />Kaldır
        </button>
      </span>
    </div>
    <div class="share-account">
      <span class="share-account-user">
        <span class="muted">Kullanıcı</span>
        <span class="mono wrap" data-testid="share-user">{{ share.username }}</span>
        <CopyButton :text="share.username" :label="`${share.name} kullanıcı adı`" />
      </span>
      <span class="meter-note">Parola Düzenle'den yenilenir.</span>
    </div>
    <p v-if="error" class="form-error" role="alert" data-testid="share-error">{{ error }}</p>
    <section class="share-conn" :class="{ 'share-conn-on': share.active }" :aria-label="`${share.name} erişimi`">
      <div class="share-conn-head">
        <p class="share-conn-state">
          <span class="share-conn-title">WebDAV</span>
          <span class="meter-note" data-testid="share-expiry">{{ expiryText(share) }}</span>
        </p>
        <Switch
          :model-value="share.enabled"
          :label="`${share.name} paylaşımı`"
          hide-label
          :disabled="busy || blocked"
          :describedby="share.reason ? reasonId : undefined"
          data-testid="share-switch"
          @update:model-value="emit('toggle', $event)"
        />
      </div>
      <p v-if="share.reason" :id="reasonId" class="cell-note" :class="{ 'warn-text': share.enabled || !share.available }" data-testid="share-reason">{{ share.reason }}</p>
      <div class="share-conn-controls">
        <Field v-slot="{ id }" label="İzin">
          <select :id="id" class="input" :value="share.permission" :disabled="busy" :aria-label="`${share.name} erişim izni`" data-alan="izin" @change="onPermission">
            <option v-for="p in PERMISSIONS" :key="p.id" :value="p.id">{{ p.text }}</option>
          </select>
        </Field>
        <Field v-slot="{ id }" label="Süre">
          <select :id="id" class="input" :value="durationValue" :disabled="busy" :aria-label="`${share.name} paylaşım süresi`" data-alan="sure" @change="onDays">
            <option v-if="share.expires !== null" value="keep">{{ expiryText(share) }}</option>
            <option v-for="d in DURATIONS" :key="d.days" :value="String(d.days)">{{ d.days ? `${d.text} (bugünden)` : d.text }}</option>
          </select>
        </Field>
      </div>
      <template v-if="endpoint">
        <div class="share-address">
          <span class="mono wrap" data-testid="share-url">{{ endpoint.url }}</span>
          <CopyButton :text="endpoint.url" :label="`${share.name} adresi`" />
        </div>
        <dl class="share-infuse" :aria-label="`${share.name} için Infuse alanları`" data-testid="share-infuse">
          <div><dt>Infuse</dt><dd>WebDAV (HTTP)</dd></div>
          <div><dt>Adres</dt><dd class="mono">{{ endpoint.host }}</dd></div>
          <div><dt>Port</dt><dd class="mono">{{ endpoint.port }}</dd></div>
          <div><dt>Yol</dt><dd class="mono">{{ endpoint.path }}</dd></div>
        </dl>
        <p v-if="!share.active" class="meter-note">Paylaşım kullanılabilir olunca bu adresten erişilir.</p>
      </template>
      <p v-else class="meter-note" data-testid="share-no-url">Paylaşım adresi kullanılamıyor.</p>
    </section>
  </article>
</template>

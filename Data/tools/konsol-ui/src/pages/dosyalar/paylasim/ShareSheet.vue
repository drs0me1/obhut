<!-- A share's sheet (DD-158, DD-192): a new share (?yeni=<folder>) chooses its folder in the user area, its
     account and its access: switch, permission and duration (read/write asks for its acknowledgement right
     there); an edit (?paylasim=<id>) changes the folder, the user name or, when typed, the password, while the
     access stays on the card. The
     password can be shown, generated (20 random bytes as hex) and copied; it is never kept in the browser
     and is cleared when the sheet closes. The page sends the request; its refusal is shown here in the
     server's words and the form stays. Closing or reloading the browser tab with a draft asks first. -->
<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from "vue";
import { Icon } from "../../../components/icons";
import CopyButton from "../../../components/ui/CopyButton.vue";
import Field from "../../../components/ui/Field.vue";
import Modal from "../../../components/ui/Modal.vue";
import Switch from "../../../components/ui/Switch.vue";
import ShareFolderPicker from "./ShareFolderPicker.vue";
import { useLeaveGuard } from "../../../leave";
import type { Paylasim, Paylasimlar } from "../../../api/sema";
import type { ShareDays, ShareSave } from "../../../api/paylasim";
import { DURATIONS, PERMISSIONS, cleanPath, fullPath, generatePassword, limitsText, passwordProblem, pathProblem, usernameProblem } from "./share";

const props = defineProps<{
  open: boolean;
  /** null: a new share. */
  share: Paylasim | null;
  /** The folder a new share starts with (the address's ?yeni=). */
  path: string;
  view: Paylasimlar | null;
  root: string;
  sending: boolean;
  error: string;
}>();
const emit = defineEmits<{ close: []; pick: [path: string]; submit: [body: ShareSave, done: string]; edit: [id: string]; remove: [share: Paylasim] }>();

interface Draft {
  enabled: boolean;
  permission: "ro" | "rw";
  days: ShareDays;
  ack: boolean;
}

const fPath = ref("");
const fUser = ref("");
const fPass = ref("");
const showPass = ref(false);
const generated = ref(false);
const tried = ref(false);
// A new share starts on, read-only, for seven days (the share manager's own default).
const freshDraft = (): Draft => ({ enabled: true, permission: "ro", days: 7, ack: false });
const draft = ref<Draft>(freshDraft());
const formId = useId();

const creating = computed(() => props.share === null);
const items = computed(() => props.view?.items ?? []);


function reset(): void {
  fPath.value = props.share ? props.share.path : cleanPath(props.path);
  fUser.value = props.share ? props.share.username : "";
  fPass.value = "";
  showPass.value = false;
  generated.value = false;
  tried.value = false;
  draft.value = freshDraft();
}

watch(
  () => [props.open, props.share?.id ?? ""] as const,
  ([open], before) => {
    if (open && (!before || !before[0] || before[1] !== (props.share?.id ?? ""))) reset();
    // The password leaves memory as soon as the sheet closes.
    if (!open) fPass.value = "";
  },
  { immediate: true },
);
// The folder follows the address while a new share is open (a link from the folder list, Back).
watch(
  () => props.path,
  (p) => {
    if (props.open && creating.value && cleanPath(p) !== fPath.value) fPath.value = cleanPath(p);
  },
);

function pick(path: string): void {
  fPath.value = path;
  emit("pick", path);
}

// ---- the rules (the server checks them again)
const existing = computed(() => (creating.value ? items.value.find((s) => s.path === fPath.value) ?? null : null));
const pathError = computed(() => pathProblem(fPath.value));
const userError = computed(() => usernameProblem(fUser.value.trim(), items.value, props.share?.id ?? ""));
const passError = computed(() => passwordProblem(fPass.value, creating.value));
const ackError = computed(() => (creating.value && draft.value.permission === "rw" && !draft.value.ack ? "Yazma iznini onaylayın." : ""));
const problems = computed(() =>
  [pathError.value, existing.value ? "Bu klasör zaten paylaşılıyor." : "", userError.value, passError.value, ackError.value].filter(Boolean),
);
const show = (text: string) => (tried.value ? text : "");

const changed = computed(() => {
  const s = props.share;
  if (!s) return true;
  return fPath.value !== s.path || fUser.value.trim() !== s.username || fPass.value !== "";
});
const dirty = computed(() => props.open && (creating.value ? Boolean(fPath.value || fUser.value || fPass.value) : changed.value));
useLeaveGuard(dirty);

const title = computed(() => {
  if (props.share) return `${props.share.name} · paylaşımı düzenle`;
  const name = fPath.value.split("/").pop();
  return name ? `${name} · WebDAV ile paylaş` : "Klasör paylaş";
});
const description = computed(() =>
  props.share ? `${fullPath(props.root, props.share.path)} · klasör ve hesap` : "Klasör ve hesap · Tailscale üzerinden WebDAV",
);

function generate(): void {
  fPass.value = generatePassword();
  showPass.value = true;
  generated.value = true;
}

async function submit(): Promise<void> {
  if (props.sending) return;
  tried.value = true;
  if (problems.value.length) {
    await nextTick();
    document.querySelector<HTMLElement>(`#${CSS.escape(formId)} [aria-invalid="true"]`)?.focus();
    return;
  }
  const user = fUser.value.trim();
  if (creating.value) {
    const d = draft.value;
    const body: ShareSave = {
      path: fPath.value,
      username: user,
      password: fPass.value,
      enabled: d.enabled,
      permission: d.permission,
      days: d.days,
      ...(d.permission === "rw" ? { ack_write: true as const } : {}),
    };
    emit("submit", body, `${fPath.value.split("/").pop()} paylaşımı hazır.`);
    return;
  }
  const s = props.share as Paylasim;
  const body: ShareSave = { id: s.id };
  if (fPath.value !== s.path) body.path = fPath.value;
  if (user !== s.username) body.username = user;
  if (fPass.value) body.password = fPass.value;
  emit("submit", body, `${s.name} paylaşımı güncellendi.`);
}

function onRwChange(): void {
  if (draft.value.permission !== "rw") draft.value.ack = false;
}
</script>

<template>
  <Modal :open="open" variant="sheet" :title="title" :description="description" @close="emit('close')">
    <form :id="formId" class="form-stack share-form" novalidate data-testid="share-form" @submit.prevent="submit">
      <Field v-slot="{ id, describedby, invalid }" label="Klasör" :hint="creating ? 'Kullanıcı alanındaki bir klasör; alt klasörleri de paylaşılır.' : 'Klasörü değiştirmek hesabı ve erişimi korur.'" :error="show(pathError)">
        <ShareFolderPicker
          :id="id"
          :model-value="fPath"
          :describedby="describedby"
          :invalid="invalid"
          :disabled="sending"
          :root="root"
          :shared="items.filter((s) => s.id !== share?.id).map((s) => s.path)"
          @update:model-value="pick"
        />
      </Field>
      <div v-if="existing" class="notice" role="note" data-testid="share-exists">
        <Icon name="info" class="notice-icon" />
        <div class="share-exists">
          <span>Bu klasör zaten paylaşılıyor; hesabı ve erişimi onun kartında.</span>
          <button type="button" class="btn btn-secondary btn-sm fit" data-testid="share-exists-edit" @click="emit('edit', existing.id)">Paylaşımı düzenle</button>
        </div>
      </div>

      <Field v-slot="{ id, describedby, invalid }" label="Kullanıcı adı" hint="3–32 karakter: harf, rakam, . _ -; harf ya da rakamla başlar. Paylaşımlar arasında tekrarlanmaz." :error="show(userError)">
        <input
          :id="id"
          v-model="fUser"
          class="input"
          type="text"
          maxlength="32"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          placeholder="ör. aile-medya"
          :disabled="sending"
          :aria-describedby="describedby"
          :aria-invalid="invalid || undefined"
          data-alan="kullanici"
        />
      </Field>

      <Field
        v-slot="{ id, describedby, invalid }"
        :label="creating ? 'Parola' : 'Yeni parola'"
        :optional="!creating"
        :hint="creating ? 'En az 8 karakter; : olamaz.' : 'Boş bırakırsanız kayıtlı parola korunur.'"
        :error="show(passError)"
      >
        <div class="share-pass">
          <input
            :id="id"
            v-model="fPass"
            class="input mono"
            :type="showPass ? 'text' : 'password'"
            maxlength="256"
            autocomplete="new-password"
            autocapitalize="off"
            spellcheck="false"
            :placeholder="creating ? 'En az 8 karakter' : 'Boş bırakın: mevcut parola korunur'"
            :disabled="sending"
            :aria-describedby="describedby"
            :aria-invalid="invalid || undefined"
            data-alan="parola"
          />
          <button
            type="button"
            class="icon-btn"
            :aria-pressed="showPass"
            :aria-label="showPass ? 'Parolayı gizle' : 'Parolayı göster'"
            :title="showPass ? 'Parolayı gizle' : 'Parolayı göster'"
            :aria-controls="id"
            data-testid="share-pass-show"
            @click="showPass = !showPass"
          >
            <Icon :name="showPass ? 'eyeOff' : 'eye'" :size="18" />
          </button>
          <CopyButton :text="fPass" label="Parola" :disabled="!fPass" />
        </div>
      </Field>
      <div class="share-pass-tools">
        <button type="button" class="btn btn-secondary btn-sm fit" :disabled="sending" data-testid="share-pass-generate" @click="generate"><Icon name="key" :size="16" />Parola üret</button>
        <p class="meter-note">Parolayı kaydetmeden önce not edin; daha sonra gösterilmez. Tarayıcıya kaydedilmez.</p>
        <p v-if="generated" class="sr-only" role="status">40 karakterlik parola üretildi ve gösteriliyor.</p>
      </div>

      <template v-if="creating">
        <fieldset class="share-draft" data-testid="share-draft">
          <legend class="form-section-title">WebDAV</legend>
          <Switch v-model="draft.enabled" label="Paylaşım açık" :disabled="sending" data-testid="draft-switch" />
          <div class="share-conn-controls">
            <Field v-slot="{ id }" label="İzin">
              <select :id="id" v-model="draft.permission" class="input" :disabled="sending" data-alan="izin" @change="onRwChange">
                <option v-for="p in PERMISSIONS" :key="p.id" :value="p.id">{{ p.text }}</option>
              </select>
            </Field>
            <Field v-slot="{ id }" label="Süre">
              <select :id="id" v-model.number="draft.days" class="input" :disabled="sending" data-alan="sure">
                <option v-for="d in DURATIONS" :key="d.days" :value="d.days">{{ d.text }}</option>
              </select>
            </Field>
          </div>
          <label v-if="draft.permission === 'rw'" class="check-option" data-onay="yazma">
            <input v-model="draft.ack" type="checkbox" :disabled="sending" :aria-invalid="Boolean(show(ackError)) || undefined" />
            <span>Yazma; yükleme, üzerine yazma, taşıma ve kalıcı silmeyi kapsar. WebDAV ile silinenler Çöp'e gitmez. Onaylıyorum.</span>
          </label>
          <p v-if="show(ackError)" class="field-error">{{ ackError }}</p>
        </fieldset>
        <p class="meter-note">Kapalı bir paylaşımın hesabı saklanır. {{ limitsText(view?.limits ?? {}) }}</p>
      </template>
      <p v-else class="meter-note">Erişim (açık ya da kapalı, izin, süre) paylaşımın kartında değişir.</p>

      <p class="notice" role="note"><Icon name="refresh" class="notice-icon" /><span>Kaydetmek WebDAV hizmetini yeniler ve sürmekte olan aktarımları keser. Kapalı ya da süresi dolmuş bir paylaşım kendiliğinden açılmaz.</span></p>
      <p v-if="error" class="form-error" role="alert" data-testid="share-form-error">{{ error }}</p>

      <div v-if="share" class="danger-zone">
        <p class="meter-note">Kaldırmak paylaşımı ve hesabı iptal eder; klasör ve dosyalar silinmez.</p>
        <button type="button" class="btn btn-danger-quiet btn-sm fit" :disabled="sending" data-testid="share-form-remove" @click="emit('remove', share)">
          <Icon name="trash" :size="16" />Paylaşımı kaldır…
        </button>
      </div>
    </form>
    <template #actions>
      <button type="button" class="btn btn-secondary" :disabled="sending" @click="emit('close')">Vazgeç</button>
      <button type="submit" :form="formId" class="btn btn-primary" :disabled="sending || !changed" data-testid="share-form-go">
        <Icon name="share" :size="18" />{{ sending ? "Kaydediliyor…" : creating ? "Paylaşımı oluştur" : "Kaydet" }}
      </button>
    </template>
  </Modal>
</template>

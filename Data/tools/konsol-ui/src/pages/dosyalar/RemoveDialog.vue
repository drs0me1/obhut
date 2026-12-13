<!-- Removing items (phase 4b): they go to the trash (POST /api/trash {path, names}) and come back from Çöp
     kutusu, so a plain confirmation is enough. -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Icon } from "../../components/icons";
import Modal from "../../components/ui/Modal.vue";
import { trashItems, type Entry } from "../../api/dosyalar";
import { bytes, errorText } from "../../format";
import { fullPath, joinPath } from "./files";

const props = defineProps<{ open: boolean; root: string; folder: string; items: Entry[] }>();
const emit = defineEmits<{ close: []; done: [message: string] }>();

const error = ref("");
const sending = ref(false);

const one = computed(() => (props.items.length === 1 ? props.items[0] : null));
const label = computed(() => (one.value ? `“${one.value.name}”` : `${props.items.length} öge`));
const size = computed(() => props.items.reduce((sum, i) => sum + (i.size ?? 0), 0));
const title = computed(() => `${label.value} çöpe taşınsın mı?`);
const where = computed(() => fullPath(props.root, one.value ? joinPath(props.folder, one.value.name) : props.folder));

watch(
  () => props.open,
  (open) => {
    if (!open) return;
    error.value = "";
    sending.value = false;
  },
);

async function submit(): Promise<void> {
  if (sending.value) return;
  sending.value = true;
  error.value = "";
  const names = props.items.map((i) => i.name);
  try {
    await trashItems(props.folder, names);
    emit("done", `${label.value} çöpe taşındı.`);
  } catch (err) {
    error.value = errorText(err);
  } finally {
    sending.value = false;
  }
}
</script>

<template>
  <Modal :open="open" :title="title" :description="where" @close="emit('close')">
    <ul class="modal-list">
      <li><Icon name="restore" :size="18" /><span>Çöp kutusundan geri yüklenebilir; disk alanı çöp boşaltılınca açılır.</span></li>
      <li v-if="size"><Icon name="file" :size="18" /><span>{{ bytes(size) }}</span></li>
    </ul>
    <p v-if="error" class="form-error" role="alert" data-testid="remove-error">{{ error }}</p>
    <template #actions>
      <button type="button" class="btn btn-secondary" :disabled="sending" @click="emit('close')">Vazgeç</button>
      <button type="button" class="btn btn-danger" :disabled="sending" data-testid="remove-go" @click="submit">
        {{ sending ? "Gönderiliyor…" : "Çöpe taşı" }}
      </button>
    </template>
  </Modal>
</template>

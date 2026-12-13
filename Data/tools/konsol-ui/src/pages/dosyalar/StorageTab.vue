<!-- Dosyalar → Depolama (phase 4b, DD-267): the disk the user area is on (GET /api/state: size, free, what the
     user area itself holds without the trash, whether it is its own mount, the trash in short) and the user area's
     top folders (GET /api/list) with their size, item count and the folder shares that use them (GET
     /api/konsol/depolama). Each share links to Paylaşımlar; each folder opens in Sunucu klasörleri. -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import { Icon } from "../../components/icons";
import Card from "../../components/ui/Card.vue";
import EmptyState from "../../components/ui/EmptyState.vue";
import UsageBar from "../../components/ui/UsageBar.vue";
import { readListing, readState, readStorage, type FilesState, type Listing } from "../../api/dosyalar";
import type { Depolama } from "../../api/sema";
import { filesRoute } from "../../sections";
import { UNKNOWN, bytes, errorText, percent } from "../../format";
import { countText, sizeText, sortEntries } from "./files";

const state = ref<FilesState | null>(null);
const listing = ref<Listing | null>(null);
const storage = ref<Depolama | null>(null);
const errors = ref<{ state: string; list: string; storage: string }>({ state: "", list: "", storage: "" });
const loading = ref(false);

async function load(): Promise<void> {
  loading.value = true;
  const take = async <T,>(read: () => Promise<T>, key: keyof typeof errors.value): Promise<T | null> => {
    try {
      const value = await read();
      errors.value[key] = "";
      return value;
    } catch (err) {
      errors.value[key] = errorText(err);
      return null;
    }
  };
  const [s, l, d] = await Promise.all([take(() => readState(), "state"), take(() => readListing(""), "list"), take(() => readStorage(), "storage")]);
  if (s) state.value = s;
  if (l) listing.value = l;
  if (d) storage.value = d;
  loading.value = false;
}
onMounted(() => void load());

const root = computed(() => state.value?.root ?? storage.value?.kok ?? "/srv");
const disk = computed(() => state.value?.disk ?? null);
const filled = computed(() => {
  const d = disk.value;
  return d && d.total !== null && d.free !== null && d.total > 0 ? d.total - d.free : null;
});
const filledPct = computed(() => (filled.value !== null && disk.value?.total ? (100 * filled.value) / disk.value.total : null));

interface Use {
  key: string;
  name: string;
  detail: string;
  to: string;
}

const SHARE_ID = /^\/s\/([^/]+)\/$/;

/** A path of the depolama read relative to the user area; null when outside it (a share is never the whole area). */
function relOf(yol: string): string | null {
  const kok = storage.value?.kok ?? root.value;
  return yol.startsWith(kok + "/") ? yol.slice(kok.length + 1) : null;
}

const users = computed(() => {
  const out: { rel: string; use: Use }[] = [];
  for (const [i, u] of (storage.value?.kullananlar ?? []).entries()) {
    const rel = relOf(u.yol);
    if (rel === null) continue;
    const id = SHARE_ID.exec(u.hedef)?.[1];
    out.push({ rel, use: { key: `p${i}`, name: u.ad, detail: `klasör paylaşımı · ${rel} · ${u.yazilabilir ? "okuma-yazma" : "salt okunur"}`,
      to: filesRoute("paylasimlar", id ? { paylasim: id } : {}) } });
  }
  return out;
});

const folders = computed(() => {
  const dirs = sortEntries((listing.value?.entries ?? []).filter((e) => e.type === "dir"));
  return dirs.map((d) => ({ d, uses: users.value.filter((u) => u.rel === d.name || u.rel.startsWith(d.name + "/")).map((u) => u.use) }));
});
const files = computed(() => (listing.value?.entries ?? []).filter((e) => e.type !== "dir").length);
const elsewhere = computed(() => {
  const names = new Set(folders.value.map((f) => f.d.name));
  return listing.value ? users.value.filter((u) => !names.has(u.rel.split("/")[0] ?? "")) : [];
});
</script>

<template>
  <div class="files-tab files-storage" data-testid="depolama">
    <Card title="Disk" data-testid="disk">
      <template #actions>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" data-testid="storage-refresh" @click="load"><Icon name="refresh" :size="16" />Yenile</button>
      </template>
      <p v-if="errors.state" class="form-error" role="alert" data-testid="state-error">{{ errors.state }}</p>
      <template v-if="disk">
        <div class="meter-row">
          <div class="meter-line"><span>Dolu</span><strong data-testid="disk-used">{{ bytes(filled) }} / {{ bytes(disk.total) }}</strong></div>
          <UsageBar :value="filledPct" />
          <p class="meter-note" data-testid="disk-free">{{ bytes(disk.free) }} boş<template v-if="filledPct !== null"> · {{ percent(filledPct) }} dolu</template></p>
        </div>
        <dl class="facts">
          <dt>Kullanıcı alanı</dt>
          <dd data-testid="area"><span class="mono">{{ root }}</span> · {{ disk.used === null ? "boyutu hesaplanamadı (çok fazla öge)" : `${bytes(disk.used)} (çöp hariç)` }}</dd>
          <dt>Bağlama</dt>
          <dd data-testid="mount">{{ disk.mount ? "Kendi diskinde (ayrı bir bağlama noktası)" : "Sistem diskinde; boş alan sistemle ortak" }}</dd>
          <dt>Çöp kutusu</dt>
          <dd data-testid="trash-card">
            <span data-testid="trash-count">{{ state?.trash ? `${state.trash.count} öge · ${bytes(state.trash.size)}` : UNKNOWN }}</span>
            · <RouterLink :to="filesRoute('cop')" data-testid="trash-link">Çöp kutusunu aç</RouterLink>
          </dd>
        </dl>
        <p class="meter-note">Silinenler geri yüklenene ya da kalıcı silinene kadar disk alanı kaplar.</p>
      </template>
      <p v-else-if="loading" class="meter-note" role="status">Okunuyor…</p>
    </Card>

    <section class="card files-folders" aria-labelledby="klasorler-baslik" data-testid="folders">
      <h2 id="klasorler-baslik" class="card-title">Klasörler ve kullananlar</h2>
      <p class="meter-note">
        <span class="mono">{{ root }}</span> altındaki klasörler, boyutları ve onları kullanan paylaşımlar.
      </p>
      <p v-if="errors.list" class="form-error" role="alert" data-testid="list-error">{{ errors.list }}</p>
      <p v-if="errors.storage" class="notice notice-warning" role="alert" data-testid="storage-error">
        <Icon name="alert" class="notice-icon" /><span>Kullananlar okunamadı: {{ errors.storage }}</span>
      </p>
      <p v-for="(h, i) in storage?.hatalar ?? []" :key="i" class="notice notice-warning" data-testid="storage-warning"><Icon name="alert" class="notice-icon" /><span>{{ h }}</span></p>
      <div v-if="folders.length" class="table-wrap">
        <table class="data-table files-folders-table">
          <thead>
            <tr><th scope="col">Klasör</th><th scope="col">Boyut</th><th scope="col">İçerik</th><th scope="col">Kullanan</th></tr>
          </thead>
          <tbody>
            <tr v-for="f in folders" :key="f.d.name" :data-klasor="f.d.name">
              <th scope="row" class="col-main">
                <RouterLink :to="filesRoute('srv', { yol: f.d.name })" class="files-folder-link"><Icon name="folder" :size="18" /><strong class="wrap">{{ f.d.name }}</strong></RouterLink>
              </th>
              <td data-label="Boyut" class="nowrap">{{ sizeText(f.d) }}</td>
              <td data-label="İçerik" class="nowrap">{{ countText(f.d.count) }}</td>
              <td data-label="Kullanan" class="files-uses-cell">
                <ul v-if="f.uses.length" class="files-uses">
                  <li v-for="u in f.uses" :key="u.key" data-kullanan="paylasim">
                    <RouterLink :to="u.to" class="files-use-name">{{ u.name }}</RouterLink>
                    <span class="cell-note">{{ u.detail }}</span>
                  </li>
                </ul>
                <span v-else-if="errors.storage" class="muted">okunamadı</span>
                <span v-else class="muted">kullanan yok</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <EmptyState v-else-if="listing" title="Kullanıcı alanında klasör yok" text="Sunucu klasörlerinden yeni bir klasör oluşturabilirsiniz." icon="folder">
        <RouterLink :to="filesRoute('srv')" class="btn btn-secondary">Sunucu klasörlerini aç</RouterLink>
      </EmptyState>
      <p v-if="files" class="meter-note" data-testid="root-files">Kökte ayrıca {{ files }} dosya var; <RouterLink :to="filesRoute('srv')">Sunucu klasörlerinde</RouterLink> görünür.</p>
      <div v-if="elsewhere.length" class="files-elsewhere" data-testid="elsewhere">
        <p class="meter-note">Listede olmayan klasörleri kullananlar:</p>
        <ul class="files-uses">
          <li v-for="u in elsewhere" :key="u.use.key" data-kullanan="paylasim">
            <RouterLink :to="u.use.to" class="files-use-name">{{ u.use.name }}</RouterLink>
            <span class="cell-note">{{ u.use.detail }}</span>
          </li>
        </ul>
      </div>
    </section>
  </div>
</template>

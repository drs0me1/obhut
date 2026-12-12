<!-- Dosyalar (DD-258, phase 4b, DD-267): a lean view of the server folders (/srv), the trash, folder shares and the
     user area's storage. Tabs in the address (?sekme=); a folder browser's own values (yol=, ara=, dosya=) belong
     to its tab and are left behind when another tab is chosen, unless the same change set them (a link into a
     folder). -->
<script setup lang="ts">
import { onBeforeRouteUpdate } from "vue-router";
import Tabs from "../components/ui/Tabs.vue";
import StorageTab from "./dosyalar/StorageTab.vue";
import FolderTab from "./dosyalar/FolderTab.vue";
import TrashTab from "./dosyalar/TrashTab.vue";
import SharesTab from "./dosyalar/SharesTab.vue";
import { FILES_TABS } from "../sections";

const TABS = FILES_TABS.map((t) => ({ id: t.id, label: t.label }));

// Choosing another tab drops the browser's values the change did not set itself, before the new tab opens.
const BROWSER_KEYS = ["yol", "ara", "dosya"] as const;
onBeforeRouteUpdate((to, from) => {
  if (to.path !== from.path || to.query.sekme === from.query.sekme) return true;
  const stale = BROWSER_KEYS.filter((k) => to.query[k] !== undefined && to.query[k] === from.query[k]);
  if (!stale.length) return true;
  const query = { ...to.query };
  for (const k of stale) delete query[k];
  return { path: to.path, query, hash: to.hash };
});
</script>

<template>
  <div class="page-body files-page">
    <Tabs :tabs="TABS" label="Dosyalar bölümleri" param="sekme">
      <template #default="{ active }">
        <FolderTab v-if="active === 'srv'" />
        <TrashTab v-else-if="active === 'cop'" />
        <SharesTab v-else-if="active === 'paylasimlar'" />
        <StorageTab v-else-if="active === 'depolama'" />
      </template>
    </Tabs>
  </div>
</template>

<!-- Servisler (DD-302): the server's two services, in tabs in the address (?sekme=): İndirme (qBittorrent) and Git
     (Gitea). Each tab is the page the service had as its own section. -->
<script setup lang="ts">
import Tabs from "../components/ui/Tabs.vue";
import IndirmePage from "./IndirmePage.vue";
import GitPage from "./GitPage.vue";
import { SERVISLER_TABS } from "../sections";

const TABS = SERVISLER_TABS.map((t) => ({ id: t.id, label: t.label }));
</script>

<template>
  <div class="page-body">
    <Tabs :tabs="TABS" label="Servisler bölümleri" param="sekme">
      <template #default="{ active }">
        <IndirmePage v-if="active === 'indirme'" />
        <GitPage v-else-if="active === 'git'" />
      </template>
    </Tabs>
  </div>
</template>

<!-- Sistem (DD-258; A7): Obhut's own care, in tabs in the address (?sekme=): Sağlık (every check, "Denetle ve onar"
     with its last report and the Onarım kaydı), Güncellemeler (Obhut's version), Sunucu (the facts and the
     reboot) and Yedek (DD-306: take a backup, download it). The theme is the top bar's and the palette's. -->
<script setup lang="ts">
import Tabs from "../components/ui/Tabs.vue";
import HealthTab from "./sistem/HealthTab.vue";
import UpdatesTab from "./sistem/UpdatesTab.vue";
import ServerTab from "./sistem/ServerTab.vue";
import BackupTab from "./sistem/BackupTab.vue";
import { SYSTEM_TABS } from "../sections";

const TABS = SYSTEM_TABS.map((t) => ({ id: t.id, label: t.label }));
</script>

<template>
  <div class="page-body system-page">
    <Tabs :tabs="TABS" label="Sistem bölümleri" param="sekme">
      <template #default="{ active }">
        <HealthTab v-if="active === 'saglik'" />
        <UpdatesTab v-else-if="active === 'guncellemeler'" />
        <ServerTab v-else-if="active === 'sunucu'" />
        <BackupTab v-else-if="active === 'yedek'" />
      </template>
    </Tabs>
  </div>
</template>

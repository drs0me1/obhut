<!-- Bağlantı (DD-298): how devices reach the server, in tabs in the address (?sekme=): Tailscale (the node's state
     and its names), WireGuard (networks and devices), Yerel adlar (the server's DNS), Genel ad (the internet name
     agents and WireGuard devices dial, DD-305) and Tüneller (the tunnel hub's machines and tunnels, DD-299). -->
<script setup lang="ts">
import Tabs from "../components/ui/Tabs.vue";
import TailscaleTab from "./baglanti/TailscaleTab.vue";
import WireGuardPage from "./WireGuardPage.vue";
import NamesTab from "./baglanti/NamesTab.vue";
import TunnelsTab from "./baglanti/TunnelsTab.vue";
import PublicNameTab from "./baglanti/PublicNameTab.vue";
import { BAGLANTI_TABS } from "../sections";

const TABS = BAGLANTI_TABS.map((t) => ({ id: t.id, label: t.label }));
</script>

<template>
  <div class="page-body">
    <Tabs :tabs="TABS" label="Bağlantı bölümleri" param="sekme">
      <template #default="{ active }">
        <TailscaleTab v-if="active === 'tailscale'" />
        <WireGuardPage v-else-if="active === 'wireguard'" />
        <NamesTab v-else-if="active === 'adlar'" />
        <PublicNameTab v-else-if="active === 'genel-ad'" />
        <TunnelsTab v-else-if="active === 'tuneller'" />
      </template>
    </Tabs>
  </div>
</template>

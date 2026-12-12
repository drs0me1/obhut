<!-- The phone's bottom bar (DD-258): the five sections (DD-298). Genel shows what the sidebar's cards show on a wide
     screen (the resources, the server's facts and the version). -->
<script setup lang="ts">
import { RouterLink, useRoute } from "vue-router";
import { Icon } from "./icons";
import { SECTIONS, type SectionId } from "../sections";

const route = useRoute();
const current = (id: SectionId) => (route.name === id ? "page" : undefined);
</script>

<template>
  <nav class="bottom-bar" aria-label="Alt menü">
    <RouterLink v-for="s in SECTIONS" :key="s.id" :to="'/' + s.id" class="bb-item" :data-nav="s.id" :aria-current="current(s.id)">
      <Icon :name="s.icon" :size="22" />
      <span>{{ s.short }}</span>
    </RouterLink>
  </nav>
</template>

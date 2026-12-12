<!-- A figure tile (DD-303): a label, the value in large type, a note under it and, for a share, a usage bar. The
     value is already written out; the bar is decorative. -->
<script setup lang="ts">
import UsageBar from "./UsageBar.vue";

defineProps<{ label: string; value: string; note?: string; bar?: number | null; valueId?: string }>();
</script>

<template>
  <div class="metric">
    <span class="metric-label">{{ label }}</span>
    <strong class="metric-value" :data-testid="valueId">{{ value }}</strong>
    <span v-if="note" class="metric-note">{{ note }}</span>
    <UsageBar v-if="bar !== undefined" :value="bar" />
  </div>
</template>

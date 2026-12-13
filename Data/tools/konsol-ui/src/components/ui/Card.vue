<!-- The card (DD-258 goal 5): a calm surface with an optional heading and actions beside it. With a title
     the card is a labelled region; without one it is a plain container. -->
<script setup lang="ts">
import { useId } from "vue";

defineProps<{ title?: string }>();
const titleId = useId();
</script>

<template>
  <section class="card" :aria-labelledby="title ? titleId : undefined">
    <div v-if="title || $slots.actions" class="card-head">
      <h2 v-if="title" :id="titleId" class="card-title">{{ title }}</h2>
      <div v-if="$slots.actions" class="card-actions"><slot name="actions" /></div>
    </div>
    <slot />
  </section>
</template>

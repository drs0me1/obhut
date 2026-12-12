<!-- The "⋯" menu (DD-303): a page's less frequent actions (a service's restart and stop) behind one button. The
     button says what it holds (aria-haspopup, aria-expanded); the menu opens under it, ↑/↓ and Home/End move
     between its items, Escape and Tab close it, and so do a click outside and a chosen item. After an item the
     focus returns to the button, so a page's own focus rules start from there. The items are the slot's buttons
     (role="menuitem", tabindex="-1": reached with the arrows, not Tab); an item that waits stays focusable with
     aria-disabled. -->
<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useId, watch } from "vue";
import { Icon } from "../icons";

withDefaults(defineProps<{ label?: string; busy?: boolean }>(), { label: "Diğer eylemler", busy: false });

const open = ref(false);
const root = ref<HTMLElement | null>(null);
const button = ref<HTMLButtonElement | null>(null);
const menu = ref<HTMLElement | null>(null);
const menuId = useId();

const items = () => Array.from(menu.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? []);

function close(focusButton: boolean): void {
  if (!open.value) return;
  open.value = false;
  if (focusButton) button.value?.focus();
}

async function toggle(first: "first" | "last" | null = null): Promise<void> {
  if (open.value) return close(true);
  open.value = true;
  await nextTick();
  const list = items();
  (first === "last" ? list[list.length - 1] : list[0])?.focus();
}

function onButtonKey(event: KeyboardEvent): void {
  if (event.key === "ArrowDown" || event.key === "ArrowUp") {
    event.preventDefault();
    if (!open.value) void toggle(event.key === "ArrowUp" ? "last" : "first");
  }
}

function onMenuKey(event: KeyboardEvent): void {
  const list = items();
  const at = list.indexOf(document.activeElement as HTMLElement);
  const to =
    event.key === "ArrowDown" ? (at + 1) % list.length
    : event.key === "ArrowUp" ? (at - 1 + list.length) % list.length
    : event.key === "Home" ? 0
    : event.key === "End" ? list.length - 1
    : -1;
  if (to >= 0) {
    event.preventDefault();
    list[to]?.focus();
  } else if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    close(true);
  } else if (event.key === "Tab") {
    // The items are out of the tab order: Tab goes on from the menu's button.
    close(true);
  }
}

// A chosen item closes the menu after its own handler has run.
function onMenuClick(event: MouseEvent): void {
  if ((event.target as HTMLElement).closest('[role="menuitem"]')) close(true);
}

function onOutside(event: PointerEvent): void {
  if (root.value && !root.value.contains(event.target as Node)) close(false);
}
watch(open, (now) => {
  if (now) document.addEventListener("pointerdown", onOutside, true);
  else document.removeEventListener("pointerdown", onOutside, true);
});
onBeforeUnmount(() => document.removeEventListener("pointerdown", onOutside, true));
</script>

<template>
  <div ref="root" class="more">
    <button
      ref="button"
      type="button"
      class="icon-btn"
      :aria-label="label"
      aria-haspopup="menu"
      :aria-expanded="open"
      :aria-controls="open ? menuId : undefined"
      :aria-busy="busy || undefined"
      data-testid="more"
      @click="toggle()"
      @keydown="onButtonKey"
    >
      <Icon name="more" :size="18" />
    </button>
    <div v-if="open" :id="menuId" ref="menu" class="more-menu" role="menu" :aria-label="label" @keydown="onMenuKey" @click="onMenuClick">
      <slot />
    </div>
  </div>
</template>

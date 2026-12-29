<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from "vue";
import { ChevronLeft } from "lucide-vue-next";

withDefaults(
  defineProps<{
    label: string;
    ariaLabel: string;
    initials?: string;
    avatarUrl?: string;
    emoji?: string;
    panelId: string;
    direction?: "up" | "down";
  }>(),
  {
    direction: "up",
  },
);

const open = ref(false);
const root = ref<HTMLElement | null>(null);
const trigger = ref<HTMLButtonElement | null>(null);
const panel = ref<HTMLElement | null>(null);

function close(restoreFocus = false) {
  if (!open.value) return;
  open.value = false;
  if (restoreFocus) trigger.value?.focus({ preventScroll: true });
}

async function toggle() {
  if (open.value) {
    close(true);
    return;
  }
  open.value = true;
  await nextTick();
  if (open.value) {
    panel.value
      ?.querySelector<HTMLButtonElement>("button:not(:disabled)")
      ?.focus({ preventScroll: true });
  }
}

function closeOnEscape(event: KeyboardEvent) {
  if (!open.value) return;
  event.preventDefault();
  event.stopPropagation();
  close(true);
}

function focusOutside(event: FocusEvent) {
  if (
    event.relatedTarget instanceof Node &&
    !root.value?.contains(event.relatedTarget)
  ) {
    close();
  }
}

function pointerOutside(event: Event) {
  if (event.target instanceof Node && !root.value?.contains(event.target)) {
    close();
  }
}

onMounted(() => {
  document.addEventListener("pointerdown", pointerOutside, true);
});
onUnmounted(() => {
  document.removeEventListener("pointerdown", pointerOutside, true);
});

defineExpose({ close });
</script>

<template>
  <div
    ref="root"
    class="sidebar-menu"
    @focusout="focusOutside"
    @keydown.esc="closeOnEscape"
  >
    <Transition name="sheet-fade">
      <div
        v-if="open"
        class="sheet-backdrop"
        aria-hidden="true"
        @click="close(true)"
      />
    </Transition>
    <Transition name="popover">
      <div
        v-if="open"
        ref="panel"
        :id="panelId"
        class="sidebar-menu-panel"
        :class="direction"
        role="group"
        :aria-label="ariaLabel"
      >
        <div class="sheet-chrome" aria-hidden="true">
          <span class="sheet-handle" />
          <strong class="sheet-title">{{ ariaLabel }}</strong>
        </div>
        <slot :close="() => close(true)" />
      </div>
    </Transition>
    <button
      ref="trigger"
      type="button"
      class="nav-pill sub menu-trigger"
      :aria-label="ariaLabel"
      :aria-expanded="open"
      :aria-controls="panelId"
      :title="label"
      @click="toggle"
    >
      <span v-if="emoji" class="menu-emoji" aria-hidden="true">{{ emoji }}</span>
      <img
        v-else-if="avatarUrl"
        :src="avatarUrl"
        alt=""
        class="menu-avatar-img"
      />
      <span v-else-if="initials" class="menu-avatar" aria-hidden="true">{{
        initials
      }}</span>
      <span v-else class="menu-icon" aria-hidden="true">
        <slot name="icon" />
      </span>
      <span class="nav-pill-label">{{ label }}</span>
      <ChevronLeft
        :size="16"
        class="menu-chevron"
        :class="{ open, down: direction === 'down' }"
        aria-hidden="true"
      />
    </button>
  </div>
</template>

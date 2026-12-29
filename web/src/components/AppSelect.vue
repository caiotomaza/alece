<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { Check, ChevronLeft } from "lucide-vue-next";

export type SelectOption = {
  value: string | number | boolean;
  label: string;
  disabled?: boolean;
};

const props = withDefaults(
  defineProps<{
    modelValue?: string | number | boolean;
    options: SelectOption[];
    placeholder?: string;
    disabled?: boolean;
    ariaLabel?: string;
    variant?: "default" | "bar";
    searchable?: boolean;
    searchPlaceholder?: string;
  }>(),
  {
    placeholder: "Selecione…",
    disabled: false,
    variant: "default",
    searchable: false,
    searchPlaceholder: "Pesquisar…",
  },
);

const emit = defineEmits<{
  "update:modelValue": [value: any];
  change: [value: any];
}>();

const open = ref(false);
const direction = ref<"down" | "up">("down");
const activeIndex = ref(-1);
const root = ref<HTMLElement | null>(null);
const trigger = ref<HTMLButtonElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const searchInput = ref<HTMLInputElement | null>(null);
const searchQuery = ref("");
const panelStyle = ref<Record<string, string>>({});

function normSearch(s: string): string {
  return String(s || "")
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .trim();
}

const filteredOptions = computed(() => {
  if (!props.searchable) return props.options;
  const q = normSearch(searchQuery.value);
  if (!q) return props.options;
  const starts: SelectOption[] = [];
  const contains: SelectOption[] = [];
  for (const opt of props.options) {
    const lbl = normSearch(opt.label);
    if (lbl.startsWith(q)) starts.push(opt);
    else if (lbl.includes(q)) contains.push(opt);
  }
  return [...starts, ...contains];
});

const selected = computed(() =>
  props.options.find((o) => o.value === props.modelValue),
);

const displayLabel = computed(
  () => selected.value?.label ?? props.placeholder,
);

function updatePosition() {
  const el = trigger.value;
  if (!el) return;
  if (typeof window !== "undefined" && window.innerWidth < 768) {
    direction.value = "up";
    panelStyle.value = {};
    return;
  }
  const rect = el.getBoundingClientRect();
  const margin = 8;
  const maxPanelHeight = Math.min(460, window.innerHeight * 0.7);
  const spaceBelow = window.innerHeight - rect.bottom - margin;
  const spaceAbove = rect.top - margin;
  const openUp = spaceBelow < Math.min(180, maxPanelHeight) && spaceAbove > spaceBelow;
  direction.value = openUp ? "up" : "down";

  const width = Math.max(rect.width, 160);
  let left = rect.left;
  if (left + width > window.innerWidth - margin) {
    left = Math.max(margin, window.innerWidth - width - margin);
  }

  if (openUp) {
    panelStyle.value = {
      left: `${left}px`,
      width: `${width}px`,
      bottom: `${window.innerHeight - rect.top + 6}px`,
      maxHeight: `${Math.max(120, Math.min(maxPanelHeight, spaceAbove - 8))}px`,
    };
  } else {
    panelStyle.value = {
      left: `${left}px`,
      width: `${width}px`,
      top: `${rect.bottom + 6}px`,
      maxHeight: `${Math.max(120, Math.min(maxPanelHeight, spaceBelow - 8))}px`,
    };
  }
}

function close(restoreFocus = false) {
  if (!open.value) return;
  open.value = false;
  searchQuery.value = "";
  activeIndex.value = -1;
  if (restoreFocus) trigger.value?.focus({ preventScroll: true });
}

async function openMenu() {
  if (props.disabled || !props.options.length) return;
  searchQuery.value = "";
  updatePosition();
  open.value = true;
  const list = filteredOptions.value;
  const idx = list.findIndex(
    (o) => o.value === props.modelValue && !o.disabled,
  );
  activeIndex.value =
    idx >= 0 ? idx : list.findIndex((o) => !o.disabled);
  await nextTick();
  updatePosition();
  if (props.searchable) {
    searchInput.value?.focus({ preventScroll: true });
  } else {
    const activeBtn = panel.value?.querySelector<HTMLButtonElement>(
      `button[data-index="${activeIndex.value}"]`,
    );
    activeBtn?.scrollIntoView?.({ block: "nearest" });
  }
}

watch(searchQuery, () => {
  const list = filteredOptions.value;
  activeIndex.value = list.findIndex((o) => !o.disabled);
});

function toggle() {
  if (open.value) close(true);
  else openMenu();
}

function selectOption(opt: SelectOption) {
  if (opt.disabled) return;
  if (opt.value !== props.modelValue) {
    emit("update:modelValue", opt.value);
    emit("change", opt.value);
  }
  close(true);
}

function moveActive(step: number) {
  const list = filteredOptions.value;
  const len = list.length;
  if (!len) return;
  let next = activeIndex.value;
  for (let i = 0; i < len; i++) {
    next = (next + step + len) % len;
    if (!list[next].disabled) {
      activeIndex.value = next;
      nextTick(() => {
        panel.value
          ?.querySelector<HTMLButtonElement>(`button[data-index="${next}"]`)
          ?.scrollIntoView({ block: "nearest" });
      });
      return;
    }
  }
}

function onKeydown(event: KeyboardEvent) {
  if (props.disabled) return;
  const inSearch = event.target === searchInput.value;
  if (!open.value) {
    if (["ArrowDown", "ArrowUp", "Enter", " "].includes(event.key)) {
      event.preventDefault();
      openMenu();
    }
    return;
  }
  const list = filteredOptions.value;
  switch (event.key) {
    case "Escape":
      event.preventDefault();
      event.stopPropagation();
      close(true);
      break;
    case "ArrowDown":
      event.preventDefault();
      moveActive(1);
      break;
    case "ArrowUp":
      event.preventDefault();
      moveActive(-1);
      break;
    case "Home":
      if (!inSearch) {
        event.preventDefault();
        activeIndex.value = list.findIndex((o) => !o.disabled);
      }
      break;
    case "End":
      if (!inSearch) {
        event.preventDefault();
        for (let i = list.length - 1; i >= 0; i--) {
          if (!list[i].disabled) {
            activeIndex.value = i;
            break;
          }
        }
      }
      break;
    case "Enter":
      event.preventDefault();
      if (activeIndex.value >= 0 && list[activeIndex.value]) {
        selectOption(list[activeIndex.value]);
      }
      break;
    case " ":
      if (!inSearch) {
        event.preventDefault();
        if (activeIndex.value >= 0 && list[activeIndex.value]) {
          selectOption(list[activeIndex.value]);
        }
      }
      break;
    case "Tab":
      close(false);
      break;
  }
}

function onPointerDownOutside(event: Event) {
  if (!open.value) return;
  if (event.target instanceof Node && !root.value?.contains(event.target)) {
    close(false);
  }
}

function onWindowScrollOrResize(event: Event) {
  if (!open.value) return;
  if (event.target instanceof Node && panel.value?.contains(event.target)) {
    return;
  }
  close(false);
}

watch(
  () => props.disabled,
  (isDisabled) => {
    if (isDisabled) close(false);
  },
);

watch(open, (isOpen, _prev, onCleanup) => {
  if (!isOpen) return;
  document.addEventListener("pointerdown", onPointerDownOutside, true);
  window.addEventListener("resize", onWindowScrollOrResize, true);
  window.addEventListener("scroll", onWindowScrollOrResize, true);
  onCleanup(() => {
    document.removeEventListener("pointerdown", onPointerDownOutside, true);
    window.removeEventListener("resize", onWindowScrollOrResize, true);
    window.removeEventListener("scroll", onWindowScrollOrResize, true);
  });
});
</script>

<template>
  <div
    ref="root"
    class="app-select"
    :class="[`variant-${variant}`, { open, disabled }]"
    @keydown="onKeydown"
  >
    <button
      ref="trigger"
      type="button"
      class="app-select-trigger"
      role="combobox"
      :aria-label="ariaLabel"
      :aria-expanded="open"
      aria-haspopup="listbox"
      :disabled="disabled"
      @click="toggle"
    >
      <span class="app-select-value" :class="{ placeholder: !selected }">
        {{ displayLabel }}
      </span>
      <ChevronLeft
        :size="16"
        class="app-select-chevron"
        :class="{ open, up: direction === 'up' }"
        aria-hidden="true"
      />
    </button>
    <Transition name="sheet-fade">
      <div
        v-if="open"
        class="sheet-backdrop"
        aria-hidden="true"
        @click="close(true)"
      />
    </Transition>
    <Transition name="dropdown">
      <div
        v-if="open"
        ref="panel"
        class="app-select-panel"
        :class="direction"
        :style="panelStyle"
        role="listbox"
        :aria-label="ariaLabel"
      >
        <div class="sheet-chrome" aria-hidden="true">
          <span class="sheet-handle" />
          <strong v-if="ariaLabel" class="sheet-title">{{ ariaLabel }}</strong>
        </div>
        <div v-if="searchable" class="app-select-search-wrap">
          <input
            ref="searchInput"
            v-model="searchQuery"
            type="search"
            class="app-select-search"
            :placeholder="searchPlaceholder"
            aria-label="Pesquisar opções"
            @click.stop
          />
        </div>
        <button
          v-for="(opt, i) in filteredOptions"
          :key="String(opt.value)"
          type="button"
          role="option"
          :data-index="i"
          class="app-select-option"
          :class="{
            selected: opt.value === modelValue,
            active: i === activeIndex,
          }"
          :aria-selected="opt.value === modelValue"
          :disabled="opt.disabled"
          @mouseenter="activeIndex = i"
          @click="selectOption(opt)"
        >
          <span class="app-select-option-label">{{ opt.label }}</span>
          <Check
            v-if="opt.value === modelValue"
            :size="15"
            class="app-select-check"
            aria-hidden="true"
          />
        </button>
        <div v-if="searchable && !filteredOptions.length" class="app-select-empty">
          Nenhum item encontrado
        </div>
      </div>
    </Transition>
  </div>
</template>

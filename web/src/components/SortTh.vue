<script setup lang="ts">
import { computed } from "vue";
import { ArrowDown, ArrowUp, ArrowUpDown } from "lucide-vue-next";
import type { SortState, SortType } from "../lib/tableSort";

const props = withDefaults(
  defineProps<{
    label: string;
    column: string;
    type?: SortType;
    sort: SortState;
  }>(),
  {
    type: "text",
  },
);

const emit = defineEmits<{
  sort: [column: string, type: SortType];
}>();

const active = computed(() => props.sort.key === props.column);
const ariaSort = computed(() => {
  if (!active.value) return "none";
  return props.sort.dir === "asc" ? "ascending" : "descending";
});
</script>

<template>
  <th class="sortable-th" :aria-sort="ariaSort">
    <button
      type="button"
      class="sort-th-btn"
      :class="{ active }"
      @click="emit('sort', column, type)"
    >
      <span>{{ label }}</span>
      <ArrowDown
        v-if="active && sort.dir === 'desc'"
        :size="13"
        class="sort-th-icon"
        aria-hidden="true"
      />
      <ArrowUp
        v-else-if="active && sort.dir === 'asc'"
        :size="13"
        class="sort-th-icon"
        aria-hidden="true"
      />
      <ArrowUpDown
        v-else
        :size="12"
        class="sort-th-icon idle"
        aria-hidden="true"
      />
    </button>
  </th>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { money } from "../finance";

export interface DonutSlice {
  label: string;
  valueCents: bigint;
  color: string;
}

const props = defineProps<{
  slices: DonutSlice[];
  totalLabel: string;
  totalCents: string | null | undefined;
  canEdit?: boolean;
}>();

const emit = defineEmits<{
  editPlan: [];
}>();

const positiveSlices = computed(() =>
  props.slices.filter((s) => s.valueCents > 0n),
);

const totalPositive = computed(() =>
  positiveSlices.value.reduce((acc, s) => acc + s.valueCents, 0n),
);

const incomeTotal = computed(() => {
  if (props.totalCents == null) return 0n;
  try {
    const val = BigInt(props.totalCents);
    return val > 0n ? val : 0n;
  } catch {
    return 0n;
  }
});

const hasEnoughData = computed(
  () => incomeTotal.value > 0n || totalPositive.value > 0n,
);
const denominator = computed(() => {
  if (incomeTotal.value > 0n && totalPositive.value <= incomeTotal.value) {
    return incomeTotal.value;
  }
  return totalPositive.value;
});

const hasOverflow = computed(
  () => incomeTotal.value > 0n && totalPositive.value > incomeTotal.value,
);

const segments = computed(() => {
  if (!hasEnoughData.value || denominator.value <= 0n) return [];
  let offset = 0;
  return positiveSlices.value.map((slice) => {
    const ratio = Number(slice.valueCents) / Number(denominator.value);
    const pct = Math.max(0, ratio * 100);
    const start = offset;
    offset += pct;
    return {
      ...slice,
      start,
      pct,
      width: `${pct}%`,
      pctLabel: `${Math.round(pct)}%`,
    };
  });
});

const unallocatedCents = computed(() => {
  if (incomeTotal.value <= 0n || hasOverflow.value) return 0n;
  const rem = incomeTotal.value - totalPositive.value;
  return rem > 0n ? rem : 0n;
});
</script>

<template>
  <div v-if="hasEnoughData" class="plan-bar-layout">
    <div class="plan-bar-header">
      <span class="plan-bar-title">{{ totalLabel }} total</span>
      <strong class="plan-bar-total">{{ money(totalCents) }}</strong>
    </div>

    <p v-if="hasOverflow" class="donut-note">
      Os valores somados superam a {{ totalLabel.toLowerCase() }} ({{
        money(incomeTotal.toString())
      }}).
    </p>

    <p v-if="incomeTotal <= 0n || hasOverflow" class="donut-note">
      A legenda mostra a participação de cada categoria no total distribuído.
    </p>
    <div class="distribution">
      <div class="donut-wrap" aria-hidden="true">
        <svg
          viewBox="0 0 120 120"
          class="donut-svg"
          fill="none"
          stroke-width="12"
        >
          <circle cx="60" cy="60" r="52" stroke="var(--divider)" />
          <circle
            v-for="seg in segments"
            :key="seg.label"
            cx="60"
            cy="60"
            r="52"
            pathLength="100"
            transform="rotate(-90 60 60)"
            :stroke="seg.color"
            :stroke-dasharray="seg.pct + ' 100'"
            :stroke-dashoffset="-seg.start"
          />
        </svg>
        <span class="donut-center"
          ><b class="donut-center-value">{{
            incomeTotal > 0n
              ? Math.round(
                  (Number(totalPositive) / Number(incomeTotal)) * 100,
                ) + "%"
              : "—"
          }}</b
          ><span class="donut-center-label">{{
            incomeTotal > 0n ? "da renda" : "Sem renda"
          }}</span></span
        >
      </div>
      <ul class="plan-bar-legend">
        <li v-for="seg in segments" :key="seg.label">
          <span class="donut-dot" :style="{ background: seg.color }"></span>
          <span class="donut-legend-name">{{ seg.label }}</span>
          <span class="plan-bar-amount">{{
            money(seg.valueCents.toString())
          }}</span>
          <span class="donut-legend-pct">{{ seg.pctLabel }}</span>
        </li>
        <li v-if="unallocatedCents > 0n">
          <span class="donut-dot" style="background: var(--divider)"></span>
          <span class="donut-legend-name">Sem alocação</span>
          <span class="plan-bar-amount">{{
            money(unallocatedCents.toString())
          }}</span>
          <span class="donut-legend-pct">{{
            `${Math.round((Number(unallocatedCents) / Number(denominator)) * 100)}%`
          }}</span>
        </li>
      </ul>
    </div>
  </div>

  <div v-else class="empty-state">
    <p class="empty-state__title">Sem planejamento neste mês</p>
    <p class="empty-state__desc">
      Registre sua renda ou preencha quanto pretende destinar a cada categoria para acompanhar a distribuição aqui.
    </p>
    <button
      v-if="canEdit"
      type="button"
      class="primary empty-state__cta"
      @click="emit('editPlan')"
    >
      Definir planejamento
    </button>
  </div>
</template>

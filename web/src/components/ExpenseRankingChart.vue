<script setup lang="ts">
import { computed, ref } from "vue";
import { money } from "../finance";

export interface ExpenseRankingItem {
  key: string;
  name: string;
  categoryLabel: string;
  valueCents: bigint;
  spentCents: bigint;
  plannedCents: bigint;
}

const props = defineProps<{
  items: ExpenseRankingItem[];
}>();

const PALETTE = [
  "var(--green)",
  "#2ea89d",
  "#4c8bf5",
  "#eab354",
  "#f06868",
  "#9b7bf7",
  "#ec7bb5",
  "#68b5e8",
  "#8c96a4",
];

const hoveredKey = ref<string | null>(null);

const ranked = computed(() => {
  const positive = props.items
    .filter((item) => item.valueCents > 0n)
    .slice()
    .sort((a, b) => {
      if (b.valueCents !== a.valueCents) {
        return b.valueCents > a.valueCents ? 1 : -1;
      }
      return a.name.localeCompare(b.name, "pt-BR");
    });

  const total = positive.reduce((acc, item) => acc + item.valueCents, 0n);
  let offset = 0;

  return positive.map((item, idx) => {
    const pct = total > 0n ? (Number(item.valueCents) / Number(total)) * 100 : 0;
    const start = offset;
    offset += pct;
    const color = PALETTE[idx % PALETTE.length];
    return {
      ...item,
      rank: idx + 1,
      pct,
      pctLabel: pct >= 1 ? `${Math.round(pct)}%` : "<1%",
      start,
      color,
    };
  });
});

const totalCents = computed(() =>
  ranked.value.reduce((acc, item) => acc + item.valueCents, 0n),
);

const topItem = computed(() => ranked.value[0] || null);

const activeItem = computed(() => {
  if (!hoveredKey.value) return null;
  return ranked.value.find((item) => item.key === hoveredKey.value) || null;
});
</script>

<template>
  <div v-if="ranked.length" class="expense-ranking">
    <p v-if="topItem" class="expense-ranking-lead">
      Maior parte das despesas em <strong>{{ topItem.name }}</strong>
      {{ " " }}<span>({{ topItem.pctLabel }} · {{ money(topItem.valueCents.toString()) }})</span>
    </p>

    <div class="expense-ranking-grid">
      <div class="expense-ranking-donut-col">
        <div class="expense-donut-wrap">
          <svg
            viewBox="0 0 160 160"
            class="expense-donut-svg"
            fill="none"
            stroke-width="18"
            role="img"
            :aria-label="
              topItem
                ? `Distribuição das despesas: maior fatia em ${topItem.name} (${topItem.pctLabel})`
                : 'Distribuição das despesas'
            "
          >
            <circle cx="80" cy="80" r="62" stroke="var(--divider)" />
            <circle
              v-for="seg in ranked"
              :key="seg.key"
              cx="80"
              cy="80"
              r="62"
              pathLength="100"
              transform="rotate(-90 80 80)"
              :stroke="seg.color"
              :stroke-dasharray="seg.pct + ' 100'"
              :stroke-dashoffset="-seg.start"
              class="expense-donut-seg"
              :class="{
                'is-dimmed': hoveredKey !== null && hoveredKey !== seg.key,
              }"
              @mouseenter="hoveredKey = seg.key"
              @mouseleave="hoveredKey = null"
              @click="hoveredKey = hoveredKey === seg.key ? null : seg.key"
            />
          </svg>
          <div class="expense-donut-center">
            <template v-if="activeItem">
              <strong class="expense-donut-value">{{ activeItem.pctLabel }}</strong>
              <span class="expense-donut-label">{{ activeItem.name }}</span>
              <span class="expense-donut-sub">{{
                money(activeItem.valueCents.toString())
              }}</span>
            </template>
            <template v-else>
              <strong class="expense-donut-value">{{
                money(totalCents.toString())
              }}</strong>
              <span class="expense-donut-label">Total do mês</span>
            </template>
          </div>
        </div>
      </div>

      <div class="table-wrap expense-ranking-table-wrap">
        <table>
          <thead>
            <tr>
              <th class="col-rank" title="Posição no ranking">#</th>
              <th>Despesa</th>
              <th>Categoria</th>
              <th>Valor</th>
              <th class="col-pct">%</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in ranked"
              :key="item.key"
              :class="{ 'is-ranking-active': hoveredKey === item.key }"
              @mouseenter="hoveredKey = item.key"
              @mouseleave="hoveredKey = null"
              @click="hoveredKey = hoveredKey === item.key ? null : item.key"
            >
              <td class="col-rank" data-label="#">
                <span
                  class="ranking-dot"
                  :style="{ background: item.color }"
                  aria-hidden="true"
                ></span>
                <span>{{ item.rank }}º</span>
              </td>
              <td data-label="Despesa">{{ item.name }}</td>
              <td data-label="Categoria">{{ item.categoryLabel }}</td>
              <td data-label="Valor">
                {{ money(item.valueCents.toString()) }}
              </td>
              <td class="col-pct" data-label="%">{{ item.pctLabel }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
  <p v-else class="plan-empty">
    Nenhuma despesa com valor registrado neste mês para exibir no gráfico.
  </p>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { labels } from "../features/investments/portfolio";
import { money, prevYearMonth } from "../finance";
import { ArrowUpRight, ArrowDownRight, Minus } from "lucide-vue-next";
type Item = { Month: string; Category: string; Amount: string };
const props = defineProps<{
  items: Item[];
  month: string;
  busy: boolean;
  investment?: boolean;
}>();
defineEmits<{ select: [month: string] }>();
const viewport = ref<HTMLElement>();
function centerSelection() {
  const el = viewport.value;
  if (!el) return;
  const n = points.value.findIndex((p) => p.m === props.month);
  el.scrollLeft =
    n < 0
      ? el.scrollWidth
      : (el.scrollWidth * (n + 0.5)) / points.value.length - el.clientWidth / 2;
}
watch(
  viewport,
  (el, _prev, onCleanup) => {
    if (!el) return;
    centerSelection();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(centerSelection);
    observer.observe(el);
    onCleanup(() => observer.disconnect());
  },
  { flush: "post" },
);
watch(() => props.month, centerSelection, { flush: "post" });
const categories: Record<string, string> = props.investment
  ? labels
  : {
      Essential: "Essenciais",
      Strategic: "Estratégicas",
      Optional: "Discricionárias",
      Unexpected: "Imprevisíveis",
    };
const label = (m: string) => `${m.slice(5, 7)}/${m.slice(0, 4)}`;
const fmt = (n: bigint) => money(n.toString());
const totals = computed(() => {
  const map = new Map<string, bigint>();
  for (const item of props.items)
    map.set(item.Month, (map.get(item.Month) ?? 0n) + BigInt(item.Amount));
  return map;
});
const current = computed(() => totals.value.get(props.month));
const prior = computed(() => prevYearMonth(props.month));
const difference = computed(() => {
  const prev = totals.value.get(prior.value);
  if (prev === undefined || current.value === undefined) return;
  return current.value - prev;
});
const sums = computed(() => {
  const map = new Map<string, bigint>();
  for (const i of props.items)
    if (i.Month === props.month)
      map.set(i.Category, (map.get(i.Category) ?? 0n) + BigInt(i.Amount));
  return map;
});
const points = computed(() => {
  const entries = [...totals.value];
  const peak = Math.max(1, ...entries.map(([, v]) => Number(v)));
  return entries.map(([m, v], i) => {
    const ratio = Number(v) / peak;
    return {
      m,
      v,
      x: (100 * (i + 0.5)) / entries.length,
      y: 92 - 84 * ratio,
      color:
        props.investment || entries.length === 1
          ? "var(--green)"
          : ratio >= 0.75
            ? "#e75454"
            : ratio >= 0.35
              ? "#dda51c"
              : "#1bab78",
    };
  });
});
</script>
<template>
  <section class="trend">
    <div class="trend-head">
      <div aria-live="polite">
        <small
          ><template v-if="investment">Saldo investido</template
          ><template v-else>Total de despesas · {{ label(month) }}</template
          ></small>
        <strong v-if="current !== undefined">{{ fmt(current) }}</strong>
        <p v-else>
          Ainda não há
          {{ investment ? "aportes registrados" : "despesas registradas" }}
          em {{ label(month) }}.
        </p>
      </div>
      <span
        v-if="difference !== undefined"
        :class="[
          'delta',
          { up: investment ? difference < 0n : difference > 0n },
        ]"
      >
        <component
          :is="
            difference > 0n
              ? ArrowUpRight
              : difference < 0n
                ? ArrowDownRight
                : Minus
          "
          :size="18"
        />
        {{
          difference === 0n
            ? "Sem alteração"
            : fmt(difference < 0n ? -difference : difference) +
              (difference > 0n ? " a mais" : " a menos")
        }}
        em relação a {{ label(prior) }}
      </span>
      <small v-else-if="current !== undefined"
        >Sem dados do mês anterior para comparar.</small
      >
    </div>
    <div class="plot-scroll" ref="viewport" v-if="points.length">
      <div
        class="plot"
        :style="{ minWidth: points.length * 76 + 'px' }"
      >
        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          <defs>
            <linearGradient
              id="cost"
              gradientUnits="userSpaceOnUse"
              x1="0"
              x2="0"
              y1="92"
              y2="8"
            >
              <stop stop-color="#1bab78" />
              <stop offset=".5" stop-color="#efbd29" />
              <stop offset="1" stop-color="#e75454" />
            </linearGradient>
          </defs>
          <polyline
            fill="none"
            :stroke="investment ? 'var(--green)' : 'url(#cost)'"
            stroke-width="3"
            stroke-linejoin="round"
            vector-effect="non-scaling-stroke"
            :points="points.map((p) => p.x + ',' + p.y).join(' ')"
          />
        </svg>
        <button
          v-for="p in points"
          :key="p.m"
          :aria-pressed="p.m === month"
          :disabled="busy"
          :title="fmt(p.v)"
          :aria-label="label(p.m) + ' ' + fmt(p.v)"
          @click="$emit('select', p.m)"
        >
          <i :style="{ top: p.y + '%', background: p.color }" /><span>{{
            label(p.m)
          }}</span>
        </button>
      </div>
    </div>
    <div
      class="breakdown"
      :class="{ invest: investment }"
      v-if="current !== undefined || investment"
    >
      <div v-for="(name, key) in categories" :key="key">
        <small>{{ name }}</small
        ><b>{{ sums.has(key) ? fmt(sums.get(key)!) : "Sem dados" }}</b>
      </div>
    </div>
    <small v-if="sums.has('')"
      >O total inclui {{ fmt(sums.get("")!) }} sem categoria.</small
    >
  </section>
</template>
<style scoped>
.trend-head,
.delta,
.plot {
  display: flex;
  align-items: center;
}
.trend-head {
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
small {
  display: block;
  color: var(--muted);
  font-size: 0.84rem;
}
strong {
  display: block;
  font-size: clamp(1.5rem, 3vw, 2.1rem);
  letter-spacing: -0.04em;
}
.delta {
  gap: 5px;
  color: var(--green);
  font-weight: 550;
}
.up {
  color: var(--danger);
}
.plot-scroll {
  overflow-x: auto;
  margin: 18px 0;
}
.plot {
  position: relative;
  height: clamp(150px, 22vh, 240px);
  margin-bottom: 42px;
}
.plot svg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
.plot button {
  position: relative;
  flex: 1;
  height: 100%;
  background: none;
  color: var(--muted);
  border: 0;
  padding: 0;
  box-shadow: none;
}
.plot button + button {
  border-left: 1px dashed var(--divider);
}
.plot button:hover,
.plot button[aria-pressed="true"] {
  background: color-mix(in srgb, var(--green) 6%, transparent);
}
.plot button:focus-visible {
  outline-offset: -3px;
}
.plot span,
.plot i {
  position: absolute;
  left: 50%;
  transform: translateX(-50%);
  border-radius: 999px;
}
.plot span {
  white-space: nowrap;
  width: max-content;
  top: calc(100% + 4px);
  padding: 4px 10px;
}
.plot i {
  width: 13px;
  height: 13px;
  margin-top: -6px;
  border: 2px solid var(--panel);
}
.plot [aria-pressed="true"] span {
  color: var(--on-primary);
  background: var(--green);
}
.plot [aria-pressed="true"] i {
  outline: 2px solid var(--text);
}
.breakdown {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin: 8px 0;
}
.breakdown.invest {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
@media (max-width: 620px) {
  .breakdown.invest {
    grid-template-columns: 1fr;
  }
}
.breakdown div {
  background: var(--surface-alt);
  border-radius: var(--radius-control);
  padding: 14px;
  overflow-wrap: anywhere;
}
.breakdown b {
  display: block;
  margin-top: 5px;
  font-size: 1.05rem;
  font-variant-numeric: tabular-nums lining-nums;
}
@media (max-width: 960px) {
  .breakdown {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 420px) {
  .breakdown div {
    padding: 9px;
  }
  .breakdown small {
    font-size: 0.74rem;
  }
  .breakdown b {
    font-size: 0.9rem;
  }
}
</style>

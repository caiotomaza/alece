<script setup lang="ts">
import { ref, computed, watch } from "vue";
import { api, money, today } from "../../finance";
type Row = Record<string, any>;
const props = defineProps<{ profiles: Row[]; month: string }>();
const selected = ref<string[]>(props.profiles.map((p) => p.id)),
  rows = ref<Row[]>([]),
  message = ref("");
const totals = computed(() =>
  rows.value.reduce(
    (t, r) => ({
      balance: t.balance + BigInt(r.balance),
      income: t.income + BigInt(r.income),
      out: t.out + BigInt(r.out),
      unknown: t.unknown + r.unknown,
    }),
    { balance: 0n, income: 0n, out: 0n, unknown: 0 },
  ),
);
watch(
  [selected, () => props.month],
  async (_, __, cleanup) => {
    let active = true;
    cleanup(() => {
      active = false;
    });
    rows.value = [];
    message.value = "Carregando…";
    try {
      const result = [];
      for (const p of props.profiles.filter((p) =>
        selected.value.includes(p.id),
      )) {
        const params = { profile: p.id, month: props.month, date: today() };
        const s = await api("summary", params),
          b = await api("balances", params);
        result.push({
          name: p.name,
          balance: b.known_subtotal_cents,
          unknown: b.unknown_accounts,
          income: s.cash_income_cents,
          out: s.cash_outflow_cents,
        });
      }
      if (active) {
        rows.value = result;
        message.value = result.length ? "" : "Selecione um perfil.";
      }
    } catch {
      if (active)
        message.value = "Atualize os perfis para conferir seu acesso.";
    }
  },
  { immediate: true },
);
</script>
<template>
  <section>
    <h2>Visão combinada</h2>
    <div class="bar">
      <label v-for="p in profiles"
        ><input type="checkbox" v-model="selected" :value="p.id" />
        {{ p.name }}</label
      >
    </div>
    <p role="status">{{ message }}</p>
    <template v-if="rows.length">
      <div v-for="r in rows" class="row">
        <b>{{ r.name }}</b
        ><span>Saldo hoje {{ money(r.balance) }}</span
        ><span>Entradas {{ money(r.income) }}</span
        ><span>Saídas {{ money(r.out) }}</span>
      </div>
      <div class="row">
        <b>Total conhecido {{ money(String(totals.balance)) }}</b
        ><span
          >Fluxo de {{ month }}
          {{ money(String(totals.income - totals.out)) }}</span
        >
      </div>
      <p v-if="totals.unknown">
        {{ totals.unknown }} contas sem saldo informado.
      </p></template
    >
  </section>
</template>

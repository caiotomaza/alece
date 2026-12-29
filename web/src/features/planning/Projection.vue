<script setup lang="ts">
import { computed, reactive, ref } from "vue";
import { money, project, today } from "../../finance";
import FieldError from "../../components/FieldError.vue";
import {
  hasFieldErrors,
  parseMoneyInput,
  validateRequiredText,
  type FieldErrors,
} from "../../lib/validation";

const props = defineProps<{ data: Record<string, any> }>();
const lines = ref<{ name: string; amount: string }[]>([]);
const name = ref(""),
  amount = ref(""),
  first = ref<HTMLInputElement>();
const fieldErrors = reactive<FieldErrors>({});

const total = computed(() =>
  project(
    props.data.balances.known_subtotal_cents,
    props.data.summary.direct_outstanding_cents,
    props.data.summary.card_invoice_remaining_cents,
  ),
);
const simulated = computed(() =>
  lines.value.reduce((n, l) => n - BigInt(l.amount), total.value),
);
function add() {
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
  const nameErr = validateRequiredText(name.value, "o nome da simulação", { max: 90 });
  if (nameErr) fieldErrors.name = nameErr;
  const parsed = parseMoneyInput(amount.value, { label: "valor da simulação" });
  if (!parsed.ok) fieldErrors.amount = parsed.error;
  if (hasFieldErrors(fieldErrors) || !parsed.ok) return;

  lines.value.push({ name: name.value.trim(), amount: parsed.cents });
  name.value = amount.value = "";
  first.value?.focus();
}
</script>
<template>
  <section>
    <h2>Saldo final projetado</h2>
    <p>
      Saldo atual em {{ today().split("-").reverse().join("/") }} menos contas e
      faturas que ainda faltam pagar neste mês. O que você simular abaixo é só
      um teste e não altera seu saldo.
    </p>
    <div class="row">
      Sem simulação<strong>{{ money(String(total)) }}</strong>
    </div>
    <form class="bar" @submit.prevent="add" novalidate>
      <label
        >Nome da simulação<input
          required
          maxlength="90"
          ref="first"
          v-model="name"
          :aria-invalid="Boolean(fieldErrors.name)"
          :aria-describedby="fieldErrors.name ? 'proj-name-err' : undefined"
          @input="delete fieldErrors.name"
        /><FieldError id="proj-name-err" :message="fieldErrors.name" /></label
      ><label
        >Saída em R$<input
          required
          inputmode="decimal"
          v-model="amount"
          :aria-invalid="Boolean(fieldErrors.amount)"
          :aria-describedby="fieldErrors.amount ? 'proj-amount-err' : undefined"
          @input="delete fieldErrors.amount"
        /><FieldError id="proj-amount-err" :message="fieldErrors.amount" /></label
      ><button>Simular</button>
    </form>
    <div class="row" v-for="(line, i) in lines">
      {{ line.name }} · {{ money(line.amount)
      }}<button @click="lines.splice(i, 1)">Remover</button>
    </div>
    <div class="row" v-if="lines.length">
      Com simulação<strong>{{ money(String(simulated)) }}</strong>
    </div>
  </section>
</template>

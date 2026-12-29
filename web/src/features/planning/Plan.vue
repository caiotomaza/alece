<script setup lang="ts">
import { computed, nextTick, reactive, ref } from "vue";
import { api, money, today } from "../../finance";
import AppSelect from "../../components/AppSelect.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import FieldError from "../../components/FieldError.vue";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  parseMoneyInput,
  validatePositiveInt,
  validateRequiredText,
  type FieldErrors,
} from "../../lib/validation";
const props = defineProps<{
  data: Record<string, any>;
  profile: string;
  month: string;
  editorOnly?: boolean;
}>();
const emit = defineEmits(["saved", "receive", "transfer"]);
const labels = {
  Essential: "Essenciais",
  Strategic: "Estratégicas",
  Optional: "Discricionárias",
  Development: "Desenvolvimento pessoal e profissional",
  Assets: "Aquisição patrimonial",
  Reserve: "Reserva de emergência",
  Consumption: "Consumo planejado",
};
const goals = {
  DevelopmentAccount: "Desenvolvimento pessoal e profissional",
  AssetsAccount: "Aquisição patrimonial",
  ConsumptionAccount: "Consumo planejado",
};
function position(id: string) {
  return props.data.balances.accounts?.find((a: any) => a.account_id === id)
    ?.amount_cents;
}
function applied(id: string) {
  return props.data.history
    .filter((h: any) => h.Destination === id && h.Reversible)
    .reduce((n: bigint, h: any) => n + BigInt(h.Amount), 0n);
}
const suggestion = computed(() => {
  if (
    reserve.value == null ||
    goal.value <= 0n ||
    props.data.balances.unknown_accounts
  )
    return 0n;
  const left = goal.value - BigInt(reserve.value);
  const available =
    BigInt(props.data.balances.known_subtotal_cents) -
    BigInt(props.data.summary.direct_outstanding_cents) -
    BigInt(props.data.summary.card_invoice_remaining_cents) -
    [...Object.keys(goals), "ReserveAccount"].reduce(
      (n, k) => n + BigInt(position(plan.value[k]) || 0),
      0n,
    );
  const free =
    income.value -
    allocated.value +
    BigInt(plan.value.Reserve) -
    applied(plan.value.ReserveAccount);
  const n = [left, free, available].reduce((a, b) => (a < b ? a : b));
  return n > 0n ? n : 0n;
});
const keys = Object.keys(labels);
const dialog = ref<HTMLDialogElement>(),
  draft = ref<Record<string, any>>({}),
  error = ref<unknown>(null),
  busy = ref(false);
const fieldErrors = reactive<FieldErrors>({});
function clearFieldErrors() {
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
}
function clearField(key: string) {
  if (fieldErrors[key]) delete fieldErrors[key];
}
const plan = computed(() => props.data.plan);
const income = computed(() =>
  BigInt(props.data.summary.income_by_competence_cents),
);
const allocated = computed(() =>
  keys.reduce((sum, k) => sum + BigInt(plan.value[k]), 0n),
);
const goal = computed(
  () => BigInt(plan.value.Essential) * BigInt(plan.value.Months),
);
const reserve = computed(
  () =>
    props.data.balances.accounts?.find(
      (a: any) => a.account_id === plan.value.ReserveAccount,
    )?.amount_cents,
);
const format = (v: string) => money(v).replace("R$ ", "").replaceAll(".", "");
function percent(n: bigint, d: bigint) {
  if (d <= 0n) return "—";
  const tenths = (n * 1000n + d / 2n) / d;
  return String(tenths / 10n) + "," + String(tenths % 10n) + "%";
}
function due(s: any) {
  const [year, m] = props.month.split("-").map(Number);
  const end = new Date(year, m, 0).getDate();
  let day = Math.min(end, s.Day);
  if (s.Working) {
    let count = 0;
    for (day = 1; day <= end; day++) {
      const weekday = new Date(year, m - 1, day).getDay();
      if (
        weekday !== 0 &&
        weekday !== 6 &&
        !s.Holidays?.includes(day) &&
        ++count === s.Day
      )
        break;
    }
  }
  if (day > end) return "Sem dia útil disponível";
  return props.month + "-" + String(day).padStart(2, "0");
}
function edit() {
  const p = { ...plan.value };
  for (const k of keys) p[k] = format(p[k]);
  p.Sources = (p.Sources || []).map((s: any) => ({
    ...s,
    Expected: format(s.Expected),
    days: (s.Holidays || []).join(", "),
  }));
  draft.value = p;
  error.value = null;
  clearFieldErrors();
  dialog.value?.showModal();
}
async function save() {
  if (busy.value) return;
  error.value = null;
  clearFieldErrors();
  const p: Record<string, any> = { ...draft.value };
  for (const k of keys) {
    const parsed = parseMoneyInput(draft.value[k], {
      allowZero: true,
      label: `valor de ${labels[k as keyof typeof labels].toLowerCase()}`,
    });
    if (!parsed.ok) fieldErrors[k] = parsed.error;
    else p[k] = parsed.cents;
  }
  const monthsErr = validatePositiveInt(draft.value.Months, "os meses de cobertura", 0, 1200);
  if (monthsErr) fieldErrors.Months = monthsErr;
  else p.Months = Number(draft.value.Months);

  const sources: any[] = [];
  for (let i = 0; i < (draft.value.Sources || []).length; i++) {
    const s = draft.value.Sources[i];
    const nameErr = validateRequiredText(s.Name, "o nome da fonte", { max: 90 });
    if (nameErr) fieldErrors[`src_${i}_name`] = nameErr;
    const expParsed = parseMoneyInput(s.Expected, {
      allowZero: true,
      label: "valor previsto",
    });
    if (!expParsed.ok) fieldErrors[`src_${i}_expected`] = expParsed.error;
    const maxDay = s.Working ? 20 : 31;
    const dayErr = validatePositiveInt(s.Day, "o dia", 1, maxDay);
    if (dayErr) fieldErrors[`src_${i}_day`] = dayErr;
    let holidays: number[] = [];
    if (s.Working && String(s.days || "").trim()) {
      const parts = String(s.days)
        .split(",")
        .map((x: string) => x.trim())
        .filter(Boolean);
      const invalid = parts.some((x: string) => !/^\d+$/.test(x) || Number(x) < 1 || Number(x) > 31);
      if (invalid) {
        fieldErrors[`src_${i}_days`] = "Informe dias do mês entre 1 e 31 separados por vírgula.";
      } else {
        holidays = parts.map(Number);
      }
    }
    sources.push({
      ...s,
      Name: String(s.Name || "").trim(),
      Expected: expParsed.ok ? expParsed.cents : "0",
      Day: Number(s.Day),
      Holidays: holidays,
    });
  }

  if (hasFieldErrors(fieldErrors)) {
    nextTick(() => focusFirstInvalidField(dialog.value));
    return;
  }

  p.Sources = sources;
  busy.value = true;
  try {
    await api("savePlan", {
      profile: props.profile,
      month: props.month,
      plan: p,
    });
    dialog.value?.close();
    emit("saved");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}
defineExpose({ edit });
</script>
<template>
  <div v-if="!editorOnly" class="grid">
    <section>
      <div class="row">
        <h2>Planejamento mensal</h2>
        <button v-if="data.rights.Edit" @click="edit">Editar plano</button>
      </div>
      <p>
        Percentuais sobre a renda recebida. Valores previstos não alteram o
        saldo.
      </p>
      <div class="row" v-for="(label, k) in labels">
        <span
          >{{ label
          }}<small>{{ percent(BigInt(plan[k]), income) }}</small></span
        ><b>{{ money(plan[k]) }}</b>
      </div>
      <div class="row">
        <b>{{ income >= allocated ? "Não alocado" : "Excesso" }}</b
        >{{
          money(
            String(
              income >= allocated ? income - allocated : allocated - income,
            ),
          )
        }}
      </div>
    </section>
    <section>
      <h2>Reserva de emergência</h2>
      <p>Saldo de uma conta dedicada, já incluído em Saldos.</p>
      <div class="row">
        Atual<b>{{ money(reserve) }}</b>
      </div>
      <div class="row">
        Meta · {{ plan.Months }} meses<b>{{
          goal ? money(String(goal)) : "Defina os essenciais e o prazo"
        }}</b>
      </div>
      <template v-if="reserve != null && goal > 0n"
        ><div class="row">
          Progresso<b>{{ percent(BigInt(reserve), goal) }}</b>
        </div>
        <div class="row">
          {{ BigInt(reserve) > goal ? "Excedente" : "Faltam"
          }}<b>{{
            money(
              String(
                BigInt(reserve) > goal
                  ? BigInt(reserve) - goal
                  : goal - BigInt(reserve),
              ),
            )
          }}</b>
        </div>
        <button
          v-if="data.rights.Edit"
          @click="
            emit('transfer', {
              to: plan.ReserveAccount,
              amount: format(String(suggestion)),
            })
          "
        >
          Transferir para reserva · sugestão {{ money(String(suggestion)) }}
        </button></template
      >
      <h2 class="agenda">Outras destinações</h2>
      <div class="row" v-for="(label, key) in goals">
        <div>
          {{ label }}<small>Saldo atual {{ money(position(plan[key])) }}</small
          ><small v-if="plan[key]"
            >Aportes do mês {{ money(String(applied(plan[key]))) }}</small
          >
        </div>
        <button
          v-if="plan[key] && data.rights.Edit"
          @click="emit('transfer', { to: plan[key] })"
        >
          Aportar
        </button>
      </div>
      <h2 class="agenda">Agenda de renda</h2>
      <p v-if="!plan.Sources?.length">Adicione fontes em Editar plano.</p>
      <div v-for="s in plan.Sources" class="row">
        <div>
          {{ s.Name }} · {{ money(s.Expected)
          }}<small
            >{{ due(s) }}
            {{ s.Working ? "· considera os feriados informados" : "" }}</small
          >
        </div>
        <button v-if="data.rights.Edit" @click="emit('receive', s)">
          {{ due(s) <= today() ? "Conferir recebimento" : "Registrar valor" }}
        </button>
      </div>
    </section>
  </div>
  <dialog
    ref="dialog"
    v-dismiss="() => draft"
    @cancel="busy && $event.preventDefault()"
    aria-label="Planejamento mensal"
  >
    <form novalidate @submit.prevent="save">
      <h2>Planejamento · {{ month }}</h2>
      <label v-for="(label, k) in labels" :key="k"
        >{{ label }} (R$)<input
          inputmode="decimal"
          required
          v-model="draft[k]"
          :aria-invalid="Boolean(fieldErrors[k])"
          :aria-describedby="fieldErrors[k] ? `plan-${k}-err` : undefined"
          @input="clearField(k)"
        /><FieldError :id="`plan-${k}-err`" :message="fieldErrors[k]"
      /></label>
      <label
        >Meses de cobertura<input
          type="number"
          min="0"
          max="1200"
          required
          v-model="draft.Months"
          :aria-invalid="Boolean(fieldErrors.Months)"
          :aria-describedby="fieldErrors.Months ? 'plan-months-err' : undefined"
          @input="clearField('Months')"
        /><FieldError id="plan-months-err" :message="fieldErrors.Months"
      /></label>
      <label
        >Conta exclusiva da reserva<AppSelect
          v-model="draft.ReserveAccount"
          aria-label="Conta exclusiva da reserva"
          :options="[
            { value: '', label: 'Não definida' },
            ...(data.accounts || []).map((a: any) => ({
              value: a.id,
              label: a.name,
            })),
          ]"
      /></label>
      <p>Escolha contas distintas para os objetivos.</p>
      <label v-for="(label, key) in goals"
        >{{ label
        }}<AppSelect
          v-model="draft[key]"
          :aria-label="label"
          :options="[
            { value: '', label: 'Não definida' },
            ...(data.accounts || []).map((a: any) => ({
              value: a.id,
              label: a.name,
            })),
          ]"
      /></label>
      <fieldset v-for="(s, i) in draft.Sources" :key="i">
        <legend>Fonte de renda</legend>
        <label v-if="s.Working"
          >Feriados do mês (dias separados por vírgula)<input
            v-model="s.days"
            placeholder="1, 15"
            :aria-invalid="Boolean(fieldErrors[`src_${i}_days`])"
            :aria-describedby="fieldErrors[`src_${i}_days`] ? `plan-src-days-${i}-err` : undefined"
            @input="clearField(`src_${i}_days`)"
          /><FieldError :id="`plan-src-days-${i}-err`" :message="fieldErrors[`src_${i}_days`]"
        /></label>
        <label
          >Nome da fonte<input
            required
            maxlength="90"
            v-model="s.Name"
            :aria-invalid="Boolean(fieldErrors[`src_${i}_name`])"
            :aria-describedby="fieldErrors[`src_${i}_name`] ? `plan-src-name-${i}-err` : undefined"
            @input="clearField(`src_${i}_name`)"
          /><FieldError :id="`plan-src-name-${i}-err`" :message="fieldErrors[`src_${i}_name`]"
        /></label>
        <label
          >Previsão em R$<input
            inputmode="decimal"
            required
            v-model="s.Expected"
            :aria-invalid="Boolean(fieldErrors[`src_${i}_expected`])"
            :aria-describedby="fieldErrors[`src_${i}_expected`] ? `plan-src-exp-${i}-err` : undefined"
            @input="clearField(`src_${i}_expected`)"
          /><FieldError :id="`plan-src-exp-${i}-err`" :message="fieldErrors[`src_${i}_expected`]"
        /></label>
        <label
          >Dia<input
            type="number"
            min="1"
            :max="s.Working ? 20 : 31"
            required
            v-model="s.Day"
            :aria-invalid="Boolean(fieldErrors[`src_${i}_day`])"
            :aria-describedby="fieldErrors[`src_${i}_day`] ? `plan-src-day-${i}-err` : undefined"
            @input="clearField(`src_${i}_day`)"
          /><FieldError :id="`plan-src-day-${i}-err`" :message="fieldErrors[`src_${i}_day`]"
        /></label>
        <label
          ><input type="checkbox" v-model="s.Working" /> Contar de segunda a
          sexta</label
        >
        <button type="button" @click="draft.Sources.splice(i, 1); clearFieldErrors()">
          Remover
        </button>
      </fieldset>
      <button
        type="button"
        @click="
          draft.Sources.push({ Name: '', Expected: '0', Day: 5, Working: true })
        "
      >
        Adicionar fonte
      </button>
      <ErrorCard v-if="error" :error="error" variant="inline" />
      <div class="bar">
        <button type="button" :disabled="busy" @click="dialog?.requestClose()">
          Cancelar</button
        ><button class="primary" :disabled="busy">Salvar plano</button>
      </div>
    </form>
  </dialog>
</template>
<style scoped>
.agenda {
  margin-top: 24px;
}
fieldset {
  border: 1px solid var(--divider);
  border-radius: var(--radius-control);
  margin: 14px 0;
  min-width: 0;
}
.bar {
  margin-top: 16px;
}
</style>

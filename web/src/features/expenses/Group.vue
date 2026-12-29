<script setup lang="ts">
import { ref, reactive, computed, nextTick } from "vue";
import { requestId, api, today, money } from "../../finance";
import AppSelect from "../../components/AppSelect.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import FieldError from "../../components/FieldError.vue";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  validateDateISO,
  type FieldErrors,
} from "../../lib/validation";

const props = defineProps<{ data: Record<string, any>; profile: string }>();
const emit = defineEmits(["saved"]);
const categories: Record<string, string> = {
  Essential: "Essenciais",
  Strategic: "Estratégicas",
  Optional: "Discricionárias",
  Other: "Outras previsíveis",
  Unexpected: "Imprevisíveis",
};
const group = ref(""),
  account = ref(""),
  date = ref(today()),
  dialog = ref<HTMLDialogElement>(),
  busy = ref(false),
  error = ref<unknown>(null),
  key = ref("");
const fieldErrors = reactive<FieldErrors>({});

function clearErrors() {
  error.value = null;
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
}

function items(k: string) {
  return props.data.expenses.entries.filter(
    (e: any) =>
      e.position.outstanding_cents !== "0" &&
      !props.data.matches.some((m: any) => m.Expense === e.expense.id) &&
      (e.expense.kind === "unexpected"
        ? "Unexpected"
        : e.expense.category || "Other") === k,
  );
}
const total = computed(() =>
  items(group.value).reduce(
    (n: bigint, e: any) => n + BigInt(e.position.outstanding_cents),
    0n,
  ),
);
function open(k: string) {
  clearErrors();
  key.value = requestId();
  group.value = k;
  if (!account.value && props.data.accounts?.length) {
    account.value = props.data.accounts[0].id;
  }
  dialog.value?.showModal();
}
async function pay() {
  if (busy.value) return;
  clearErrors();
  if (!account.value) {
    fieldErrors.account = "Selecione a conta de origem para debitar o grupo.";
  }
  const dateErr = validateDateISO(date.value, { label: "data do pagamento" });
  if (dateErr) fieldErrors.date = dateErr;

  if (hasFieldErrors(fieldErrors)) {
    nextTick(() => focusFirstInvalidField(dialog.value));
    return;
  }

  busy.value = true;
  try {
    await api("group", {
      profile: props.profile,
      group: items(group.value).map((e: any) => ({
        ID: e.expense.id,
        Payment: {
          date: date.value,
          mode: "full",
          idempotency_key: key.value + ":" + e.expense.id,
          sources: [
            {
              account_id: account.value,
              amount_cents: e.position.outstanding_cents,
            },
          ],
        },
      })),
    });
    dialog.value?.close();
    emit("saved");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}
defineExpose({ open });
</script>
<template>
  <div class="bar">
    <template v-for="(label, k) in categories"
      ><button v-if="items(String(k)).length > 1" @click="open(String(k))">
        Conferir {{ label }} ({{ items(String(k)).length }})
      </button></template
    >
  </div>
  <dialog
    ref="dialog"
    v-dismiss="() => [account, date]"
    @cancel="busy && $event.preventDefault()"
    aria-label="Confirmar pagamentos"
  >
    <form @submit.prevent="pay" novalidate>
      <h2>{{ categories[group] }}</h2>
      <p>Confira os itens abaixo antes de confirmar. Todos serão pagos de uma vez usando a conta escolhida.</p>
      <div class="row" v-for="e in items(group)">
        {{ e.expense.name }} <b>{{ money(e.position.outstanding_cents) }}</b>
      </div>
      <label :class="{ 'is-invalid': Boolean(fieldErrors.account) }"
        >Conta de origem<AppSelect
          v-model="account"
          aria-label="Conta de origem"
          :options="
            (data.accounts || []).map((a: any) => ({
              value: a.id,
              label: a.name,
            }))
          "
          @change="delete fieldErrors.account"
      /><FieldError id="grp-account-err" :message="fieldErrors.account" /></label>
      <label
        >Data do pagamento<input
          required
          type="date"
          v-model="date"
          :aria-invalid="Boolean(fieldErrors.date)"
          :aria-describedby="fieldErrors.date ? 'grp-date-err' : undefined"
          @input="delete fieldErrors.date"
      /><FieldError id="grp-date-err" :message="fieldErrors.date" /></label>
      <ErrorCard v-if="error" :error="error" variant="inline" />
      <div class="bar">
        <button type="button" :disabled="busy" @click="dialog?.requestClose()">
          Cancelar</button
        ><button :disabled="busy" class="primary">
          Pagar grupo {{ money(String(total)) }}
        </button>
      </div>
    </form>
  </dialog>
</template>

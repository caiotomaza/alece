<script setup lang="ts">
import { computed, nextTick, reactive, ref } from "vue";
import { Plus } from "lucide-vue-next";
import { api, money, today } from "../finance";
import RowActions from "./RowActions.vue";
import DeleteDialog from "./DeleteDialog.vue";
import SortTh from "./SortTh.vue";
import ErrorCard from "./ErrorCard.vue";
import FieldError from "./FieldError.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "../lib/tableSort";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  parseMoneyInput,
  validateRequiredText,
  type FieldErrors,
} from "../lib/validation";

type Row = Record<string, any>;

const props = defineProps<{
  profile: string;
  accounts: Row[];
  balances: Row[];
  ownerName: string;
  edit: boolean;
  remove: boolean;
}>();

const emit = defineEmits<{
  changed: [];
}>();

const mainDialog = ref<HTMLDialogElement | null>(null);
const formDialog = ref<HTMLDialogElement | null>(null);
const deletion = ref<InstanceType<typeof DeleteDialog> | null>(null);

const editingId = ref("");
const localName = ref("");
const amountInput = ref("");
const busy = ref(false);
const error = ref<unknown>(null);
const fieldErrors = reactive<FieldErrors>({});

function clearErrors() {
  error.value = null;
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
}
const balanceSort = reactive(createSortState());
const sortedAccounts = computed(() =>
  sortRows(props.accounts, balanceSort, {
    name: { type: "text", get: (a) => String(a.name || "") },
    balance: { type: "number", get: (a) => accountBalance(a.id) },
  }),
);

function open() {
  clearErrors();
  mainDialog.value?.showModal();
}

function accountBalance(accountId: string): string {
  const found = props.balances.find((b) => b.account_id === accountId);
  return found?.amount_cents ?? "0";
}

function centsToInput(rawCents: string): string {
  let n = 0n;
  try {
    n = BigInt(rawCents || "0");
  } catch {
    return "0,00";
  }
  const neg = n < 0n;
  const abs = neg ? -n : n;
  const whole = abs / 100n;
  const frac = (abs % 100n).toString().padStart(2, "0");
  return `${neg ? "-" : ""}${whole},${frac}`;
}

defineExpose({ open, openEdit });

function guessKind(name: string): "cash" | "bank" {
  const n = name.toLowerCase();
  if (
    n.includes("físico") ||
    n.includes("fisico") ||
    n.includes("dinheiro") ||
    n.includes("espécie") ||
    n.includes("especie") ||
    n.includes("carteira")
  ) {
    return "cash";
  }
  return "bank";
}

function openNew() {
  editingId.value = "";
  localName.value = "";
  amountInput.value = "";
  clearErrors();
  nextTick(() => formDialog.value?.showModal());
}

function openEdit(account: Row) {
  if (!props.edit) return;
  editingId.value = account.id;
  localName.value = account.name || "";
  amountInput.value = centsToInput(accountBalance(account.id));
  clearErrors();
  nextTick(() => formDialog.value?.showModal());
}

function askArchive(account: Row) {
  if (!props.remove) return;
  deletion.value?.ask(
    "Remover este saldo?",
    `${account.name} será arquivado. O histórico financeiro já registrado será preservado.`,
    async () => {
      await api("archiveAccount", {
        profile: props.profile,
        id: account.id,
      });
      emit("changed");
    },
  );
}

async function submit() {
  if (busy.value) return;
  clearErrors();

  const nameErr = validateRequiredText(localName.value, "o nome do saldo", { max: 90 });
  if (nameErr) fieldErrors.name = nameErr;

  let amountCents = "0";
  const raw = amountInput.value.trim();
  if (raw || editingId.value) {
    const parsed = parseMoneyInput(raw, {
      allowZero: true,
      allowNegative: true,
      required: Boolean(editingId.value),
      label: "a quantia",
    });
    if (!parsed.ok) fieldErrors.amount = parsed.error;
    else amountCents = parsed.cents;
  }

  if (hasFieldErrors(fieldErrors)) {
    nextTick(() => focusFirstInvalidField(formDialog.value));
    return;
  }

  const name = localName.value.trim();
  busy.value = true;
  try {
    if (editingId.value) {
      const existing = props.accounts.find((a) => a.id === editingId.value);
      await api("editAccount", {
        profile: props.profile,
        id: editingId.value,
        update: {
          name,
          owner: existing?.owner || props.ownerName || "Titular",
          institution: existing?.institution || name,
          balance_cents: amountCents,
          reference_date: today(),
        },
      });
    } else {
      const kind = guessKind(name);
      await api("account", {
        profile: props.profile,
        account: {
          name,
          kind,
          owner: props.ownerName || "Titular",
          institution: kind === "bank" ? name : "",
          currency: "BRL",
          opening_balance_cents: amountCents,
          reference_date: today(),
        },
      });
    }
    formDialog.value?.close();
    emit("changed");
  } catch (e) {
    error.value = e;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <dialog
    ref="mainDialog"
    class="editor balances-dialog"
    aria-labelledby="balances-dialog-title"
  >
    <div class="card-head">
      <h2 id="balances-dialog-title">Saldos</h2>
      <button v-if="edit" type="button" class="primary" @click="openNew">
        <Plus :size="16" aria-hidden="true" /> Novo
      </button>
    </div>

    <div v-if="!accounts.length" class="empty-state">
      <p class="empty-state__title">Nenhuma conta cadastrada ainda</p>
      <p class="empty-state__desc">
        Adicione os bancos, carteiras ou dinheiro em espécie onde seu saldo fica guardado.
      </p>
      <button v-if="edit" type="button" class="primary empty-state__cta" @click="openNew">
        Cadastrar primeira conta
      </button>
    </div>
    <div v-else class="table-wrap">
      <table>
        <thead>
          <tr>
            <SortTh label="Nome" column="name" type="text" :sort="balanceSort" @sort="(c: string, t: SortType) => toggleSort(balanceSort, c, t)" />
            <SortTh label="Quantia" column="balance" type="number" :sort="balanceSort" @sort="(c: string, t: SortType) => toggleSort(balanceSort, c, t)" />
            <th v-if="edit || remove">Ações</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="a in sortedAccounts"
            :key="a.id"
            :class="{ editable: edit }"
            @dblclick="openEdit(a)"
          >
            <td data-label="Nome">{{ a.name }}</td>
            <td data-label="Quantia">{{ money(accountBalance(a.id)) }}</td>
            <td v-if="edit || remove" data-label="Ações">
              <RowActions
                :name="a.name"
                :edit="edit"
                :remove="remove"
                @edit="openEdit(a)"
                @remove="askArchive(a)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="bar dialog-footer">
      <button type="button" @click="mainDialog?.close()">Fechar</button>
    </div>
  </dialog>

  <dialog
    ref="formDialog"
    class="editor"
    aria-labelledby="balance-form-title"
    @cancel.prevent="!busy && formDialog?.close()"
  >
    <form @submit.prevent="submit" novalidate>
      <h2 id="balance-form-title">
        {{ editingId ? "Editar saldo" : "Novo saldo" }}
      </h2>
      <label>
        <span>Nome <b aria-hidden="true">*</b></span>
        <input
          v-model="localName"
          required
          maxlength="90"
          autocomplete="off"
          :aria-invalid="Boolean(fieldErrors.name)"
          :aria-describedby="fieldErrors.name ? 'bal-name-err' : undefined"
          placeholder="Ex.: Banco Inter, Itaú, Mercado Pago, Físico"
          @input="delete fieldErrors.name"
        />
        <FieldError id="bal-name-err" :message="fieldErrors.name" />
      </label>
      <label>
        <span>Quantia <b v-if="editingId" aria-hidden="true">*</b></span>
        <input
          v-model="amountInput"
          inputmode="decimal"
          autocomplete="off"
          :required="Boolean(editingId)"
          :aria-invalid="Boolean(fieldErrors.amount)"
          :aria-describedby="fieldErrors.amount ? 'bal-amount-err' : undefined"
          placeholder="0,00"
          @input="delete fieldErrors.amount"
        />
        <FieldError id="bal-amount-err" :message="fieldErrors.amount" />
      </label>
      <ErrorCard v-if="error" :error="error" variant="inline" />
      <div class="bar">
        <button
          type="button"
          :disabled="busy"
          @click="formDialog?.close()"
        >
          Cancelar
        </button>
        <button type="submit" class="primary" :disabled="busy">Salvar</button>
      </div>
    </form>
  </dialog>

  <DeleteDialog ref="deletion" />
</template>

<style scoped>
.balances-dialog {
  width: min(560px, calc(100vw - 24px));
}
.balances-dialog .card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.balances-dialog .card-head h2 {
  margin: 0;
}
.balances-dialog .dialog-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}
</style>

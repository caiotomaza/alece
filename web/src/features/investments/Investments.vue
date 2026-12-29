<script setup lang="ts">
import { ref, reactive, nextTick, computed } from "vue";
import { requestId, api, money, today, cents } from "../../finance";
import { labels, goalLabels, portfolio } from "./portfolio";
import { smartInvestmentDefaults } from "../../smartDefaults";
import RowActions from "../../components/RowActions.vue";
import DeleteDialog from "../../components/DeleteDialog.vue";
import ExpenseTrend from "../../components/ExpenseTrend.vue";
import AppSelect from "../../components/AppSelect.vue";
import SortTh from "../../components/SortTh.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import FieldError from "../../components/FieldError.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "../../lib/tableSort";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  parseMoneyInput,
  validateDateISO,
  validatePositiveInt,
  validateRequiredText,
  validateSingleInstitution,
  type FieldErrors,
} from "../../lib/validation";
import { ChevronRight, CheckCircle2, Target, PlusCircle, MinusCircle, RefreshCw, Loader2 } from "lucide-vue-next";
const props = defineProps<{
  book: ReturnType<typeof portfolio>;
  month: string;
  profile: string;
  edit: boolean;
  remove: boolean;
  months: number;
  busy: boolean;
  knownInstitutions?: string[];
}>();
const emit = defineEmits<{ saved: [month: string]; select: [month: string] }>();
const dialog = ref<HTMLDialogElement>(),
  saving = ref(false),
  keepAdding = ref(false),
  error = ref<unknown>(null),
  pageError = ref<unknown>(null),
  expanded = ref("");
const fieldErrors = reactive<FieldErrors>({});
function clearFieldErrors() {
  for (const k of Object.keys(fieldErrors)) delete fieldErrors[k];
}
function clearField(key: string) {
  if (fieldErrors[key]) delete fieldErrors[key];
}
const deletion = ref<InstanceType<typeof DeleteDialog>>();
const holdingSort = reactive(createSortState());
const historySort = reactive(createSortState("date", "desc"));
const goalSort = reactive(createSortState());

const sortedHoldings = computed(() =>
  sortRows(props.book.holdings, holdingSort, {
    name: { type: "text", get: (h) => h.name },
    institution: { type: "text", get: (h) => h.institution },
    category: { type: "text", get: (h) => labels[h.category] || "" },
    applied: { type: "number", get: (h) => h.applied },
    amount: { type: "number", get: (h) => h.amount },
  }),
);

function sortedHistory(list: ReturnType<typeof portfolio>["holdings"][number]["history"]) {
  return sortRows(list, historySort, {
    date: { type: "date", get: (e) => e.Date || "" },
    kind: {
      type: "text",
      get: (e) =>
        e.Kind === "net"
          ? "Valor líquido"
          : e.Kind === "withdraw"
            ? "Retirada"
            : "Aplicação",
    },
    amount: { type: "number", get: (e) => e.Amount || "0" },
  });
}

const sortedGoals = computed(() =>
  sortRows(props.book.goals, goalSort, {
    name: { type: "text", get: (g) => g.Name },
    category: { type: "text", get: (g) => labels[g.Category] || "" },
    priority: { type: "number", get: (g) => Number(g.Priority || 0) },
    target: { type: "number", get: (g) => g.target || "0" },
    available: { type: "number", get: (g) => g.available || "0" },
    percent: { type: "number", get: (g) => Number(g.percent || 0) },
  }),
);
function removeItems(name: string, ids: string[], type: string) {
  if (!props.remove || ids.length === 0) return;
  deletion.value?.ask(
    "Você quer realmente excluir " + type + "?",
    name +
      (ids.length > 1
        ? " · " + ids.length + " registros serão excluídos."
        : ""),
    async () => {
      if (!props.remove) throw Error("Sem permiss\u00e3o para excluir.");
      await api("deletePortfolio", {
        profile: props.profile,
        month: props.month,
        ids,
      });
      dialog.value?.close();
      emit("saved", props.month);
    },
  );
}
const CUSTOM_INSTITUTION = "__custom__";
const SAVED_INST_KEY = "alece_investment_institutions_v1";
function normInstKey(s: string) {
  return String(s || "")
    .trim()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/\s+/g, " ")
    .toLocaleLowerCase("pt-BR");
}
function loadSavedInstitutions(): string[] {
  try {
    const raw = localStorage.getItem(SAVED_INST_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed)
      ? parsed.map((v) => String(v || "").trim()).filter((v) => v && !v.includes(",") && !v.includes(";"))
      : [];
  } catch {
    return [];
  }
}
const savedInstitutions = ref<string[]>(loadSavedInstitutions());
function persistCustomInstitution(name: string) {
  const clean = name.trim();
  if (!clean || clean.includes(",") || clean.includes(";")) return;
  const k = normInstKey(clean);
  if (savedInstitutions.value.some((v) => normInstKey(v) === k)) return;
  savedInstitutions.value = [...savedInstitutions.value, clean];
  try {
    localStorage.setItem(SAVED_INST_KEY, JSON.stringify(savedInstitutions.value));
  } catch {
    // ignore storage errors
  }
}
const institutionList = computed(() => {
  const map = new Map<string, string>();
  const add = (raw: string) => {
    const clean = String(raw || "").trim();
    if (!clean || clean.includes(",") || clean.includes(";")) return;
    const key = normInstKey(clean);
    if (!key) return;
    if (!map.has(key)) map.set(key, clean);
  };
  for (const inst of props.knownInstitutions || []) add(inst);
  for (const h of props.book.holdings || []) {
    for (const part of String(h.institution || "").split(",")) add(part);
    for (const e of h.history || []) {
      for (const part of String(e.Institution || "").split(",")) add(part);
    }
  }
  for (const inst of savedInstitutions.value) add(inst);
  return [...map.values()].sort((a, b) => a.localeCompare(b, "pt-BR"));
});
const institutionSelectOptions = computed(() => [
  ...institutionList.value.map((inst) => ({ value: inst, label: inst })),
  { value: CUSTOM_INSTITUTION, label: "Personalizar…" },
]);
function matchInstitutionOption(raw: string): { select: string; custom: string } {
  const clean = String(raw || "").split(",")[0]?.trim() || "";
  if (!clean) {
    return {
      select: institutionList.value[0] || CUSTOM_INSTITUTION,
      custom: "",
    };
  }
  const key = normInstKey(clean);
  const found = institutionList.value.find((i) => normInstKey(i) === key);
  if (found) return { select: found, custom: "" };
  return { select: CUSTOM_INSTITUTION, custom: clean };
}
function resolveDraftInstitution(): string {
  const isCustom = draft.value.Institution === CUSTOM_INSTITUTION;
  const raw = isCustom
    ? String(draft.value.customInstitution || "").trim()
    : String(draft.value.Institution || "").trim();
  const instErr = validateSingleInstitution(raw);
  if (instErr) {
    fieldErrors[isCustom ? "customInstitution" : "Institution"] = instErr;
    throw Error(instErr);
  }
  if (isCustom) persistCustomInstitution(raw);
  return raw;
}
function formatCentsInput(v: bigint) {
  const neg = v < 0n;
  const abs = neg ? -v : v;
  return (neg ? "-" : "") + String(abs / 100n) + "," + String(abs % 100n).padStart(2, "0");
}
function editHolding(h: ReturnType<typeof portfolio>["holdings"][number]) {
  if (!props.edit) return;
  error.value = null;
  clearFieldErrors();
  keepAdding.value = false;
  const inst = matchInstitutionOption(h.institution);
  draft.value = {
    create: false,
    createTab: "",
    holdingKey: h.key,
    Kind: "holding",
    ID: h.key,
    Name: h.name,
    Institution: inst.select,
    customInstitution: inst.custom,
    Category: h.category,
    Applied: formatCentsInput(h.applied),
    Net: formatCentsInput(h.amount),
    origName: h.name,
    origInstitution: h.institution,
    origCategory: h.category,
    origApplied: h.applied,
    origNet: h.amount,
    history: h.history,
    editing: true,
  };
  nextTick(() => dialog.value?.showModal());
}
const draft = ref<Record<string, any>>({});
const titles: Record<string, string> = {
  deposit: "Novo investimento",
  withdraw: "Registrar retirada",
  net: "Atualizar valor líquido",
  goal: "Novo objetivo",
  entry: "Novo lançamento",
  holding: "Editar investimento",
  reserve: "Reserva emergencial",
};
const entryTypeOptions = [
  { value: "deposit", label: "Aplicação" },
  { value: "withdraw", label: "Retirada" },
  { value: "net", label: "Atualização de liquidez" },
];
const entryHoldingOptions = computed(() => {
  const counts = new Map<string, number>();
  for (const h of props.book.holdings) {
    const k = normInstKey(h.name);
    counts.set(k, (counts.get(k) || 0) + 1);
  }
  return props.book.holdings.map((h) => ({
    value: h.key,
    label:
      (counts.get(normInstKey(h.name)) || 0) > 1 && h.institution
        ? `${h.name} · ${h.institution}`
        : h.name,
  }));
});
function syncEntryHolding(holdingKey: string) {
  const h = props.book.holdings.find((item) => item.key === holdingKey);
  draft.value.holdingKey = holdingKey;
  if (!h) {
    draft.value.Name = "";
    draft.value.Institution = "";
    draft.value.customInstitution = "";
    draft.value.Category = "Reserve";
    return;
  }
  draft.value.Name = h.name;
  draft.value.Category = h.category;
  draft.value.Institution = h.institution.split(",")[0]?.trim() || "";
  draft.value.customInstitution = "";
}
const categoryOptions = computed(() =>
  draft.value.Kind === "goal" ? goalLabels : labels,
);
function currentSmartDefaults(extraEntry?: Record<string, any>) {
  const baseGoals = props.book.rawGoals || props.book.goals || [];
  const baseHoldings = props.book.holdings || [];
  const goals =
    extraEntry && extraEntry.Kind === "goal"
      ? [...baseGoals, extraEntry]
      : baseGoals;
  const holdings =
    extraEntry && extraEntry.Kind === "deposit"
      ? [
          ...baseHoldings,
          {
            institution: extraEntry.Institution,
            category: extraEntry.Category,
            history: [extraEntry],
          },
        ]
      : baseHoldings;
  return smartInvestmentDefaults(holdings, goals);
}
function open(kind = "deposit", row: Record<string, any> = {}) {
  if (!props.edit) return;
  error.value = null;
  clearFieldErrors();
  keepAdding.value = false;
  const isNew = !row.key && !row.ID;
  const smart = isNew ? currentSmartDefaults() : null;
  const isCreate = kind === "deposit" && isNew;
  const rawInst =
    row.Institution ||
    row.institution ||
    (kind === "deposit" ? smart?.depositInstitution || "" : "");
  const inst =
    kind === "goal" || kind === "reserve"
      ? { select: "", custom: "" }
      : matchInstitutionOption(rawInst);
  draft.value = {
    create: isCreate,
    createTab: isCreate ? "deposit" : "",
    holdingKey: props.book.holdings[0]?.key || "",
    Kind: kind,
    ID: row.ID || requestId(),
    Name: row.Name ?? row.name ?? "",
    Institution: inst.select,
    customInstitution: inst.custom,
    Category:
      row.Category ||
      row.category ||
      (kind === "goal"
        ? smart?.goalCategory || "Assets"
        : smart?.depositCategory || "Assets"),
    Date: row.Date || today(),
    Amount: row.Amount
      ? String(BigInt(row.Amount) / 100n) +
        "," +
        String(BigInt(row.Amount) % 100n).padStart(2, "0")
      : "",
    Priority: row.Priority || (kind === "goal" ? smart?.goalPriority || 1 : 1),
    Completed: Boolean(row.Completed),
    Focused: Boolean(row.Focused),
    Months: props.months,
    editing: !!row.ID,
  };
  nextTick(() => dialog.value?.showModal());
}
function switchCreateKind(tab: string) {
  const smart = currentSmartDefaults();
  draft.value.createTab = tab;
  draft.value.Amount = "";
  draft.value.Date = today();
  if (tab === "entry") {
    draft.value.Kind = "deposit";
    const firstKey = draft.value.holdingKey || props.book.holdings[0]?.key || "";
    syncEntryHolding(firstKey);
  } else if (tab === "goal") {
    draft.value.Kind = "goal";
    draft.value.Name = "";
    draft.value.Institution = "";
    draft.value.customInstitution = "";
    draft.value.Category = smart.goalCategory;
    draft.value.Priority = smart.goalPriority;
  } else {
    const inst = matchInstitutionOption(smart.depositInstitution);
    draft.value.Kind = "deposit";
    draft.value.Name = "";
    draft.value.Category = smart.depositCategory;
    draft.value.Institution = inst.select;
    draft.value.customInstitution = inst.custom;
  }
  error.value = null;
  clearFieldErrors();
}
async function toggleGoalDone(g: ReturnType<typeof portfolio>["goals"][number]) {
  if (!props.edit || g.Kind === "reserve" || saving.value) return;
  saving.value = true;
  pageError.value = null;
  try {
    await api("savePortfolio", {
      profile: props.profile,
      month: props.month,
      entry: {
        ID: g.ID,
        Kind: g.Kind,
        Name: g.Name,
        Institution: g.Institution || "",
        Category: g.Category,
        Date: g.Date || "",
        Amount: g.Amount,
        Priority: g.Priority,
        Completed: !g.Completed,
        Focused: !g.Completed ? false : Boolean(g.Focused),
      },
    });
    emit("saved", props.month);
  } catch (e) {
    pageError.value = e;
  } finally {
    saving.value = false;
  }
}
function requestFocus(g: ReturnType<typeof portfolio>["goals"][number]) {
  if (!props.edit || g.Kind === "reserve" || g.Completed || g.focused || saving.value) return;
  deletion.value?.ask(
    "Você quer realmente mudar o foco para este objetivo?",
    g.Name +
      " passará a ser o foco de " +
      labels[g.Category] +
      " e receberá primeiro o saldo disponível desta categoria.",
    async () => {
      await api("savePortfolio", {
        profile: props.profile,
        month: props.month,
        entry: {
          ID: g.ID,
          Kind: g.Kind,
          Name: g.Name,
          Institution: g.Institution || "",
          Category: g.Category,
          Date: g.Date || "",
          Amount: g.Amount,
          Priority: g.Priority,
          Completed: Boolean(g.Completed),
          Focused: true,
        },
      });
      emit("saved", props.month);
    },
  );
}
defineExpose({ open });
async function submit() {
  if (!props.edit) return;
  if (saving.value) return;
  error.value = null;
  clearFieldErrors();

  if (draft.value.Kind === "reserve") {
    const monthsErr = validatePositiveInt(draft.value.Months, "os meses de cobertura", 1, 1200);
    if (monthsErr) {
      fieldErrors.Months = monthsErr;
      nextTick(() => focusFirstInvalidField(dialog.value));
      return;
    }
  } else if (draft.value.Kind === "holding") {
    const nameErr = validateRequiredText(draft.value.Name, "o nome do investimento", { max: 90 });
    if (nameErr) fieldErrors.Name = nameErr;
    const isCustom = draft.value.Institution === CUSTOM_INSTITUTION;
    const rawInst = isCustom
      ? String(draft.value.customInstitution || "").trim()
      : String(draft.value.Institution || "").trim();
    const instErr = validateSingleInstitution(rawInst);
    if (instErr) fieldErrors[isCustom ? "customInstitution" : "Institution"] = instErr;
    if (!String(draft.value.Category || "").trim()) fieldErrors.Category = "Selecione a categoria.";
    const appliedParsed = parseMoneyInput(draft.value.Applied, {
      allowZero: true,
      label: "valor aplicado",
    });
    if (!appliedParsed.ok) fieldErrors.Applied = appliedParsed.error;
    const netParsed = parseMoneyInput(draft.value.Net, {
      allowZero: true,
      label: "valor líquido",
    });
    if (!netParsed.ok) fieldErrors.Net = netParsed.error;
    if (hasFieldErrors(fieldErrors)) {
      if (instErr && /apenas uma instituição/i.test(instErr)) {
        error.value = Error(instErr);
      }
      nextTick(() => focusFirstInvalidField(dialog.value));
      return;
    }
  } else {
    const isCreateEntry = Boolean(draft.value.create && draft.value.createTab === "entry");
    if (isCreateEntry && !props.book.holdings.length) {
      error.value = Error("Cadastre um investimento antes de registrar lançamentos.");
      return;
    }
    if (draft.value.Kind === "goal" && draft.value.Category === "Reserve") {
      error.value = Error("A Reserva de emergência não pode ser criada como objetivo manual.");
      return;
    }
    if (draft.value.Kind !== "net" && !isCreateEntry) {
      const nameErr = validateRequiredText(
        draft.value.Name,
        draft.value.Kind === "goal" ? "o nome do objetivo" : "o nome do investimento",
        { max: 90 },
      );
      if (nameErr) fieldErrors.Name = nameErr;
      if (draft.value.Kind !== "goal") {
        const isCustom = draft.value.Institution === CUSTOM_INSTITUTION;
        const rawInst = isCustom
          ? String(draft.value.customInstitution || "").trim()
          : String(draft.value.Institution || "").trim();
        const instErr = validateSingleInstitution(rawInst);
        if (instErr) fieldErrors[isCustom ? "customInstitution" : "Institution"] = instErr;
      }
      if (!String(draft.value.Category || "").trim()) {
        fieldErrors.Category = "Selecione a categoria.";
      }
    }
    if (isCreateEntry && !draft.value.holdingKey) {
      fieldErrors.holdingKey = "Selecione o investimento.";
    }
    if (draft.value.Kind !== "goal") {
      const dateErr = validateDateISO(draft.value.Date, {
        label: "data",
        maxDate: today(),
      });
      if (dateErr) fieldErrors.Date = dateErr;
    }
    const amountParsed = parseMoneyInput(draft.value.Amount, {
      allowZero: draft.value.Kind === "net",
      label: draft.value.Kind === "net" ? "valor líquido" : "valor",
    });
    if (!amountParsed.ok) fieldErrors.Amount = amountParsed.error;
    if (hasFieldErrors(fieldErrors)) {
      const instMsg = fieldErrors.customInstitution || fieldErrors.Institution || "";
      if (/apenas uma instituição/i.test(instMsg)) {
        error.value = Error(instMsg);
      }
      nextTick(() => focusFirstInvalidField(dialog.value));
      return;
    }
  }

  saving.value = true;
  try {
    if (draft.value.Kind === "holding") {
      const newName = String(draft.value.Name || "").trim();
      const newCategory = String(draft.value.Category || "").trim();
      const newInstitution = resolveDraftInstitution();
      const appliedParsed = parseMoneyInput(draft.value.Applied, { allowZero: true });
      const netParsed = parseMoneyInput(draft.value.Net, { allowZero: true });
      if (!appliedParsed.ok || !netParsed.ok) {
        throw Error("Informe valores válidos em reais.");
      }
      const newApplied = appliedParsed.value;
      const newNet = netParsed.value;
      const history = (draft.value.history || []) as ReturnType<
        typeof portfolio
      >["holdings"][number]["history"];
      const origName = String(draft.value.origName || "");
      const origInstitution = String(draft.value.origInstitution || "");
      const origCategory = String(draft.value.origCategory || "");
      const origApplied = BigInt(draft.value.origApplied ?? 0n);
      const origNet = BigInt(draft.value.origNet ?? 0n);
      const nameChanged = newName !== origName;
      const instChanged = newInstitution !== origInstitution;
      const catChanged = newCategory !== origCategory;
      if (nameChanged || instChanged || catChanged) {
        for (const hEntry of history) {
          await api("savePortfolio", {
            profile: props.profile,
            month: props.month,
            entry: {
              ...hEntry,
              Name: newName,
              Institution: newInstitution,
              Category: newCategory,
            },
          });
        }
      }
      const todayStr = today();
      let adjDate = todayStr;
      if (props.month < todayStr.slice(0, 7)) {
        const [y, m] = props.month.split("-").map(Number);
        const lastDay = new Date(y, m, 0).getDate();
        adjDate = `${props.month}-${String(lastDay).padStart(2, "0")}`;
      }
      for (const hEntry of history) {
        if (hEntry.Date && hEntry.Date > adjDate && hEntry.Date <= todayStr) {
          adjDate = hEntry.Date;
        }
      }
      const appliedDelta = newApplied - origApplied;
      if (appliedDelta !== 0n) {
        await api("savePortfolio", {
          profile: props.profile,
          month: props.month,
          entry: {
            ID: requestId(),
            Kind: appliedDelta > 0n ? "deposit" : "withdraw",
            Name: newName,
            Institution: newInstitution,
            Category: newCategory,
            Date: adjDate,
            Amount: String(appliedDelta > 0n ? appliedDelta : -appliedDelta),
            Priority: 1,
            Completed: false,
            Focused: false,
          },
        });
      }
      if (newNet !== origNet + appliedDelta) {
        await api("savePortfolio", {
          profile: props.profile,
          month: props.month,
          entry: {
            ID: requestId(),
            Kind: "net",
            Name: newName,
            Institution: newInstitution,
            Category: newCategory,
            Date: adjDate,
            Amount: String(newNet),
            Priority: 1,
            Completed: false,
            Focused: false,
          },
        });
      }
      emit("saved", props.month);
      dialog.value?.close();
      return;
    }
    const {
      editing,
      create,
      createTab,
      holdingKey,
      customInstitution,
      ...entry
    } = draft.value;
    if (create && createTab === "entry" && !props.book.holdings.length) {
      throw Error("Cadastre um investimento antes de registrar lançamentos.");
    }
    if (entry.Kind === "reserve") entry.Amount = "0";
    else {
      const parsed = parseMoneyInput(entry.Amount, {
        allowZero: entry.Kind === "net",
      });
      if (!parsed.ok) throw Error(parsed.error);
      entry.Amount = parsed.cents;
      entry.Name = String(entry.Name || "").trim();
      if (entry.Kind !== "goal") {
        entry.Institution =
          create && createTab === "entry"
            ? String(entry.Institution || "").trim()
            : resolveDraftInstitution();
      }
    }
    await api("savePortfolio", {
      profile: props.profile,
      month: props.month,
      entry,
    });
    emit(
      "saved",
      ["deposit", "withdraw", "net"].includes(entry.Kind) &&
        entry.Date.slice(0, 7) > props.month
        ? entry.Date.slice(0, 7)
        : props.month,
    );
    if (create && keepAdding.value) {
      if (createTab === "entry") {
        draft.value = {
          ...draft.value,
          create: true,
          createTab: "entry",
          holdingKey,
          ID: requestId(),
          Date: today(),
          Amount: "",
          editing: false,
        };
      } else {
        const smart = currentSmartDefaults(entry);
        const sameKind = entry.Kind;
        const inst =
          sameKind === "deposit"
            ? matchInstitutionOption(smart.depositInstitution)
            : { select: "", custom: "" };
        draft.value = {
          create: true,
          createTab: sameKind,
          holdingKey: props.book.holdings[0]?.key || "",
          Kind: sameKind,
          ID: requestId(),
          Name: "",
          Institution: inst.select,
          customInstitution: inst.custom,
          Category:
            sameKind === "goal" ? smart.goalCategory : smart.depositCategory,
          Date: today(),
          Amount: "",
          Priority: sameKind === "goal" ? smart.goalPriority : 1,
          Completed: false,
          Focused: false,
          Months: props.months,
          editing: false,
        };
      }
      nextTick(() =>
        dialog.value
          ?.querySelector<HTMLInputElement>("input[required]")
          ?.focus({ preventScroll: true }),
      );
    } else {
      dialog.value?.close();
    }
  } catch (e) {
    error.value = e;
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <ErrorCard
    v-if="pageError"
    :error="pageError"
    variant="banner"
    dismissible
    @dismiss="pageError = null"
  />
  <ExpenseTrend
    :items="book.trend"
    :month="month"
    :busy="busy"
    :investment="true"
    @select="emit('select', $event)"
  />
  <section class="expense-list investments">
    <h2>Registro de investimentos</h2>
    <div v-if="!book.holdings.length" class="empty-state">
      <p class="empty-state__title">Nenhum investimento registrado ainda</p>
      <p class="empty-state__desc">
        Cadastre suas aplicações (CDB, poupança, Tesouro ou fundos) para acompanhar a evolução e o progresso dos seus objetivos.
      </p>
      <button
        v-if="edit"
        type="button"
        class="primary empty-state__cta"
        @click="open('deposit')"
      >
        Cadastrar primeiro investimento
      </button>
    </div>
    <div v-else class="table-wrap">
      <table>
      <thead>
        <tr>
          <SortTh label="Investimento" column="name" type="text" :sort="holdingSort" @sort="(c: string, t: SortType) => toggleSort(holdingSort, c, t)" />
          <SortTh label="Instituição" column="institution" type="text" :sort="holdingSort" @sort="(c: string, t: SortType) => toggleSort(holdingSort, c, t)" />
          <SortTh label="Categoria" column="category" type="text" :sort="holdingSort" @sort="(c: string, t: SortType) => toggleSort(holdingSort, c, t)" />
          <SortTh label="Valor aplicado" column="applied" type="number" :sort="holdingSort" @sort="(c: string, t: SortType) => toggleSort(holdingSort, c, t)" />
          <SortTh label="Valor líquido" column="amount" type="number" :sort="holdingSort" @sort="(c: string, t: SortType) => toggleSort(holdingSort, c, t)" />
          <th v-if="edit || remove">Ações</th>
        </tr>
      </thead>
      <tbody>
        <template v-for="h in sortedHoldings" :key="h.key">
          <tr :class="{ editable: edit }" @dblclick="editHolding(h)">
            <td data-label="Investimento">
              <button
                class="plain"
                @dblclick.stop
                :aria-expanded="expanded === h.key"
                @click="expanded = expanded === h.key ? '' : h.key"
              >
                <ChevronRight :size="16" />{{ h.name }}
              </button>
            </td>
            <td data-label="Instituição">{{ h.institution }}</td>
            <td data-label="Categoria">{{ labels[h.category] }}</td>
            <td data-label="Valor aplicado">{{ money(String(h.applied)) }}</td>
            <td data-label="Valor líquido">{{ money(String(h.amount)) }}</td>
            <td v-if="edit || remove" data-label="Ações" class="actions-cell" @dblclick.stop>
              <span class="row-actions">
                <button
                  v-if="edit"
                  type="button"
                  :aria-label="'Aplicar em ' + h.name"
                  title="Aplicar"
                  @click.stop="open('deposit', h)"
                >
                  <PlusCircle :size="17" />
                </button>
                <button
                  v-if="edit"
                  type="button"
                  :aria-label="'Retirar de ' + h.name"
                  title="Retirar"
                  @click.stop="open('withdraw', h)"
                >
                  <MinusCircle :size="17" />
                </button>
                <button
                  v-if="edit"
                  type="button"
                  :aria-label="'Atualizar valor líquido de ' + h.name"
                  title="Atualizar valor líquido"
                  @click.stop="open('net', h)"
                >
                  <RefreshCw :size="16" />
                </button>
                <RowActions
                  :name="h.name"
                  :edit="edit"
                  :remove="remove"
                  @edit="editHolding(h)"
                  @remove="
                    removeItems(
                      h.name,
                      h.history.map((e) => e.ID),
                      'este investimento até o mês selecionado',
                    )
                  "
                />
              </span>
            </td>
          </tr>
          <tr v-if="expanded === h.key">
            <td :colspan="edit || remove ? 6 : 5" class="history">
              <div class="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <SortTh label="Data" column="date" type="date" :sort="historySort" @sort="(c: string, t: SortType) => toggleSort(historySort, c, t)" />
                      <SortTh label="Tipo" column="kind" type="text" :sort="historySort" @sort="(c: string, t: SortType) => toggleSort(historySort, c, t)" />
                      <SortTh label="Valor" column="amount" type="number" :sort="historySort" @sort="(c: string, t: SortType) => toggleSort(historySort, c, t)" />
                      <th v-if="edit || remove">Ações</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="e in sortedHistory(h.history)" :key="e.ID">
                      <td data-label="Data">
                        {{ e.Date.split("-").reverse().join("/") }}
                      </td>
                      <td data-label="Tipo">
                        {{
                          e.Kind === "net"
                            ? "Valor líquido"
                            : e.Kind === "withdraw"
                              ? "Retirada"
                              : "Aplicação"
                        }}
                      </td>
                      <td data-label="Valor">{{ money(e.Amount) }}</td>
                      <td v-if="edit || remove" data-label="Ações" class="actions-cell" @dblclick.stop>
                        <RowActions
                          :name="
                            (e.Kind === 'net'
                              ? 'valor líquido '
                              : e.Kind === 'withdraw'
                                ? 'retirada '
                                : 'aplicação ') + e.Date
                          "
                          :edit="edit"
                          :remove="remove"
                          @edit="open(e.Kind, e)"
                          @remove="removeItems(e.Name, [e.ID], 'este registro')"
                        />
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </td>
          </tr>
        </template>
      </tbody>
      </table>
    </div>
  </section>
  <section id="invest-goals" class="expense-list investments">
    <div class="card-head">
      <h2>Objetivos</h2>
    </div>
    <div class="table-wrap">
      <table>
      <thead>
        <tr>
          <SortTh label="Objetivo" column="name" type="text" :sort="goalSort" @sort="(c: string, t: SortType) => toggleSort(goalSort, c, t)" />
          <SortTh label="Categoria" column="category" type="text" :sort="goalSort" @sort="(c: string, t: SortType) => toggleSort(goalSort, c, t)" />
          <SortTh label="Prioridade" column="priority" type="number" :sort="goalSort" @sort="(c: string, t: SortType) => toggleSort(goalSort, c, t)" />
          <SortTh label="Valor necessário" column="target" type="number" :sort="goalSort" @sort="(c: string, t: SortType) => toggleSort(goalSort, c, t)" />
          <SortTh label="Valor disponível" column="available" type="number" :sort="goalSort" @sort="(c: string, t: SortType) => toggleSort(goalSort, c, t)" />
          <SortTh label="Progresso" column="percent" type="number" :sort="goalSort" @sort="(c: string, t: SortType) => toggleSort(goalSort, c, t)" />
          <th v-if="edit || remove">Ações</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="g in sortedGoals"
          :key="g.ID"
          :class="{ editable: edit, 'goal-done': g.done }"
          @dblclick="edit && open(g.Kind, g)"
        >
          <td data-label="Objetivo">
            <span :class="{ 'goal-name-done': g.done }">{{ g.Name }}</span>
            <small v-if="g.Kind === 'reserve'"
              >Cobertura de {{ months }} meses</small
            >
          </td>
          <td data-label="Categoria">{{ labels[g.Category] }}</td>
          <td data-label="Prioridade">{{ g.Priority }}</td>
          <td data-label="Valor necessário">
            {{ BigInt(g.target) > 0n ? money(g.target) : "—" }}
          </td>
          <td data-label="Valor disponível">{{ money(g.available) }}</td>
          <td data-label="Progresso">
            <div class="progress">
              <div style="display: flex; align-items: center; gap: 8px">
                <progress
                  :value="g.percent"
                  max="100"
                  :aria-label="g.Name"
                  style="flex: 1; min-width: 80px"
                />
                <b>{{ g.percent }}%</b>
              </div>
              <small
                v-if="g.status"
                :class="{
                  done: g.done || g.ready,
                  focus: g.focused && !g.done && !g.ready,
                }"
              >
                <CheckCircle2
                  v-if="g.done || g.ready"
                  :size="13"
                  style="vertical-align: -2px; margin-right: 4px"
                /><Target
                  v-else-if="g.focused"
                  :size="13"
                  style="vertical-align: -2px; margin-right: 4px"
                />{{ g.status }}
              </small>
            </div>
          </td>
          <td v-if="edit || remove" data-label="Ações" class="actions-cell" @dblclick.stop>
            <span class="row-actions">
              <button
                v-if="edit && g.Kind !== 'reserve' && !g.Completed"
                type="button"
                class="goal-focus"
                :class="{ active: g.focused }"
                :disabled="g.focused"
                :aria-pressed="g.focused"
                :aria-label="
                  g.focused
                    ? g.Name + ' já é o foco atual'
                    : 'Definir ' + g.Name + ' como foco atual'
                "
                :title="
                  g.focused
                    ? 'Foco atual nesta categoria'
                    : 'Definir como foco atual'
                "
                @click.stop="requestFocus(g)"
              >
                <Target :size="17" />
              </button>
              <button
                v-if="edit && g.Kind !== 'reserve'"
                type="button"
                class="goal-check"
                :class="{ active: g.done }"
                :aria-pressed="Boolean(g.Completed)"
                :aria-label="
                  g.Completed
                    ? 'Desmarcar conclusão de ' + g.Name
                    : 'Marcar ' + g.Name + ' como concluído ou comprado'
                "
                :title="
                  g.Completed
                    ? 'Desmarcar concluído'
                    : 'Marcar como concluído / comprado'
                "
                @click.stop="toggleGoalDone(g)"
              >
                <CheckCircle2 :size="17" />
              </button>
              <RowActions
                :name="g.Name"
                :edit="edit"
                :remove="remove && g.Kind !== 'reserve'"
                @edit="open(g.Kind, g)"
                @remove="removeItems(g.Name, [g.ID], 'este objetivo')"
              />
            </span>
          </td>
        </tr>
      </tbody>
      </table>
    </div>
    <div v-if="edit && book.goals.length <= 1" class="empty-state">
      <p class="empty-state__title">Quer planejar uma viagem, reforma ou compra?</p>
      <p class="empty-state__desc">
        Além da Reserva de emergência automática, você pode criar objetivos próprios e acompanhar quanto falta para alcançar cada um.
      </p>
      <button type="button" class="empty-state__cta" @click="open('goal')">
        Criar primeiro objetivo
      </button>
    </div>
    <small
      >O saldo de cada categoria atende primeiro à prioridade 1. A estimativa
      usa a média mensal dos aportes, incluindo meses sem aporte, sem projetar
      rendimentos.</small
    >
  </section>
  <DeleteDialog ref="deletion" />
  <dialog
    ref="dialog"
    v-dismiss="() => ({ ...draft, Kind: undefined })"
    class="editor"
    aria-labelledby="invest-title"
    @cancel="saving && $event.preventDefault()"
  >
    <form novalidate @submit.prevent="submit">
      <h2 id="invest-title">
        {{
          draft.create
            ? "Novo"
            : draft.Kind === "goal" && draft.editing
              ? "Editar objetivo"
              : draft.editing && draft.Kind === "deposit"
                ? "Editar investimento"
                : draft.editing && draft.Kind === "net"
                  ? "Editar saldo l\u00edquido"
                  : titles[draft.Kind]
        }}
      </h2>
      <div
        v-if="draft.create"
        class="new-kind three"
        role="group"
        aria-label="Tipo de cadastro"
      >
        <button
          v-for="tab in ['deposit', 'goal', 'entry']"
          :key="tab"
          type="button"
          :aria-pressed="draft.createTab === tab"
          @click="switchCreateKind(tab)"
        >
          {{ titles[tab] }}
        </button>
      </div>
      <template v-if="draft.Kind === 'reserve'">
        <label
          >Meses de cobertura<input
            type="number"
            required
            min="1"
            max="1200"
            v-model.number="draft.Months"
            :aria-invalid="Boolean(fieldErrors.Months)"
            :aria-describedby="fieldErrors.Months ? 'inv-months-err' : undefined"
            @input="clearField('Months')"
          /><FieldError id="inv-months-err" :message="fieldErrors.Months"
        /></label>
        <p>
          O cálculo usa os gastos essenciais do mês ou, se houver plano revisado, o valor de essenciais previsto para
          {{ month.slice(5) }}/{{ month.slice(0, 4) }}.
        </p>
      </template>
      <template v-else-if="draft.Kind === 'holding'">
        <label
          ><span>Nome <b aria-hidden="true">*</b></span
          ><input
            required
            maxlength="90"
            v-model="draft.Name"
            placeholder="Ex. CDB liquidez diária"
            :aria-invalid="Boolean(fieldErrors.Name)"
            :aria-describedby="fieldErrors.Name ? 'inv-h-name-err' : undefined"
            @input="clearField('Name')"
          /><FieldError id="inv-h-name-err" :message="fieldErrors.Name"
        /></label>
        <label :class="{ 'is-invalid': Boolean(fieldErrors.Institution) }"
          ><span>Instituição <b aria-hidden="true">*</b></span
          ><AppSelect
            v-model="draft.Institution"
            aria-label="Instituição"
            :searchable="true"
            search-placeholder="Pesquisar instituição…"
            :options="institutionSelectOptions"
            @update:model-value="clearField('Institution'); clearField('customInstitution')"
          /><FieldError id="inv-h-inst-err" :message="fieldErrors.Institution"
        /></label>
        <label v-if="draft.Institution === CUSTOM_INSTITUTION"
          ><span>Nova instituição <b aria-hidden="true">*</b></span
          ><input
            required
            maxlength="90"
            v-model="draft.customInstitution"
            placeholder="Ex. Mercado Pago"
            :aria-invalid="Boolean(fieldErrors.customInstitution)"
            :aria-describedby="fieldErrors.customInstitution ? 'inv-h-cinst-err' : undefined"
            @input="clearField('customInstitution')"
          /><FieldError id="inv-h-cinst-err" :message="fieldErrors.customInstitution"
        /></label>
        <label :class="{ 'is-invalid': Boolean(fieldErrors.Category) }"
          ><span>Categoria <b aria-hidden="true">*</b></span
          ><AppSelect
            v-model="draft.Category"
            aria-label="Categoria"
            :options="
              Object.entries(labels).map(([value, label]) => ({
                value,
                label,
              }))
            "
            @update:model-value="clearField('Category')"
          /><FieldError id="inv-h-cat-err" :message="fieldErrors.Category"
        /></label>
        <label
          ><span>Valor aplicado em R$ <b aria-hidden="true">*</b></span
          ><input
            inputmode="decimal"
            required
            v-model="draft.Applied"
            placeholder="0,00"
            :aria-invalid="Boolean(fieldErrors.Applied)"
            :aria-describedby="fieldErrors.Applied ? 'inv-h-applied-err' : undefined"
            @input="clearField('Applied')"
          /><FieldError id="inv-h-applied-err" :message="fieldErrors.Applied"
        /></label>
        <label
          ><span>Valor líquido em R$ <b aria-hidden="true">*</b></span
          ><input
            inputmode="decimal"
            required
            v-model="draft.Net"
            placeholder="0,00"
            :aria-invalid="Boolean(fieldErrors.Net)"
            :aria-describedby="fieldErrors.Net ? 'inv-h-net-err' : undefined"
            @input="clearField('Net')"
          /><FieldError id="inv-h-net-err" :message="fieldErrors.Net"
        /></label>
        <small
          >Ajusta o cadastro e os valores atuais deste investimento até o mês
          selecionado, preservando o histórico de movimentações.</small
        >
      </template>
      <template v-else-if="draft.create && draft.createTab === 'entry'">
        <p v-if="!book.holdings.length">
          Cadastre primeiro um investimento para registrar aplicações, retiradas ou atualizações de liquidez.
        </p>
        <template v-else>
          <label :class="{ 'is-invalid': Boolean(fieldErrors.holdingKey) }"
            ><span>Investimento <b aria-hidden="true">*</b></span
            ><AppSelect
              :model-value="draft.holdingKey"
              @update:model-value="syncEntryHolding(String($event)); clearField('holdingKey')"
              aria-label="Investimento"
              :options="entryHoldingOptions"
            /><FieldError id="inv-e-hold-err" :message="fieldErrors.holdingKey"
          /></label>
          <label
            ><span>Tipo de lançamento <b aria-hidden="true">*</b></span
            ><AppSelect
              v-model="draft.Kind"
              aria-label="Tipo de lançamento"
              :options="entryTypeOptions"
          /></label>
          <label
            ><span>Data <b aria-hidden="true">*</b></span
            ><input
              type="date"
              required
              :max="today()"
              v-model="draft.Date"
              :aria-invalid="Boolean(fieldErrors.Date)"
              :aria-describedby="fieldErrors.Date ? 'inv-e-date-err' : undefined"
              @input="clearField('Date')"
            /><FieldError id="inv-e-date-err" :message="fieldErrors.Date"
          /></label>
          <label
            ><span
              >{{
                draft.Kind === "net"
                  ? "Valor líquido total em R$"
                  : draft.Kind === "withdraw"
                    ? "Valor retirado em R$"
                    : "Valor aplicado em R$"
              }}
              <b aria-hidden="true">*</b></span
            ><input
              inputmode="decimal"
              required
              v-model="draft.Amount"
              placeholder="0,00"
              :aria-invalid="Boolean(fieldErrors.Amount)"
              :aria-describedby="fieldErrors.Amount ? 'inv-e-amt-err' : undefined"
              @input="clearField('Amount')"
            /><FieldError id="inv-e-amt-err" :message="fieldErrors.Amount"
          /></label>
          <small v-if="draft.Kind === 'net'"
            >Informe o valor líquido total disponível para resgate nessa data.
            Ele atualiza o saldo líquido deste investimento.</small
          >
          <small v-else-if="draft.Kind === 'withdraw'"
            >Registra uma retirada deste investimento, abatendo o valor aplicado
            e o valor líquido.</small
          >
          <small v-else
            >Registra uma nova aplicação e soma ao valor aplicado e ao valor
            líquido deste investimento.</small
          >
        </template>
      </template>
      <template v-else>
        <template v-if="draft.Kind !== 'net'">
          <label
            ><span>Nome <b aria-hidden="true">*</b></span
            ><input
              required
              maxlength="90"
              v-model="draft.Name"
              :placeholder="
                draft.Kind === 'goal' ? 'Ex. Viagem' : 'Ex. CDB liquidez diária'
              "
              :aria-invalid="Boolean(fieldErrors.Name)"
              :aria-describedby="fieldErrors.Name ? 'inv-name-err' : undefined"
              @input="clearField('Name')"
            /><FieldError id="inv-name-err" :message="fieldErrors.Name"
          /></label>
          <template v-if="draft.Kind !== 'goal'">
            <label :class="{ 'is-invalid': Boolean(fieldErrors.Institution) }"
              ><span>Instituição <b aria-hidden="true">*</b></span
              ><AppSelect
                v-model="draft.Institution"
                aria-label="Instituição"
                :searchable="true"
                search-placeholder="Pesquisar instituição…"
                :options="institutionSelectOptions"
                @update:model-value="clearField('Institution'); clearField('customInstitution')"
              /><FieldError id="inv-inst-err" :message="fieldErrors.Institution"
            /></label>
            <label v-if="draft.Institution === CUSTOM_INSTITUTION"
              ><span>Nova instituição <b aria-hidden="true">*</b></span
              ><input
                required
                maxlength="90"
                v-model="draft.customInstitution"
                placeholder="Ex. Mercado Pago"
                :aria-invalid="Boolean(fieldErrors.customInstitution)"
                :aria-describedby="fieldErrors.customInstitution ? 'inv-cinst-err' : undefined"
                @input="clearField('customInstitution')"
              /><FieldError id="inv-cinst-err" :message="fieldErrors.customInstitution"
            /></label>
          </template>
          <label :class="{ 'is-invalid': Boolean(fieldErrors.Category) }"
            ><span>Categoria <b aria-hidden="true">*</b></span
            ><AppSelect
              v-model="draft.Category"
              aria-label="Categoria"
              :options="
                Object.entries(categoryOptions).map(([value, label]) => ({
                  value,
                  label,
                }))
              "
              @update:model-value="clearField('Category')"
            /><FieldError id="inv-cat-err" :message="fieldErrors.Category"
          /></label>
          <label v-if="draft.Kind === 'goal'"
            >Prioridade<AppSelect
              v-model="draft.Priority"
              aria-label="Prioridade"
              :options="[
                { value: 1, label: '1 · Máxima' },
                { value: 2, label: '2 · Média' },
                { value: 3, label: '3 · Baixa' },
              ]"
          /></label>
        </template>
        <p v-else>{{ draft.Name }} · {{ draft.Institution }}</p>
        <label v-if="draft.Kind !== 'goal'"
          >{{
            draft.Kind === "deposit"
              ? "Data de aplicação"
              : draft.Kind === "withdraw"
                ? "Data de retirada"
                : "Data"
          }}<input
            type="date"
            required
            :max="today()"
            v-model="draft.Date"
            :aria-invalid="Boolean(fieldErrors.Date)"
            :aria-describedby="fieldErrors.Date ? 'inv-date-err' : undefined"
            @input="clearField('Date')"
          /><FieldError id="inv-date-err" :message="fieldErrors.Date"
        /></label>
        <label
          ><span
            >{{
              draft.Kind === "net"
                ? "Valor líquido em R$"
                : draft.Kind === "withdraw"
                  ? "Valor retirado em R$"
                  : draft.Kind === "deposit"
                    ? "Valor aplicado em R$"
                    : draft.Kind === "goal"
                      ? "Valor necessário em R$"
                      : "Valor em R$"
            }}
            <b aria-hidden="true">*</b></span
          ><input
            inputmode="decimal"
            required
            v-model="draft.Amount"
            placeholder="0,00"
            :aria-invalid="Boolean(fieldErrors.Amount)"
            :aria-describedby="fieldErrors.Amount ? 'inv-amt-err' : undefined"
            @input="clearField('Amount')"
          /><FieldError id="inv-amt-err" :message="fieldErrors.Amount"
        /></label>
        <small v-if="draft.Kind === 'net'"
          >Digite quanto você conseguiria resgatar hoje já descontando impostos
          e taxas. Isso atualiza o valor líquido deste investimento.</small
        >
        <small v-if="draft.Kind === 'withdraw'"
          >Registra uma retirada deste investimento e desconta do valor aplicado
          e do valor líquido.</small
        >
        <small v-if="draft.Kind === 'deposit'"
          >Aplicações com o mesmo nome, instituição e categoria aparecem juntas.
          Registrar aqui não tira dinheiro das suas contas.</small
        >
      </template>
      <ErrorCard v-if="error" :error="error" variant="inline" />
      <div class="bar">
        <label v-if="draft.create" class="keep-adding">
          <input type="checkbox" v-model="keepAdding" />
          <span>Continuar salvando</span>
        </label>
        <button
          type="button"
          v-if="remove && draft.editing && draft.Kind !== 'reserve'"
          class="remove"
          @click="
            draft.Kind === 'holding'
              ? removeItems(
                  draft.Name,
                  (draft.history || []).map((e: any) => e.ID),
                  'este investimento até o mês selecionado',
                )
              : removeItems(
                  draft.Name,
                  [draft.ID],
                  draft.Kind === 'goal' ? 'este objetivo' : 'este registro',
                )
          "
        >
          Excluir
        </button>
        <button
          type="button"
          :disabled="saving"
          @click="dialog?.requestClose()"
        >
          Cancelar</button
        ><button class="primary" :disabled="saving">
          <Loader2 v-if="saving" :size="15" class="spin" aria-hidden="true" />
          Salvar
        </button>
      </div>
    </form>
  </dialog>
</template>
<style scoped>
.investments small {
  display: block;
  color: var(--muted);
  font-size: 0.8rem;
  margin-top: 6px;
  font-weight: 400;
}
.investments > small {
  margin-top: 16px;
}
.investments .plain {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px 6px 8px;
  min-height: 32px;
  border: 1px solid transparent;
  border-radius: var(--radius-item);
  background: transparent;
  color: var(--green);
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s var(--ease-out), background-color 0.15s var(--ease-out);
}
.investments .plain:hover,
.investments .plain:focus-visible {
  border-color: var(--green);
  background: color-mix(in srgb, var(--green) 6%, transparent);
  outline: none;
}
.investments .plain svg {
  transform: rotate(0deg);
  transition: transform 0.16s ease;
  flex-shrink: 0;
}
.plain[aria-expanded="true"] svg {
  transform: rotate(90deg);
}
.history {
  background: var(--surface-alt);
}
tr.goal-done {
  background: var(--surface-alt);
  opacity: 0.78;
}
.goal-name-done {
  text-decoration: line-through;
  color: var(--muted);
}
.goal-check.active,
.goal-focus.active {
  color: var(--green);
}
.goal-focus:disabled {
  opacity: 1;
  cursor: default;
}
.history > div,
.progress,
progress {
  width: 100%;
}
progress {
  display: block;
  height: 9px;
  accent-color: var(--green);
  margin-top: 5px;
}
.success {
  display: flex;
  align-items: center;
  gap: 8px;
  background: var(--soft);
  padding: 12px;
  border-radius: var(--radius-control);
  margin-top: 16px;
}
.success,
.investments .done,
.investments .focus {
  color: var(--green);
  font-weight: 600;
}
.investments .card-head {
  flex-wrap: wrap;
}
.new-kind {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  margin-bottom: 12px;
}
.new-kind.three {
  grid-template-columns: repeat(3, 1fr);
}
.new-kind button {
  border: 1px solid var(--divider);
  background: var(--surface-alt, transparent);
  color: var(--text);
  font-weight: 500;
}
.new-kind button[aria-pressed="true"] {
  background: var(--green);
  border-color: var(--green);
  color: var(--on-primary);
  font-weight: 600;
}
.bar .keep-adding {
  display: inline-flex;
  flex-direction: row;
  align-items: center;
  gap: 8px;
  margin-right: auto;
  font-size: 0.875rem;
  font-weight: 500;
  color: var(--muted);
  cursor: pointer;
  user-select: none;
}
.bar .keep-adding input[type="checkbox"] {
  width: 16px;
  height: 16px;
  margin: 0;
  accent-color: var(--green);
  cursor: pointer;
}
@media (max-width: 767px) {
  .progress {
    text-align: left;
    flex: 1 1 100%;
  }
  .investments td[data-label="Progresso"] {
    flex-direction: column;
    align-items: stretch;
  }
}
</style>

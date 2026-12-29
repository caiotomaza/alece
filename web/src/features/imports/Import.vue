<script setup lang="ts">
import { ref, reactive, computed, watch, nextTick, onMounted, onBeforeUnmount } from "vue";
import {
  UploadCloud,
  FileText,
  X,
  Lock,
  Loader2,
  CheckCircle2,
  AlertCircle,
  Sparkles,
  RotateCcw,
  RefreshCw,
  Split,
  Plus,
  Trash2,
  FolderOpen,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  Calendar,
  Unlink,
  Search,
} from "lucide-vue-next";
import { apiFetch, money, signedMoney } from "../../finance";
import { AppError } from "../../lib/errors";
import AppSelect from "../../components/AppSelect.vue";
import ErrorCard from "../../components/ErrorCard.vue";
import SortTh from "../../components/SortTh.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "../../lib/tableSort";

type Row = Record<string, any>;
type FileResult = {
  file_name: string;
  file_sha256: string;
  status: "ok" | "password_required" | "error";
  bank: string;
  record_count: number;
  error?: string;
};
type ReviewItem = {
  id: string;
  file_name: string;
  file_sha256: string;
  record_number: number;
  bank: string;
  effective_date: string;
  month: string;
  description: string;
  payment_method?: string;
  amount_cents: string;
  merchant_key: string;
  target_type: string;
  target_name: string;
  category: string;
  account_id: string;
  confidence: "high" | "medium" | "low";
  reason: string;
  already_imported: boolean;
  selected: boolean;
  ungrouped?: boolean;
  base_group_key?: string;
};
type ReviewGroup = {
  key: string;
  items: ReviewItem[];
  primary: ReviewItem;
  count: number;
  totalCents: string;
  dateLabel: string;
  banksLabel: string;
  paymentLabel: string;
  allSelected: boolean;
  allAlreadyImported: boolean;
  anyModified: boolean;
  needsReview: boolean;
  worstConfidence: "low" | "medium" | "high";
};

type AnalysisSummary = {
  id: string;
  seq: number;
  status: "draft" | "applied" | string;
  file_count: number;
  item_count: number;
  applied_count: number;
  months_label: string;
  file_names: string[];
  created_at: string;
  updated_at: string;
};

const props = defineProps<{
  data: Row;
  profile: string;
  month: string;
  inline?: boolean;
}>();
const emit = defineEmits<{ applied: []; close: [] }>();

const dialog = ref<HTMLDialogElement | null>(null);
const step = ref<"analyses" | "upload" | "analyzing" | "review">("upload");
const analysesList = ref<AnalysisSummary[]>([]);
const loadingAnalyses = ref(false);
const currentAnalysisId = ref("");
const currentAnalysisSeq = ref(0);
const currentAnalysisDate = ref("");
const currentAnalysisStatus = ref<"draft" | "applied">("draft");
const savingAnalysis = ref(false);
const draftDirty = ref(false);
const draftSavedAt = ref("");
type FileSourceKind = "auto" | "statement" | "invoice";
const FILE_SOURCE_OPTIONS: { value: FileSourceKind; label: string }[] = [
  { value: "auto", label: "Automático" },
  { value: "statement", label: "Extrato bancário" },
  { value: "invoice", label: "Fatura de cartão" },
];
const REVIEW_SOURCE_OPTIONS: { value: "all" | "statement" | "invoice"; label: string }[] = [
  { value: "all", label: "Todas as fontes" },
  { value: "statement", label: "Extrato bancário" },
  { value: "invoice", label: "Fatura de cartão" },
];
const files = ref<File[]>([]);
const defaultSourceKind = ref<FileSourceKind>("auto");
const fileSourceKinds = ref<Record<string, FileSourceKind>>({});
const reviewSourceFilter = ref<"all" | "statement" | "invoice">("all");
const pdfPassword = ref("");
const dragging = ref(false);
const fileInput = ref<HTMLInputElement>();
const busy = ref(false);
const applying = ref(false);
const progressStage = ref(0);
const showFilesSummary = ref(false);
const error = ref<unknown>(null);
const applyResult = ref<{
  applied: number;
  skipped: number;
  learned: number;
  expenses?: number;
  incomes?: number;
  investments?: number;
  applied_ids?: string[];
  errors?: string[];
} | null>(null);
type ItemSnapshot = {
  selected: boolean;
  target_type: string;
  target_name: string;
  category: string;
  account_id: string;
};
const fileResults = ref<FileResult[]>([]);
const items = ref<ReviewItem[]>([]);
const initialSnapshots = ref<Record<string, ItemSnapshot>>({});
const filterTab = ref<
  "all" | "review" | "expense" | "income" | "investment" | "ignored"
>("all");
const page = ref(0);
const pageSize = 25;
const CUSTOM_TARGET_VALUE = "__custom_target__";
const customNameGroupKey = ref<string | null>(null);
const expandedGroups = ref<Record<string, boolean>>({});

const progressStages = [
  "Enviando arquivos para análise local…",
  "Lendo PDFs, OFX, CSV e planilhas no seu computador…",
  "Deduplicando extratos e cruzando com despesas, rendas e investimentos…",
];

const targetTypeOptions = [
  { value: "expense", label: "Despesa" },
  { value: "income", label: "Renda" },
  { value: "cost_offset", label: "Ajuda de custo" },
  { value: "investment_deposit", label: "Aplicação (Inv.)" },
  { value: "investment_withdraw", label: "Resgate (Inv.)" },
  { value: "card_payment", label: "Pgto. fatura" },
  { value: "transfer", label: "Transferência" },
  { value: "ignore", label: "Ignorar" },
];

const expenseCategoryOptions = [
  { value: "Essential", label: "Essenciais" },
  { value: "Strategic", label: "Estratégicas" },
  { value: "Optional", label: "Discricionárias" },
  { value: "Unexpected", label: "Imprevisíveis" },
];

const investCategoryOptions = [
  { value: "Reserve", label: "Reserva" },
  { value: "Consumption", label: "Consumo planejado" },
  { value: "Assets", label: "Aquisição patrimonial" },
  { value: "Development", label: "Desenvolvimento" },
];

function normName(v: string): string {
  return String(v || "")
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9\s]/g, " ")
    .replace(/\bbanco\b/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

const rankedAccounts = computed<Row[]>(() => {
  const accs = Array.isArray(props.data?.accounts) ? [...props.data.accounts] : [];
  if (accs.length <= 1) return accs;
  const usage = new Map<string, number>();
  const trend = Array.isArray(props.data?.expenseTrend) ? props.data.expenseTrend : [];
  for (const r of trend) {
    const accName = normName(r?.Account || "");
    if (accName) usage.set(accName, (usage.get(accName) || 0) + 1);
  }
  const balMap = new Map<string, bigint>();
  const bals = Array.isArray(props.data?.balances?.accounts)
    ? props.data.balances.accounts
    : [];
  for (const b of bals) {
    if (b?.account_id && b?.amount_cents != null) {
      try {
        balMap.set(String(b.account_id), BigInt(String(b.amount_cents)));
      } catch {
        // ignore malformed balance
      }
    }
  }
  return accs.sort((a, b) => {
    const ua = usage.get(normName(a.name)) || 0;
    const ub = usage.get(normName(b.name)) || 0;
    if (ub !== ua) return ub - ua;
    const ba = balMap.get(String(a.id)) ?? 0n;
    const bb = balMap.get(String(b.id)) ?? 0n;
    if (bb !== ba) return bb > ba ? 1 : -1;
    return String(a.name || "").localeCompare(String(b.name || ""), "pt-BR");
  });
});

const accountOptions = computed(() =>
  rankedAccounts.value.map((a: Row) => ({
    value: a.id,
    label: a.name,
  })),
);

function resolveDefaultAccountId(bank?: string): string {
  const accs = rankedAccounts.value;
  if (!accs.length) return "";
  const nb = normName(bank || "");
  if (nb) {
    for (const acc of accs) {
      const na = normName(acc.name || "");
      const ni = normName(acc.institution || "");
      if ((na && (na.includes(nb) || nb.includes(na))) || (ni && (ni.includes(nb) || nb.includes(ni)))) {
        return String(acc.id);
      }
    }
  }
  return String(accs[0].id);
}

const knownExpenseCategories = computed(() => {
  const map = new Map<string, string>();
  const register = (rawName: unknown, rawCat: unknown) => {
    const key = normName(String(rawName || ""));
    const cat = String(rawCat || "").trim();
    if (!key || !cat) return;
    const prev = map.get(key);
    if (!prev || (prev === "Unexpected" && cat !== "Unexpected")) {
      map.set(key, cat);
    }
  };
  const expenseEntries = Array.isArray(props.data?.expenses?.entries)
    ? props.data.expenses.entries
    : Array.isArray(props.data?.expenses)
      ? props.data.expenses
      : [];
  for (const e of expenseEntries) {
    register(e?.expense?.name || e?.name, e?.expense?.category || e?.category);
  }
  const trendRows = Array.isArray(props.data?.expenseTrend)
    ? props.data.expenseTrend
    : [];
  for (const e of trendRows) {
    register(e?.Name, e?.Category);
  }
  return map;
});

const knownExpenseNames = computed(() => {
  const names = new Set<string>();
  const expenseEntries = Array.isArray(props.data?.expenses?.entries)
    ? props.data.expenses.entries
    : Array.isArray(props.data?.expenses)
      ? props.data.expenses
      : [];
  for (const e of expenseEntries) {
    const name = e?.expense?.name || e?.name;
    if (name) names.add(String(name));
  }
  const trendRows = Array.isArray(props.data?.expenseTrend)
    ? props.data.expenseTrend
    : [];
  for (const e of trendRows) if (e?.Name) names.add(String(e.Name));
  return [...names].sort((a, b) => a.localeCompare(b, "pt-BR"));
});

const knownIncomeNames = computed(() => {
  const names = new Set<string>();
  const incomeRows = Array.isArray(props.data?.incomeSchedules)
    ? props.data.incomeSchedules
    : [];
  for (const i of incomeRows) if (i?.name) names.add(String(i.name));
  return [...names].sort((a, b) => a.localeCompare(b, "pt-BR"));
});

const knownInvestmentCategories = computed(() => {
  const map = new Map<string, string>();
  const portfolioRows = Array.isArray(props.data?.portfolio)
    ? props.data.portfolio
    : [];
  for (const p of portfolioRows) {
    if (p?.Kind !== "goal" && p?.Name && p?.Category) {
      const key = normName(String(p.Name));
      if (key && !map.has(key)) map.set(key, String(p.Category));
    }
  }
  return map;
});

const knownInvestmentNames = computed(() => {
  const names = new Set<string>();
  const portfolioRows = Array.isArray(props.data?.portfolio)
    ? props.data.portfolio
    : [];
  for (const p of portfolioRows) {
    if (p?.Kind !== "goal" && p?.Name) names.add(String(p.Name));
  }
  return [...names].sort((a, b) => a.localeCompare(b, "pt-BR"));
});

function extractStatementName(description: string): string {
  let s = String(description || "").trim().replace(/\s+/g, " ");
  const prefixes = [
    /^PAGAMENTO\s+DE\s+PIX\s+QR\s+CODE\s+/i,
    /^PAGAMENTO\s+PIX\s+/i,
    /^PIX\s+(?:ENVIADO|RECEBIDO|TRANSF(?:ERENCIA)?|QRCODE|QR\s+CODE)\s*[-–:]?\s*/i,
    /^COMPRA\s+(?:NO\s+)?(?:DEBITO|CREDITO|CARTAO)\s*[-–:]?\s*/i,
    /^DEBITO\s+AUTOMATICO\s*[-–:]?\s*/i,
    /^TRANSFERENCIA\s+(?:ENVIADA|RECEBIDA|PIX)?\s*[-–:]?\s*/i,
    /^(?:TED|DOC)\s+(?:ENVIADA?|RECEBIDA?)?\s*[-–:]?\s*/i,
  ];
  for (const rx of prefixes) {
    const cleaned = s.replace(rx, "").trim();
    if (cleaned.length >= 2) {
      s = cleaned;
      break;
    }
  }
  return s;
}

const offsetTargetOptions = computed(() => {
  const opts: Array<{ value: string; label: string }> = [];
  const importTotals = new Map<string, { name: string; total: bigint }>();
  for (const it of items.value) {
    if (it.target_type !== "expense") continue;
    const name = String(it.target_name || it.description || "").trim();
    if (!name) continue;
    const key = normName(name);
    let cents = 0n;
    try {
      cents = BigInt(it.amount_cents || "0");
    } catch {
      cents = 0n;
    }
    const abs = cents < 0n ? -cents : cents;
    const prev = importTotals.get(key);
    if (prev) {
      prev.total += abs;
    } else {
      importTotals.set(key, { name, total: abs });
    }
  }
  const seen = new Set<string>();
  for (const [key, entry] of importTotals.entries()) {
    seen.add(key);
    opts.push({
      value: entry.name,
      label: `${entry.name} · ${money(entry.total.toString())}`,
    });
  }
  for (const expName of knownExpenseNames.value) {
    const trimmed = String(expName || "").trim();
    if (!trimmed) continue;
    const key = normName(trimmed);
    if (seen.has(key)) continue;
    seen.add(key);
    opts.push({
      value: trimmed,
      label: `${trimmed} (cadastrada)`,
    });
  }
  return opts;
});

const offsetsByTargetName = computed(() => {
  const map = new Map<string, bigint>();
  for (const it of items.value) {
    if (!it.selected || it.target_type !== "cost_offset") continue;
    const key = normName(it.target_name);
    if (!key) continue;
    let cents = 0n;
    try {
      cents = BigInt(it.amount_cents || "0");
    } catch {
      cents = 0n;
    }
    const abs = cents < 0n ? -cents : cents;
    map.set(key, (map.get(key) ?? 0n) + abs);
  }
  return map;
});

function groupOffsetInfo(g: ReviewGroup): { offset: bigint; net: bigint } | null {
  if (g.primary.target_type !== "expense") return null;
  const off = offsetsByTargetName.value.get(normName(g.primary.target_name));
  if (!off || off <= 0n) return null;
  let total = 0n;
  try {
    total = BigInt(g.totalCents || "0");
  } catch {
    total = 0n;
  }
  const absTotal = total < 0n ? -total : total;
  const applied = off > absTotal ? absTotal : off;
  return { offset: applied, net: absTotal - applied };
}

function targetOptionsForItem(it: ReviewItem): Array<{ value: string; label: string }> {
  if (it.target_type === "cost_offset") {
    return offsetTargetOptions.value;
  }
  const opts: Array<{ value: string; label: string }> = [];
  const seen = new Set<string>();
  const push = (val: string) => {
    const trimmed = String(val || "").trim();
    if (!trimmed) return;
    const key = normName(trimmed);
    if (seen.has(key)) return;
    seen.add(key);
    opts.push({ value: trimmed, label: trimmed });
  };

  push(it.target_name);
  push(extractStatementName(it.description));

  let pool: string[] = [];
  if (it.target_type === "expense") {
    pool = knownExpenseNames.value;
  } else if (it.target_type === "income") {
    pool = knownIncomeNames.value;
  } else if (
    it.target_type === "investment_deposit" ||
    it.target_type === "investment_withdraw"
  ) {
    pool = knownInvestmentNames.value;
  }
  for (const name of pool) push(name);

  opts.push({ value: CUSTOM_TARGET_VALUE, label: "Personalizar nome…" });
  return opts;
}

function toggleGroupExpand(key: string) {
  expandedGroups.value[key] = !expandedGroups.value[key];
}

function toggleGroupSelected(g: ReviewGroup, checked: boolean) {
  for (const it of g.items) {
    if (
      it.target_type !== "ignore" &&
      it.target_type !== "transfer" &&
      it.target_type !== "card_payment"
    ) {
      it.selected = checked;
    }
  }
}

function onGroupTypeChange(g: ReviewGroup, val: string) {
  customNameGroupKey.value = null;
  const splitCostOffset = val === "cost_offset" && g.items.length > 1;
  for (const it of g.items) {
    it.target_type = val;
    if (splitCostOffset) {
      it.ungrouped = true;
    }
    onTypeChange(it);
  }
}

type SplitDraftRow = { target: string; amount: string };
const splitItemId = ref<string | null>(null);
const splitRows = ref<SplitDraftRow[]>([]);

function parseBrlCents(raw: string): bigint {
  const cleaned = String(raw || "")
    .trim()
    .replace(/^R\$\s*/i, "")
    .replace(/\./g, "")
    .replace(",", ".");
  if (!cleaned || !/^\d+(\.\d{1,2})?$/.test(cleaned)) return 0n;
  const [intPart, decPart = ""] = cleaned.split(".");
  const centsStr = intPart + decPart.padEnd(2, "0").slice(0, 2);
  try {
    return BigInt(centsStr);
  } catch {
    return 0n;
  }
}

function openSplitOffset(it: ReviewItem) {
  const abs = (() => {
    try {
      const v = BigInt(it.amount_cents || "0");
      return v < 0n ? -v : v;
    } catch {
      return 0n;
    }
  })();
  if (abs <= 1n) return;
  const half = abs / 2n;
  const rest = abs - half;
  splitItemId.value = it.id;
  splitRows.value = [
    {
      target: it.target_name || "",
      amount: money(half.toString()).replace("R$ ", "").replaceAll(".", ""),
    },
    {
      target: "",
      amount: money(rest.toString()).replace("R$ ", "").replaceAll(".", ""),
    },
  ];
}

function closeSplitOffset() {
  splitItemId.value = null;
  splitRows.value = [];
}

function addSplitRow() {
  splitRows.value.push({ target: "", amount: "" });
}

function removeSplitRow(idx: number) {
  if (splitRows.value.length <= 2) return;
  splitRows.value.splice(idx, 1);
}

function splitRemainingCents(it: ReviewItem): bigint {
  let total = 0n;
  try {
    const v = BigInt(it.amount_cents || "0");
    total = v < 0n ? -v : v;
  } catch {
    total = 0n;
  }
  let allocated = 0n;
  for (const r of splitRows.value) {
    allocated += parseBrlCents(r.amount);
  }
  return total - allocated;
}

function canApplySplit(it: ReviewItem): boolean {
  if (splitRows.value.length < 2) return false;
  if (splitRemainingCents(it) !== 0n) return false;
  return splitRows.value.every(
    (r) => r.target.trim().length > 0 && parseBrlCents(r.amount) > 0n,
  );
}

function applySplitOffset(orig: ReviewItem) {
  if (!canApplySplit(orig)) return;
  const idx = items.value.findIndex((x) => x.id === orig.id);
  if (idx < 0) return;
  const sign = (() => {
    try {
      return BigInt(orig.amount_cents || "0") < 0n ? -1n : 1n;
    } catch {
      return 1n;
    }
  })();
  const origTotalLabel = money(orig.amount_cents);
  const parts: ReviewItem[] = splitRows.value.map((r, i) => {
    const cents = parseBrlCents(r.amount) * sign;
    const partId = `${orig.id}#split-${i + 1}`;
    return {
      ...orig,
      id: partId,
      amount_cents: cents.toString(),
      target_type: "cost_offset",
      target_name: r.target.trim(),
      selected: true,
      already_imported: false,
      ungrouped: true,
      confidence: "high",
      reason: `Dividido (${i + 1}/${splitRows.value.length}) de ${origTotalLabel}`,
    };
  });
  items.value.splice(idx, 1, ...parts);
  for (const part of parts) {
    initialSnapshots.value[part.id] = {
      selected: part.selected,
      target_type: part.target_type,
      target_name: part.target_name,
      category: part.category,
      account_id: part.account_id,
    };
  }
  if (tabVisibleIds.value) {
    tabVisibleIds.value.delete(orig.id);
    for (const part of parts) tabVisibleIds.value.add(part.id);
  }
  closeSplitOffset();
}

function onGroupTargetSelect(g: ReviewGroup, val: string) {
  if (val === CUSTOM_TARGET_VALUE) {
    customNameGroupKey.value = g.key;
    return;
  }
  customNameGroupKey.value = null;
  const key = normName(val);
  const knownExpCat = knownExpenseCategories.value.get(key);
  const knownInvCat = knownInvestmentCategories.value.get(key);
  for (const it of g.items) {
    it.target_name = val;
    if (it.target_type === "expense") {
      it.category = knownExpCat || "Unexpected";
    } else if (
      (it.target_type === "investment_deposit" ||
        it.target_type === "investment_withdraw") &&
      knownInvCat
    ) {
      it.category = knownInvCat;
    }
  }
}

function onGroupCustomNameInput(g: ReviewGroup, val: string) {
  for (const it of g.items) {
    it.target_name = val;
  }
}

function onGroupCategoryChange(g: ReviewGroup, val: string) {
  for (const it of g.items) {
    it.category = val;
  }
}

function onGroupAccountChange(g: ReviewGroup, val: string) {
  for (const it of g.items) {
    it.account_id = val;
  }
}

function unlinkItem(it: ReviewItem) {
  it.ungrouped = true;
  const stmtName = extractStatementName(it.description);
  if (stmtName) {
    it.target_name = stmtName;
  }
  if (it.target_type === "expense") {
    const knownSet = new Set(knownExpenseNames.value.map((n) => normName(n)));
    if (!knownSet.has(normName(it.target_name))) {
      it.category = "Unexpected";
    }
  }
}

function revertGroup(g: ReviewGroup) {
  for (const it of g.items) {
    revertItem(it);
  }
  customNameGroupKey.value = null;
}

const lockedFiles = computed(() =>
  fileResults.value.filter((f) => f.status === "password_required"),
);

const failedFiles = computed(() =>
  fileResults.value.filter((f) => f.status === "error"),
);

const tabVisibleIds = ref<Set<string> | null>(null);

function itemNeedsReview(it: ReviewItem): boolean {
  if (it.already_imported) return false;
  if (it.target_type === "cost_offset" && !it.target_name) return true;
  if (isItemModified(it)) return false;
  return it.confidence !== "high";
}

function suggestionMeta(
  it: ReviewItem,
  modified: boolean,
): { badge: string; tone: "high" | "medium" | "low" | "muted"; text: string } {
  if (it.already_imported) {
    return {
      badge: "Importado",
      tone: "muted",
      text: "Já importado anteriormente",
    };
  }
  if (it.target_type === "cost_offset" && !it.target_name) {
    return {
      badge: "Escolher despesa",
      tone: "low",
      text: "Selecione qual despesa será abatida por esta ajuda de custo",
    };
  }
  if (modified) {
    return {
      badge: "Editado",
      tone: "high",
      text: "Ajustado manualmente — será salvo como padrão para próximas análises",
    };
  }
  const r = String(it.reason || "");
  if (/^aprendido/i.test(r)) {
    return { badge: "Regra aprendida", tone: "high", text: r };
  }
  if (it.target_type === "transfer") {
    return { badge: "Transferência", tone: "muted", text: r || "Transferência entre contas próprias" };
  }
  if (it.target_type === "card_payment") {
    return { badge: "Fatura", tone: "muted", text: r || "Pagamento de fatura (evita duplicidade)" };
  }
  if (/compatível com|salário detectado|posto de combustível →|consórcio/i.test(r)) {
    return { badge: "Cadastro", tone: "high", text: r };
  }
  if (it.confidence === "low") {
    return { badge: "Revisar", tone: "low", text: r || "Despesa não reconhecida — confirme o destino" };
  }
  if (it.confidence === "medium") {
    return { badge: "Conferir", tone: "medium", text: r || "Sugestão baseada no histórico — confira" };
  }
  return { badge: "Automático", tone: "high", text: r };
}

function itemAmountCents(it: ReviewItem): bigint {
  try {
    return BigInt(it.amount_cents || "0");
  } catch {
    return 0n;
  }
}

function isInvoiceItem(it: ReviewItem): boolean {
  return /cart[aã]o/i.test(String(it.payment_method || ""));
}

function matchesSourceFilter(it: ReviewItem): boolean {
  if (reviewSourceFilter.value === "invoice") return isInvoiceItem(it);
  if (reviewSourceFilter.value === "statement") return !isInvoiceItem(it);
  return true;
}

function matchesFilterTab(it: ReviewItem, tab: typeof filterTab.value): boolean {
  if (tab === "review") {
    return itemNeedsReview(it);
  }
  if (tab === "expense") {
    return it.target_type === "expense" && itemAmountCents(it) <= 0n;
  }
  if (tab === "income") {
    return (
      it.target_type === "income" ||
      it.target_type === "cost_offset" ||
      (it.target_type === "expense" && itemAmountCents(it) > 0n)
    );
  }
  if (tab === "investment") {
    return (
      it.target_type === "investment_deposit" ||
      it.target_type === "investment_withdraw"
    );
  }
  if (tab === "ignored") {
    return (
      !it.selected ||
      it.target_type === "ignore" ||
      it.target_type === "transfer" ||
      it.target_type === "card_payment"
    );
  }
  return true;
}

const selectedMonths = ref<string[]>([]);
const monthsMenuOpen = ref(false);
const monthsDropdownRef = ref<HTMLElement | null>(null);

const availableMonths = computed(() => {
  const counts = new Map<string, number>();
  for (const it of items.value) {
    const m = String(it.month || "").trim();
    if (!m) continue;
    counts.set(m, (counts.get(m) || 0) + 1);
  }
  return [...counts.entries()]
    .sort((a, b) => b[0].localeCompare(a[0]))
    .map(([key, count]) => ({
      key,
      label: key.length >= 7 ? `${key.slice(5, 7)}/${key.slice(0, 4)}` : key,
      count,
    }));
});

const selectedMonthsSet = computed(() => new Set(selectedMonths.value));

const monthScopedItems = computed(() => {
  if (!availableMonths.value.length) return items.value;
  const set = selectedMonthsSet.value;
  return items.value.filter((it) => !it.month || set.has(it.month));
});

const monthsButtonLabel = computed(() => {
  const total = availableMonths.value.length;
  const count = selectedMonths.value.length;
  if (!total || count === total) return `Meses (${total}/${total})`;
  if (count === 0) return "Meses (nenhum)";
  if (count === 1) {
    const found = availableMonths.value.find((m) => m.key === selectedMonths.value[0]);
    return found ? `Mês: ${found.label}` : `Meses (1/${total})`;
  }
  return `Meses (${count}/${total})`;
});

function toggleMonth(monthKey: string) {
  const next = new Set(selectedMonths.value);
  if (next.has(monthKey)) next.delete(monthKey);
  else next.add(monthKey);
  selectedMonths.value = availableMonths.value
    .map((m) => m.key)
    .filter((k) => next.has(k));
  page.value = 0;
  if (filterTab.value !== "all") {
    tabVisibleIds.value = new Set(
      monthScopedItems.value
        .filter((it) => matchesFilterTab(it, filterTab.value))
        .map((it) => it.id),
    );
  }
}

function setAllMonths(checked: boolean) {
  selectedMonths.value = checked ? availableMonths.value.map((m) => m.key) : [];
  page.value = 0;
  if (filterTab.value !== "all") {
    tabVisibleIds.value = new Set(
      monthScopedItems.value
        .filter((it) => matchesFilterTab(it, filterTab.value))
        .map((it) => it.id),
    );
  }
}

function onGlobalPointerDown(ev: PointerEvent) {
  if (!monthsMenuOpen.value) return;
  const el = monthsDropdownRef.value;
  if (el && ev.target instanceof Node && !el.contains(ev.target)) {
    monthsMenuOpen.value = false;
  }
}

type DraftCachePayload = {
  profile: string;
  id: string;
  status: "draft" | "applied";
  updatedAt: number;
  files: FileResult[];
  items: ReviewItem[];
  selected_months: string[];
};

let suppressDraftWatch = false;
let draftCacheTimer: number | null = null;
let draftSaveTimer: number | null = null;

function draftCacheKey(): string {
  return `alece_import_draft_cache::${props.profile || "default"}`;
}

function readDraftCache(): DraftCachePayload | null {
  try {
    const raw = window.localStorage.getItem(draftCacheKey());
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || !Array.isArray(parsed.items) || !parsed.items.length) return null;
    return parsed as DraftCachePayload;
  } catch {
    return null;
  }
}

function writeDraftCache() {
  if (!props.profile || step.value !== "review" || !items.value.length) return;
  try {
    const payload: DraftCachePayload = {
      profile: props.profile,
      id: currentAnalysisId.value,
      status: currentAnalysisStatus.value,
      updatedAt: Date.now(),
      files: fileResults.value,
      items: items.value,
      selected_months: selectedMonths.value,
    };
    window.localStorage.setItem(draftCacheKey(), JSON.stringify(payload));
  } catch {
    // ignore storage quota errors
  }
}

function clearDraftCache() {
  try {
    window.localStorage.removeItem(draftCacheKey());
  } catch {
    // ignore
  }
}

function formatTimeHHMM(isoOrDate?: string | Date): string {
  const d =
    isoOrDate instanceof Date
      ? isoOrDate
      : isoOrDate
        ? new Date(isoOrDate)
        : new Date();
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" });
}

function clearDraftTimers() {
  if (draftCacheTimer !== null) {
    window.clearTimeout(draftCacheTimer);
    draftCacheTimer = null;
  }
  if (draftSaveTimer !== null) {
    window.clearTimeout(draftSaveTimer);
    draftSaveTimer = null;
  }
}

function scheduleDraftAutosave() {
  if (
    suppressDraftWatch ||
    step.value !== "review" ||
    !items.value.length ||
    !props.profile
  ) {
    return;
  }
  draftDirty.value = true;
  if (draftCacheTimer !== null) window.clearTimeout(draftCacheTimer);
  draftCacheTimer = window.setTimeout(() => {
    draftCacheTimer = null;
    writeDraftCache();
  }, 250);
  if (draftSaveTimer !== null) window.clearTimeout(draftSaveTimer);
  draftSaveTimer = window.setTimeout(() => {
    draftSaveTimer = null;
    void saveAnalysisSnapshot(currentAnalysisStatus.value);
  }, 1200);
}

let isUnmounted = false;
let flushedOnClose = false;
let snapshotSeq = 0;
let stageTimer: number | null = null;
let analyzeController: AbortController | null = null;

function flushDraftOnUnload() {
  if (flushedOnClose) return;
  if (step.value !== "review" || !items.value.length || !props.profile) return;
  writeDraftCache();
  if (!props.inline || !draftDirty.value) return;
  try {
    void fetch("/api/import/analyses/save", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      keepalive: true,
      body: JSON.stringify({
        profile: props.profile,
        id: currentAnalysisId.value,
        status: currentAnalysisStatus.value,
        files: fileResults.value,
        items: items.value,
        selected_months: selectedMonths.value,
        summary: applyResult.value || {},
      }),
    });
  } catch {
    // localStorage cache already persisted
  }
}

watch(
  [items, selectedMonths],
  () => {
    scheduleDraftAutosave();
  },
  { deep: true },
);

onMounted(() => {
  isUnmounted = false;
  flushedOnClose = false;
  document.addEventListener("pointerdown", onGlobalPointerDown);
  window.addEventListener("beforeunload", flushDraftOnUnload);
  window.addEventListener("pagehide", flushDraftOnUnload);
});
onBeforeUnmount(() => {
  isUnmounted = true;
  document.removeEventListener("pointerdown", onGlobalPointerDown);
  window.removeEventListener("beforeunload", flushDraftOnUnload);
  window.removeEventListener("pagehide", flushDraftOnUnload);
  if (stageTimer !== null) {
    window.clearInterval(stageTimer);
    stageTimer = null;
  }
  analyzeController?.abort();
  analyzeController = null;
  clearDraftTimers();
  flushDraftOnUnload();
});

function selectFilterTab(tab: typeof filterTab.value) {
  filterTab.value = tab;
  page.value = 0;
  if (tab === "all") {
    tabVisibleIds.value = null;
  } else {
    tabVisibleIds.value = new Set(
      monthScopedItems.value.filter((it) => matchesFilterTab(it, tab)).map((it) => it.id),
    );
  }
}

function onReviewSourceFilterChange(val: string) {
  reviewSourceFilter.value =
    val === "statement" || val === "invoice" ? val : "all";
  page.value = 0;
}

const filteredItems = computed(() => {
  const base =
    filterTab.value === "all" || !tabVisibleIds.value
      ? monthScopedItems.value
      : monthScopedItems.value.filter((it) => tabVisibleIds.value!.has(it.id));
  if (reviewSourceFilter.value === "all") return base;
  return base.filter(matchesSourceFilter);
});

const groupedRows = computed<ReviewGroup[]>(() => {
  const map = new Map<string, ReviewItem[]>();
  for (const it of filteredItems.value) {
    const key = it.ungrouped
      ? `single:${it.id}`
      : it.base_group_key ||
        `${it.target_type}::${normName(it.target_name || it.merchant_key || it.description)}`;
    const list = map.get(key);
    if (list) list.push(it);
    else map.set(key, [it]);
  }
  const groups: ReviewGroup[] = [];
  for (const [key, list] of map.entries()) {
    const sorted = [...list].sort((a, b) =>
      b.effective_date.localeCompare(a.effective_date),
    );
    let sum = 0n;
    for (const it of sorted) {
      try {
        sum += BigInt(it.amount_cents || "0");
      } catch {
        // ignore malformed
      }
    }
    const months = [
      ...new Set(sorted.map((i) => i.month).filter(Boolean)),
    ].sort();
    const fmtM = (m: string) => m.slice(5, 7) + "/" + m.slice(0, 4);
    let dateLabel = formatDateBr(sorted[0].effective_date);
    if (sorted.length > 1 && months.length) {
      dateLabel =
        months.length === 1
          ? fmtM(months[0])
          : `${fmtM(months[0])} a ${fmtM(months[months.length - 1])}`;
    }
    const banks = [
      ...new Set(sorted.map((i) => i.bank || i.file_name).filter(Boolean)),
    ];
    const cardMethods = [
      ...new Set(
        sorted
          .map((i) => String(i.payment_method || "").trim())
          .filter((pm) => /^cart[aã]o\b/i.test(pm)),
      ),
    ];
    const needsReview = sorted.some((i) => itemNeedsReview(i));
    const worstConfidence: "low" | "medium" | "high" = sorted.some(
      (i) => !i.already_imported && !isItemModified(i) && i.confidence === "low",
    )
      ? "low"
      : sorted.some(
            (i) => !i.already_imported && !isItemModified(i) && i.confidence === "medium",
          )
        ? "medium"
        : "high";
    groups.push({
      key,
      items: sorted,
      primary: sorted[0],
      count: sorted.length,
      totalCents: sum.toString(),
      dateLabel,
      banksLabel: banks.slice(0, 2).join(", "),
      paymentLabel: cardMethods.slice(0, 1).join(""),
      allSelected: sorted.every((i) => i.selected),
      allAlreadyImported: sorted.every((i) => i.already_imported),
      anyModified: sorted.some((i) => isItemModified(i) || Boolean(i.ungrouped)),
      needsReview,
      worstConfidence,
    });
  }
  return groups;
});

const reviewSearch = ref("");
function onReviewSearchInput(val: string) {
  reviewSearch.value = val;
  page.value = 0;
}

function normSearch(v: string): string {
  return String(v || "")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/−/g, "-")
    .toLowerCase()
    .replace(/\s+/g, " ")
    .trim();
}

function amountSearchForms(rawCents: string): string {
  try {
    const n = BigInt(rawCents || "0");
    const abs = n < 0n ? -n : n;
    const sign = n > 0n ? "+" : n < 0n ? "-" : "";
    const intPart = abs / 100n;
    const fracPart = String(abs % 100n).padStart(2, "0");
    const brInt = intPart.toLocaleString("pt-BR");
    const plainInt = intPart.toString();
    const forms = [
      signedMoney(rawCents),
      money(rawCents),
      `${sign}r$ ${brInt},${fracPart}`,
      `${sign}r$${brInt},${fracPart}`,
      `${sign}${brInt},${fracPart}`,
      `${sign}${plainInt},${fracPart}`,
      `${sign}${plainInt}.${fracPart}`,
      `${brInt},${fracPart}`,
      `${plainInt},${fracPart}`,
      `${plainInt}.${fracPart}`,
    ];
    if (fracPart === "00") {
      forms.push(`${sign}${brInt}`, `${sign}${plainInt}`, brInt, plainInt);
    }
    return forms.join(" ");
  } catch {
    return String(rawCents || "");
  }
}

function dateSearchForms(iso: string, m?: string): string {
  const s = String(iso || "").slice(0, 10);
  const br = formatDateBr(s);
  const parts = [s, br];
  if (/^\d{2}\/\d{2}\/\d{4}$/.test(br)) {
    parts.push(br.slice(0, 5), br.slice(3));
  }
  if (m) {
    parts.push(m);
    if (/^\d{4}-\d{2}$/.test(m)) {
      parts.push(`${m.slice(5, 7)}/${m.slice(0, 4)}`);
    }
  }
  return parts.join(" ");
}

function buildItemHaystack(it: ReviewItem): string {
  const typeLabel =
    targetTypeOptions.find((o) => o.value === it.target_type)?.label || it.target_type;
  return normSearch(
    [
      it.description,
      it.merchant_key,
      it.target_name,
      it.category,
      it.bank,
      it.file_name,
      it.reason,
      typeLabel,
      dateSearchForms(it.effective_date, it.month),
      amountSearchForms(it.amount_cents),
    ].join(" "),
  );
}

function buildGroupHaystack(g: ReviewGroup): string {
  const typeLabel =
    targetTypeOptions.find((o) => o.value === g.primary.target_type)?.label ||
    g.primary.target_type;
  return normSearch(
    [
      g.primary.target_name,
      g.primary.description,
      g.banksLabel,
      g.dateLabel,
      typeLabel,
      amountSearchForms(g.totalCents),
      ...g.items.map(buildItemHaystack),
    ].join(" "),
  );
}

const searchTokens = computed(() =>
  normSearch(reviewSearch.value).split(" ").filter(Boolean),
);

const itemHaystackMap = computed(() => {
  const map = new Map<string, string>();
  for (const it of items.value) {
    map.set(it.id, buildItemHaystack(it));
  }
  return map;
});

const groupHaystackMap = computed(() => {
  const map = new Map<string, string>();
  const iMap = itemHaystackMap.value;
  for (const g of groupedRows.value) {
    const typeLabel =
      targetTypeOptions.find((o) => o.value === g.primary.target_type)?.label ||
      g.primary.target_type;
    map.set(
      g.key,
      normSearch(
        [
          g.primary.target_name,
          g.primary.description,
          g.banksLabel,
          g.dateLabel,
          typeLabel,
          amountSearchForms(g.totalCents),
          ...g.items.map((it) => iMap.get(it.id) || buildItemHaystack(it)),
        ].join(" "),
      ),
    );
  }
  return map;
});

function isSubItemSearchMatch(it: ReviewItem): boolean {
  const tokens = searchTokens.value;
  if (!tokens.length) return false;
  const hay = itemHaystackMap.value.get(it.id) || buildItemHaystack(it);
  return tokens.every((t) => hay.includes(t));
}

const searchedGroupedRows = computed(() => {
  const tokens = searchTokens.value;
  if (!tokens.length) return groupedRows.value;
  const gMap = groupHaystackMap.value;
  return groupedRows.value.filter((g) => {
    const hay = gMap.get(g.key) || buildGroupHaystack(g);
    return tokens.every((t) => hay.includes(t));
  });
});

const reviewSort = reactive(createSortState());
function onReviewSort(col: string, type: SortType) {
  toggleSort(reviewSort, col, type);
  page.value = 0;
}
const sortedGroupedRows = computed(() =>
  sortRows(searchedGroupedRows.value, reviewSort, {
    date: { type: "date", get: (g) => g.primary.effective_date || "" },
    desc: { type: "text", get: (g) => g.count > 1 ? (g.primary.target_name || g.primary.description) : g.primary.description },
    amount: { type: "number", get: (g) => g.totalCents },
    type: { type: "text", get: (g) => targetTypeOptions.find((o) => o.value === g.primary.target_type)?.label || g.primary.target_type },
    dest: { type: "text", get: (g) => g.primary.target_name || "" },
  }),
);

const pagedGroups = computed(() =>
  sortedGroupedRows.value.slice(page.value * pageSize, (page.value + 1) * pageSize),
);

const selectedCount = computed(
  () =>
    monthScopedItems.value.filter(
      (it) =>
        it.selected &&
        it.target_type !== "ignore" &&
        it.target_type !== "transfer" &&
        it.target_type !== "card_payment",
    ).length,
);

const reviewCount = computed(
  () => monthScopedItems.value.filter((it) => itemNeedsReview(it)).length,
);

const alreadyImportedCount = computed(
  () => monthScopedItems.value.filter((it) => it.already_imported).length,
);

function enableReimportAlreadyImported() {
  for (const it of monthScopedItems.value) {
    if (it.already_imported) {
      it.already_imported = false;
      if (
        it.target_type !== "ignore" &&
        it.target_type !== "transfer" &&
        it.target_type !== "card_payment"
      ) {
        it.selected = true;
      }
    }
  }
}

const coveredMonths = computed(() => {
  const ms = [...new Set(monthScopedItems.value.map((it) => it.month).filter(Boolean))].sort();
  if (!ms.length) return "";
  const fmt = (m: string) => m.slice(5, 7) + "/" + m.slice(0, 4);
  return ms.length === 1
    ? fmt(ms[0])
    : fmt(ms[0]) + " a " + fmt(ms[ms.length - 1]);
});

function formatDateBr(iso: string) {
  if (!iso || iso.length < 10) return iso;
  return iso.slice(8, 10) + "/" + iso.slice(5, 7) + "/" + iso.slice(0, 4);
}

function formatBytes(size: number) {
  if (size < 1024) return size + " B";
  if (size < 1024 * 1024) return (size / 1024).toFixed(1) + " KB";
  return (size / (1024 * 1024)).toFixed(1) + " MB";
}

function safePositive(amountCents: string) {
  try {
    return BigInt(amountCents || "0") > 0n;
  } catch {
    return false;
  }
}

function formatDateTimeBr(iso: string) {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso.slice(0, 16).replace("T", " ");
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getDate())}/${pad(d.getMonth() + 1)}/${d.getFullYear()} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

async function loadAnalyses() {
  if (!props.profile) return;
  const seq = ++snapshotSeq;
  loadingAnalyses.value = true;
  error.value = "";
  try {
    const res = await apiFetch(
      `/api/import/analyses?profile=${encodeURIComponent(props.profile)}`,
    );
    if (!res.ok) throw Error("Não foi possível carregar as análises salvas.");
    const list = await res.json();
    if (isUnmounted || seq !== snapshotSeq) return;
    analysesList.value = Array.isArray(list) ? list : [];

    // Recupera automaticamente rascunho salvo em cache local caso tenha havido queda de energia / fechamento abrupto
    const cached = readDraftCache();
    if (cached && cached.profile === props.profile && cached.items.length) {
      const existing = cached.id
        ? analysesList.value.find((a) => a.id === cached.id)
        : null;
      const serverTs = existing
        ? Date.parse(existing.updated_at || existing.created_at || "")
        : 0;
      const isNewerThanServer =
        !existing || Number.isNaN(serverTs) || cached.updatedAt > serverTs + 2000;
      if (isNewerThanServer) {
        try {
          const syncRes = await apiFetch("/api/import/analyses/save", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              profile: props.profile,
              id: cached.id || "",
              status: cached.status || "draft",
              files: cached.files || [],
              items: cached.items,
              selected_months: cached.selected_months || [],
              summary: {},
            }),
          });
          if (syncRes.ok) {
            const saved: AnalysisSummary = await syncRes.json();
            try {
              window.localStorage.setItem(
                draftCacheKey(),
                JSON.stringify({ ...cached, id: saved.id, updatedAt: Date.now() }),
              );
            } catch {
              // ignore
            }
            const reload = await apiFetch(
              `/api/import/analyses?profile=${encodeURIComponent(props.profile)}`,
            );
            if (reload.ok && !isUnmounted && seq === snapshotSeq) {
              const updatedList = await reload.json();
              analysesList.value = Array.isArray(updatedList) ? updatedList : analysesList.value;
            }
          }
        } catch {
          // keep local cache for next attempt
        }
      }
    }
  } catch (e) {
    if (isUnmounted || seq !== snapshotSeq) return;
    error.value = (e as Error).message || "Falha ao carregar análises.";
  } finally {
    if (!isUnmounted && seq === snapshotSeq) loadingAnalyses.value = false;
  }
}

async function saveAnalysisSnapshot(status: "draft" | "applied" = "draft") {
  if (!props.inline || !props.profile || !items.value.length) return;
  const seq = ++snapshotSeq;
  savingAnalysis.value = true;
  try {
    const res = await apiFetch("/api/import/analyses/save", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        profile: props.profile,
        id: currentAnalysisId.value,
        status,
        files: fileResults.value,
        items: items.value,
        selected_months: selectedMonths.value,
        summary: applyResult.value || {},
      }),
    });
    if (res.ok && seq === snapshotSeq && !isUnmounted) {
      const saved: AnalysisSummary = await res.json();
      currentAnalysisId.value = saved.id;
      currentAnalysisSeq.value = saved.seq;
      currentAnalysisDate.value = saved.updated_at || saved.created_at;
      currentAnalysisStatus.value = status;
      draftDirty.value = false;
      draftSavedAt.value = formatTimeHHMM(saved.updated_at || new Date());
      if (status === "applied") {
        clearDraftCache();
      } else {
        writeDraftCache();
      }
    }
  } catch {
    // non-fatal snapshot error; localStorage cache keeps edits safe
  } finally {
    if (seq === snapshotSeq) savingAnalysis.value = false;
  }
}

async function openSavedAnalysis(id: string) {
  if (!props.profile || !id) return;
  const seq = ++snapshotSeq;
  busy.value = true;
  error.value = "";
  applyResult.value = null;
  closeSplitOffset();
  clearDraftTimers();
  try {
    const res = await apiFetch(
      `/api/import/analyses/get?profile=${encodeURIComponent(props.profile)}&id=${encodeURIComponent(id)}`,
    );
    if (!res.ok) throw Error("Não foi possível abrir esta análise.");
    const rec = await res.json();
    if (isUnmounted || seq !== snapshotSeq) return;
    suppressDraftWatch = true;
    currentAnalysisId.value = rec.id || id;
    currentAnalysisSeq.value = Number(rec.seq || 0);
    currentAnalysisDate.value = rec.updated_at || rec.created_at || "";
    currentAnalysisStatus.value = rec.status === "applied" ? "applied" : "draft";
    files.value = [];
    fileResults.value = Array.isArray(rec.files) ? rec.files : [];

    // Se houver rascunho local mais recente que o servidor (ex.: queda de energia), restaura automaticamente
    const cached = readDraftCache();
    const serverTs = Date.parse(currentAnalysisDate.value || "");
    const useCached =
      cached &&
      cached.profile === props.profile &&
      cached.id === currentAnalysisId.value &&
      cached.items.length > 0 &&
      (Number.isNaN(serverTs) || cached.updatedAt > serverTs + 2000);

    const loadedItems: ReviewItem[] = useCached
      ? cached.items
      : Array.isArray(rec.items)
        ? rec.items
        : [];
    const snaps: Record<string, ItemSnapshot> = {};
    for (const it of loadedItems) {
      if (!it.base_group_key) {
        it.base_group_key = `${it.target_type}::${normName(it.target_name || it.merchant_key || it.description)}`;
      }
      snaps[it.id] = {
        selected: it.selected,
        target_type: it.target_type,
        target_name: it.target_name,
        category: it.category,
        account_id: it.account_id,
      };
    }
    items.value = loadedItems;
    initialSnapshots.value = snaps;
    const savedMonths: string[] = useCached && Array.isArray(cached.selected_months)
      ? cached.selected_months
      : Array.isArray(rec.selected_months)
        ? rec.selected_months
        : [];
    selectedMonths.value = savedMonths.length
      ? savedMonths
      : availableMonths.value.map((m) => m.key);
    monthsMenuOpen.value = false;
    filterTab.value = "all";
    reviewSourceFilter.value = "all";
    reviewSearch.value = "";
    tabVisibleIds.value = null;
    expandedGroups.value = {};
    customNameGroupKey.value = null;
    page.value = 0;
    draftDirty.value = Boolean(useCached);
    draftSavedAt.value = formatTimeHHMM(currentAnalysisDate.value);
    step.value = "review";
    await nextTick();
    suppressDraftWatch = false;
    if (useCached) {
      void saveAnalysisSnapshot(currentAnalysisStatus.value);
    }
  } catch (e) {
    suppressDraftWatch = false;
    error.value = (e as Error).message || "Não foi possível carregar a análise.";
  } finally {
    busy.value = false;
  }
}

async function deleteSavedAnalysis(id: string) {
  if (!props.profile || !id) return;
  snapshotSeq++;
  clearDraftTimers();
  error.value = "";
  try {
    const res = await apiFetch("/api/import/analyses/delete", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ profile: props.profile, id }),
    });
    if (!res.ok) throw Error("Não foi possível excluir a análise.");
    analysesList.value = analysesList.value.filter((a) => a.id !== id);
    const cached = readDraftCache();
    if (cached && cached.id === id) {
      clearDraftCache();
    }
    if (currentAnalysisId.value === id) {
      currentAnalysisId.value = "";
      currentAnalysisSeq.value = 0;
      currentAnalysisDate.value = "";
      currentAnalysisStatus.value = "draft";
    }
  } catch (e) {
    error.value = (e as Error).message || "Falha ao excluir análise.";
  }
}

function open() {
  clearDraftTimers();
  error.value = "";
  applyResult.value = null;
  files.value = [];
  fileResults.value = [];
  items.value = [];
  currentAnalysisId.value = "";
  currentAnalysisSeq.value = 0;
  currentAnalysisDate.value = "";
  currentAnalysisStatus.value = "draft";
  draftDirty.value = false;
  draftSavedAt.value = "";
  pdfPassword.value = "";
  step.value = "upload";
  filterTab.value = "all";
  reviewSourceFilter.value = "all";
  reviewSearch.value = "";
  showFilesSummary.value = false;
  page.value = 0;
  if (!props.inline) {
    dialog.value?.showModal();
  }
}

async function openAnalyses() {
  if (step.value === "review" && items.value.length && draftDirty.value) {
    clearDraftTimers();
    await saveAnalysisSnapshot(currentAnalysisStatus.value);
  }
  error.value = "";
  applyResult.value = null;
  step.value = "analyses";
  await loadAnalyses();
}

defineExpose({ open, openAnalyses, close });

function close() {
  clearDraftTimers();
  if (props.inline) {
    if (step.value === "review" && items.value.length) {
      flushedOnClose = true;
      writeDraftCache();
      if (draftDirty.value) {
        draftDirty.value = false;
        void saveAnalysisSnapshot(currentAnalysisStatus.value);
      }
    }
    emit("close");
    return;
  }
  dialog.value?.close();
}

const ALLOWED_IMPORT_EXTS = new Set([".pdf", ".ofx", ".qfx", ".csv", ".txt", ".xlsx", ".xls"]);
const MAX_IMPORT_FILES = 100;
const MAX_IMPORT_FILE_BYTES = 25 * 1024 * 1024;

function addFiles(list: FileList | null | undefined) {
  if (!list || !list.length) return;
  const existing = new Set(files.value.map((f) => `${f.name}:${f.size}`));
  const next = [...files.value];
  const rejected: string[] = [];
  for (const f of Array.from(list)) {
    const lower = f.name.toLowerCase();
    const dot = lower.lastIndexOf(".");
    const ext = dot >= 0 ? lower.slice(dot) : "";
    if (!ALLOWED_IMPORT_EXTS.has(ext)) {
      rejected.push(`"${f.name}" (formato não suportado — use PDF, OFX, CSV ou Excel)`);
      continue;
    }
    if (f.size === 0) {
      rejected.push(`"${f.name}" (arquivo vazio ou corrompido)`);
      continue;
    }
    if (f.size > MAX_IMPORT_FILE_BYTES) {
      rejected.push(`"${f.name}" (maior que 25 MB)`);
      continue;
    }
    if (next.length >= MAX_IMPORT_FILES) {
      rejected.push(`limite máximo de ${MAX_IMPORT_FILES} arquivos por análise atingido`);
      break;
    }
    const key = `${f.name}:${f.size}`;
    if (!existing.has(key)) {
      existing.add(key);
      next.push(f);
    }
  }
  files.value = next;
  if (rejected.length) {
    error.value = new AppError(
      `Alguns arquivos não foram adicionados: ${rejected.slice(0, 3).join("; ")}.`,
      { status: 415, endpoint: "/api/import/analyze" },
    );
  } else {
    error.value = null;
  }
}

function selectFiles(e: Event) {
  const input = e.target as HTMLInputElement;
  addFiles(input.files);
  input.value = "";
}

function onDrop(e: DragEvent) {
  dragging.value = false;
  addFiles(e.dataTransfer?.files);
}

const totalFilesBytes = computed(() =>
  files.value.reduce((acc, f) => acc + f.size, 0),
);

function fileKey(f: File): string {
  return `${f.name}::${f.size}::${f.lastModified}`;
}

function getFileSourceKind(f: File): FileSourceKind {
  return fileSourceKinds.value[fileKey(f)] || defaultSourceKind.value || "auto";
}

function setFileSourceKind(f: File, kind: string) {
  const normalized: FileSourceKind =
    kind === "statement" || kind === "invoice" ? kind : "auto";
  fileSourceKinds.value = {
    ...fileSourceKinds.value,
    [fileKey(f)]: normalized,
  };
}

function setDefaultSourceKind(kind: string) {
  const normalized: FileSourceKind =
    kind === "statement" || kind === "invoice" ? kind : "auto";
  defaultSourceKind.value = normalized;
  if (files.value.length) {
    const next: Record<string, FileSourceKind> = {};
    for (const f of files.value) {
      next[fileKey(f)] = normalized;
    }
    fileSourceKinds.value = next;
  }
}

function findQueuedFileByName(name: string): File | undefined {
  return files.value.find((f) => f.name === name);
}

function removeFile(idx: number) {
  const removed = files.value[idx];
  files.value = files.value.filter((_, i) => i !== idx);
  if (removed) {
    const next = { ...fileSourceKinds.value };
    delete next[fileKey(removed)];
    fileSourceKinds.value = next;
  }
}

function clearFiles() {
  files.value = [];
  fileSourceKinds.value = {};
}

function fileExtension(name: string): string {
  const dot = name.lastIndexOf(".");
  if (dot < 0 || dot === name.length - 1) return "—";
  return name.slice(dot + 1).toUpperCase();
}

function pickFiles() {
  fileInput.value?.click();
}

function onTypeChange(it: ReviewItem) {
  customNameGroupKey.value = null;
  if (
    it.target_type === "ignore" ||
    it.target_type === "transfer" ||
    it.target_type === "card_payment"
  ) {
    it.selected = false;
  } else {
    it.selected = true;
    if (!it.account_id) {
      it.account_id = resolveDefaultAccountId(it.bank);
    }
    if (it.target_type === "cost_offset") {
      it.category = "";
      const validTargets = new Set(offsetTargetOptions.value.map((o) => normName(o.value)));
      if (!validTargets.has(normName(it.target_name))) {
        it.target_name = "";
      }
    }
    if (it.target_type === "expense") {
      const knownExpCat = knownExpenseCategories.value.get(normName(it.target_name));
      if (knownExpCat) {
        it.category = knownExpCat;
      } else if (!["Essential", "Strategic", "Optional", "Unexpected"].includes(it.category)) {
        it.category = "Unexpected";
      }
    }
    if (
      it.target_type === "investment_deposit" ||
      it.target_type === "investment_withdraw"
    ) {
      const knownInvCat = knownInvestmentCategories.value.get(normName(it.target_name));
      if (knownInvCat) {
        it.category = knownInvCat;
      } else if (!["Reserve", "Consumption", "Assets", "Development"].includes(it.category)) {
        it.category = "Reserve";
      }
    }
  }
}

function isItemModified(it: ReviewItem): boolean {
  const snap = initialSnapshots.value[it.id];
  if (!snap) return false;
  return (
    snap.selected !== it.selected ||
    snap.target_type !== it.target_type ||
    snap.target_name !== it.target_name ||
    snap.category !== it.category ||
    snap.account_id !== it.account_id
  );
}

const modifiedCount = computed(
  () => items.value.filter((it) => isItemModified(it)).length,
);

function revertItem(it: ReviewItem) {
  const snap = initialSnapshots.value[it.id];
  if (!snap) return;
  it.selected = snap.selected;
  it.target_type = snap.target_type;
  it.target_name = snap.target_name;
  it.category = snap.category;
  it.account_id = snap.account_id;
  it.ungrouped = false;
  customNameGroupKey.value = null;
}

function revertAll() {
  for (const it of items.value) {
    revertItem(it);
  }
  selectedMonths.value = availableMonths.value.map((m) => m.key);
  monthsMenuOpen.value = false;
  expandedGroups.value = {};
  customNameGroupKey.value = null;
}

function toggleAllFiltered(checked: boolean) {
  for (const it of filteredItems.value) {
    if (
      it.target_type !== "ignore" &&
      it.target_type !== "transfer" &&
      it.target_type !== "card_payment"
    ) {
      it.selected = checked;
    }
  }
}

async function analyze(ignoreLearnedRules: boolean | Event = false) {
  const ignoreLearned = ignoreLearnedRules === true;
  if (!files.value.length || busy.value) return;
  busy.value = true;
  error.value = "";
  applyResult.value = null;
  closeSplitOffset();
  page.value = 0;
  progressStage.value = 0;
  step.value = "analyzing";

  if (stageTimer !== null) {
    window.clearInterval(stageTimer);
  }
  stageTimer = window.setInterval(() => {
    if (progressStage.value < progressStages.length - 1) {
      progressStage.value++;
    }
  }, 500);

  analyzeController?.abort();
  const controller = new AbortController();
  analyzeController = controller;

  try {
    const encodedFiles = await Promise.all(
      files.value.map(async (f) => {
        const buf = new Uint8Array(await f.arrayBuffer());
        let binary = "";
        const chunk = 0x8000;
        for (let i = 0; i < buf.length; i += chunk) {
          binary += String.fromCharCode(...buf.subarray(i, i + chunk));
        }
        return {
          name: f.name,
          data: btoa(binary),
          source_kind: getFileSourceKind(f),
        };
      }),
    );
    if (isUnmounted || controller.signal.aborted) return;
    const res = await apiFetch("/api/import/analyze", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      signal: controller.signal,
      body: JSON.stringify({
        profile: props.profile,
        password: pdfPassword.value.trim(),
        ignore_learned_rules: ignoreLearned,
        files: encodedFiles,
      }),
    });
    if (isUnmounted || controller.signal.aborted) return;
    if (!res.ok) {
      const msg = (await res.text()).trim();
      throw new AppError(msg || `Falha na análise (HTTP ${res.status}).`, {
        status: res.status,
        endpoint: "/api/import/analyze",
      });
    }
    const data = await res.json();
    if (isUnmounted || controller.signal.aborted) return;
    fileResults.value = Array.isArray(data.files) ? data.files : [];
    const parsedItems: ReviewItem[] = Array.isArray(data.items) ? data.items : [];
    const snaps: Record<string, ItemSnapshot> = {};
    for (const it of parsedItems) {
      if (!it.account_id) {
        it.account_id = resolveDefaultAccountId(it.bank);
      }
      it.base_group_key = `${it.target_type}::${normName(it.target_name || it.merchant_key || it.description)}`;
      snaps[it.id] = {
        selected: it.selected,
        target_type: it.target_type,
        target_name: it.target_name,
        category: it.category,
        account_id: it.account_id,
      };
    }
    suppressDraftWatch = true;
    items.value = parsedItems;
    initialSnapshots.value = snaps;
    selectedMonths.value = availableMonths.value.map((m) => m.key);
    monthsMenuOpen.value = false;
    filterTab.value = "all";
    reviewSourceFilter.value = "all";
    reviewSearch.value = "";
    tabVisibleIds.value = null;
    expandedGroups.value = {};
    customNameGroupKey.value = null;
    currentAnalysisStatus.value = "draft";
    draftDirty.value = false;
    step.value = "review";
    writeDraftCache();
    await saveAnalysisSnapshot("draft");
    await nextTick();
    suppressDraftWatch = false;
    if (!props.inline && dialog.value) {
      if (!dialog.value.open && typeof dialog.value.showModal === "function") {
        dialog.value.showModal();
      }
      dialog.value.scrollTop = 0;
    }
  } catch (e) {
    suppressDraftWatch = false;
    if (isUnmounted || (e as Error)?.name === "AbortError") return;
    error.value = e;
    step.value = "upload";
  } finally {
    if (stageTimer !== null) {
      window.clearInterval(stageTimer);
      stageTimer = null;
    }
    if (analyzeController === controller) {
      analyzeController = null;
    }
    busy.value = false;
  }
}

async function apply() {
  const scoped = monthScopedItems.value;
  if (applying.value || !scoped.length) return;
  applying.value = true;
  error.value = "";
  snapshotSeq++;
  clearDraftTimers();
  try {
    const res = await apiFetch("/api/import/apply", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        profile: props.profile,
        items: scoped,
      }),
    });
    if (!res.ok) {
      const msg = (await res.text()).trim();
      throw new AppError(msg || `Falha ao aplicar (HTTP ${res.status}).`, {
        status: res.status,
        endpoint: "/api/import/apply",
      });
    }
    const data = await res.json();
    applyResult.value = data;
    suppressDraftWatch = true;
    const appliedSet = Array.isArray(data.applied_ids) ? new Set<string>(data.applied_ids) : null;
    for (const it of scoped) {
      if (it.selected && (!appliedSet || appliedSet.has(it.id))) {
        it.already_imported = true;
        it.selected = false;
      }
    }
    await saveAnalysisSnapshot("applied");
    await nextTick();
    suppressDraftWatch = false;
    emit("applied");
    await nextTick();
    if (!props.inline && dialog.value) dialog.value.scrollTop = 0;
  } catch (e) {
    suppressDraftWatch = false;
    error.value = e;
  } finally {
    applying.value = false;
  }
}
</script>

<template>
  <component
    :is="props.inline ? 'section' : 'dialog'"
    ref="dialog"
    :class="
      props.inline
        ? 'settings-card import-inline-page'
        : ['editor import-dialog', { 'import-dialog-wide': step === 'review' }]
    "
    aria-labelledby="import-dialog-title"
    @cancel.prevent="!props.inline && !busy && !applying && close()"
  >
    <div class="card-head import-head">
      <nav v-if="props.inline" class="import-breadcrumb" aria-label="Navegação de análises">
        <button type="button" class="crumb-link" @click="close">Movimentações</button>
        <ChevronRight :size="15" class="crumb-sep" aria-hidden="true" />
        <button
          v-if="step !== 'analyses'"
          type="button"
          class="crumb-link"
          @click="openAnalyses"
        >
          Análises
        </button>
        <span v-else id="import-dialog-title" class="crumb-current">Análises</span>
        <template v-if="step !== 'analyses'">
          <ChevronRight :size="15" class="crumb-sep" aria-hidden="true" />
          <span id="import-dialog-title" class="crumb-current">
            {{
              step === "upload"
                ? "Nova análise"
                : step === "analyzing"
                  ? "Analisando arquivos…"
                  : currentAnalysisDate
                    ? formatDateTimeBr(currentAnalysisDate)
                    : "Conferir lançamentos"
            }}
          </span>
        </template>
      </nav>
      <h2 v-else id="import-dialog-title">
        {{
          step === "upload"
            ? "Importar extratos e faturas"
            : step === "analyzing"
              ? "Analisando arquivos…"
              : "Conferir e confirmar lançamentos"
        }}
      </h2>
      <div v-if="props.inline && step === 'analyses'" class="bar">
        <button type="button" @click="close">Voltar</button>
        <button type="button" class="primary" @click="open">
          <Plus :size="15" aria-hidden="true" />
          Nova análise
        </button>
      </div>
    </div>

    <template v-if="step === 'analyses'">
      <ErrorCard
        v-if="error"
        :error="error"
        variant="banner"
        dismissible
        @dismiss="error = null"
        @retry="loadAnalyses"
      />
      <p v-if="loadingAnalyses" class="overview-empty">Carregando análises salvas…</p>
      <div v-else-if="!analysesList.length" class="empty-state empty-state--centered analyses-empty">
        <p class="empty-state__title">Nenhuma análise salva ainda</p>
        <p class="empty-state__desc">
          Envie extratos ou faturas em PDF, OFX, CSV ou Excel para conferir e lançar tudo de uma vez.
        </p>
        <button type="button" class="primary empty-state__cta" @click="open">
          <Plus :size="15" aria-hidden="true" />
          Iniciar nova análise
        </button>
      </div>
      <div v-else class="table-wrap analyses-table">
        <table>
          <thead>
            <tr>
              <th>Análise</th>
              <th>Período</th>
              <th>Arquivos</th>
              <th>Lançamentos</th>
              <th>Situação</th>
              <th>Ações</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="a in analysesList"
              :key="a.id"
              class="editable"
              @dblclick="openSavedAnalysis(a.id)"
            >
              <td data-label="Análise" class="nowrap">
                <strong>{{ formatDateTimeBr(a.updated_at || a.created_at) }}</strong>
              </td>
              <td data-label="Período" class="nowrap">{{ a.months_label || '—' }}</td>
              <td data-label="Arquivos">
                {{ a.file_count }} {{ a.file_count === 1 ? 'arquivo' : 'arquivos' }}
              </td>
              <td data-label="Lançamentos" class="nowrap">{{ a.item_count }}</td>
              <td data-label="Situação">
                <span class="status-pill" :class="a.status === 'applied' ? 'is-paid' : 'is-pending'">
                  {{ a.status === 'applied' ? 'Aplicada' : 'Rascunho' }}
                </span>
              </td>
              <td data-label="Ações" class="actions-cell" @dblclick.stop>
                <span class="row-actions" @dblclick.stop>
                  <button
                    type="button"
                    title="Abrir análise"
                    aria-label="Abrir análise"
                    @click.stop="openSavedAnalysis(a.id)"
                  >
                    <FolderOpen :size="17" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    class="remove"
                    title="Excluir análise do histórico"
                    aria-label="Excluir análise"
                    @click.stop="deleteSavedAnalysis(a.id)"
                  >
                    <Trash2 :size="17" aria-hidden="true" />
                  </button>
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <template v-else-if="step === 'upload'">
      <p class="import-desc">
        Escolha um ou mais extratos e faturas do seu banco (PDF, OFX, CSV, TXT
        ou Excel — até 25 MB por arquivo). Tudo é lido no seu dispositivo ou NAS
        e você confere cada item antes de atualizar seu saldo, despesas ou
        investimentos.
      </p>
      <input
        ref="fileInput"
        type="file"
        multiple
        accept=".csv,.txt,.xlsx,.xls,.pdf,.ofx,.qfx"
        class="sr-file-input"
        @change="selectFiles"
      />
      <div
        class="dropzone"
        :class="{ active: dragging, filled: files.length > 0 }"
        role="button"
        tabindex="0"
        @click="pickFiles"
        @keydown.enter.prevent="pickFiles"
        @keydown.space.prevent="pickFiles"
        @dragover.prevent="dragging = true"
        @dragleave.prevent="dragging = false"
        @drop.prevent="onDrop"
      >
        <span class="dropzone-icon" aria-hidden="true">
          <FileText v-if="files.length" :size="22" />
          <UploadCloud v-else :size="22" />
        </span>
        <div class="dropzone-text">
          <strong>{{
            files.length
              ? files.length +
                (files.length === 1
                  ? " arquivo selecionado"
                  : " arquivos selecionados")
              : "Arraste seus extratos e faturas aqui ou clique para escolher"
          }}</strong>
          <small>{{
            files.length
              ? "Clique ou arraste para adicionar mais arquivos"
              : "Formatos aceitos: .pdf, .ofx, .csv, .txt, .xlsx (múltiplos arquivos)"
          }}</small>
        </div>
        <span class="card-action">{{
          files.length ? "Adicionar mais" : "Escolher arquivos"
        }}</span>
      </div>

      <div class="upload-options-row">
        <label class="source-kind-field">
          Tipo de fonte (padrão para os arquivos)
          <AppSelect
            :model-value="defaultSourceKind"
            :options="FILE_SOURCE_OPTIONS"
            aria-label="Tipo de fonte padrão dos arquivos"
            @update:model-value="(v) => setDefaultSourceKind(String(v))"
          />
        </label>
        <label class="password-field">
          Senha para PDFs protegidos (opcional)
          <input
            type="password"
            v-model="pdfPassword"
            autocomplete="off"
            placeholder="Ex.: primeiros dígitos do CPF (para faturas de cartão)"
          />
        </label>
      </div>

      <div class="upload-files-block">
        <div class="upload-files-head">
          <div class="upload-files-title">
            <h3>Arquivos para análise</h3>
            <span v-if="files.length" class="upload-files-meta">
              {{ files.length }}
              {{ files.length === 1 ? "arquivo" : "arquivos" }} ·
              {{ formatBytes(totalFilesBytes) }}
            </span>
          </div>
          <button
            v-if="files.length > 1"
            type="button"
            class="row-action-btn danger"
            @click="clearFiles"
          >
            <Trash2 :size="14" aria-hidden="true" />
            <span>Limpar lista</span>
          </button>
        </div>

        <div class="table-wrap upload-files-table">
          <table>
            <thead>
              <tr>
                <th class="col-idx">#</th>
                <th>Arquivo</th>
                <th class="col-source">Fonte</th>
                <th class="col-fmt">Formato</th>
                <th class="col-size">Tamanho</th>
                <th>Ações</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!files.length">
                <td colspan="6" class="upload-files-empty-cell">
                  Nenhum arquivo selecionado ainda. Arraste ou escolha arquivos acima para montar a fila da análise.
                </td>
              </tr>
              <tr v-for="(f, idx) in files" :key="f.name + f.size + idx">
                <td data-label="#" class="col-idx">{{ idx + 1 }}</td>
                <td data-label="Arquivo">
                  <div class="upload-file-cell" :title="f.name">
                    <FileText :size="15" aria-hidden="true" />
                    <span class="upload-file-name">{{ f.name }}</span>
                  </div>
                </td>
                <td data-label="Fonte" class="col-source">
                  <AppSelect
                    :model-value="getFileSourceKind(f)"
                    :options="FILE_SOURCE_OPTIONS"
                    :aria-label="'Tipo de fonte para ' + f.name"
                    @update:model-value="(v) => setFileSourceKind(f, String(v))"
                  />
                </td>
                <td data-label="Formato" class="col-fmt">
                  <span class="file-ext-pill">{{ fileExtension(f.name) }}</span>
                </td>
                <td data-label="Tamanho" class="col-size">
                  {{ formatBytes(f.size) }}
                </td>
                <td data-label="Ações" class="actions-cell">
                  <span class="row-actions">
                    <button
                      type="button"
                      class="remove"
                      title="Remover arquivo da lista"
                      :aria-label="'Remover ' + f.name"
                      @click="removeFile(idx)"
                    >
                      <Trash2 :size="17" aria-hidden="true" />
                    </button>
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <ErrorCard
        v-if="error"
        :error="error"
        variant="banner"
        dismissible
        @dismiss="error = null"
        @retry="analyze(false)"
      />

      <div class="bar dialog-footer upload-footer">
        <button type="button" :disabled="busy" @click="close">Cancelar</button>
        <button
          type="button"
          class="primary"
          :disabled="!files.length || busy"
          @click="analyze"
        >
          Analisar arquivos
        </button>
      </div>
    </template>

    <template v-else-if="step === 'analyzing'">
      <div class="analyzing-box" role="status" aria-live="polite">
        <div class="analyzing-head">
          <Loader2 :size="22" class="spin analyzing-icon" aria-hidden="true" />
          <div>
            <strong>
              Processando {{ files.length }}
              {{ files.length === 1 ? "arquivo" : "arquivos" }}
            </strong>
            <small>{{ progressStages[progressStage] }}</small>
          </div>
        </div>
        <div class="progress-track" aria-hidden="true">
          <div class="progress-bar"></div>
        </div>
        <ul class="stage-list">
          <li
            v-for="(label, idx) in progressStages"
            :key="label"
            :class="{
              done: idx < progressStage,
              active: idx === progressStage,
            }"
          >
            <CheckCircle2 v-if="idx < progressStage" :size="15" aria-hidden="true" />
            <Loader2
              v-else-if="idx === progressStage"
              :size="15"
              class="spin"
              aria-hidden="true"
            />
            <span v-else class="stage-dot" aria-hidden="true"></span>
            <span>{{ label }}</span>
          </li>
        </ul>
      </div>
    </template>

    <template v-else>
      <div class="review-summary">
        <div class="review-summary-left">
          <span>
            {{ fileResults.length }}
            {{ fileResults.length === 1 ? "arquivo" : "arquivos" }} ·
            <strong>{{ monthScopedItems.length }}</strong> lançamentos únicos
            <template v-if="coveredMonths"> · {{ coveredMonths }}</template>
          </span>
          <span
            v-if="props.inline"
            class="draft-status"
            :class="{ saving: savingAnalysis || draftDirty }"
            title="As alterações ficam salvas como rascunho automaticamente; só entram na base quando você clicar em Confirmar e importar"
          >
            ·
            {{
              savingAnalysis
                ? "Salvando rascunho…"
                : draftDirty
                  ? "Salvando alterações no rascunho…"
                  : draftSavedAt
                    ? `Rascunho salvo às ${draftSavedAt}`
                    : "Rascunho salvo automaticamente"
            }}
          </span>
          <button
            type="button"
            class="link-btn"
            @click="showFilesSummary = !showFilesSummary"
          >
            {{ showFilesSummary ? "Ocultar arquivos" : "Ver resumo por arquivo" }}
          </button>
          <button
            v-if="files.length"
            type="button"
            class="link-btn"
            :disabled="busy || applying"
            title="Refaz a análise automática ignorando classificações antigas aprendidas"
            @click="analyze(true)"
          >
            <RefreshCw :size="13" aria-hidden="true" />
            Reanalisar do zero
          </button>
          <button
            v-if="alreadyImportedCount > 0"
            type="button"
            class="link-btn"
            :disabled="busy || applying"
            title="Libera novamente os itens já importados para reajustar e reaplicar"
            @click="enableReimportAlreadyImported"
          >
            Reimportar já importados ({{ alreadyImportedCount }})
          </button>
        </div>
        <span class="review-hint">
          <Sparkles :size="14" aria-hidden="true" />
          Ajustes feitos aqui são aprendidos para as próximas importações.
        </span>
      </div>

      <ul v-if="showFilesSummary && fileResults.length" class="files-summary-list">
        <li v-for="f in fileResults" :key="f.file_name + f.file_sha256">
          <CheckCircle2
            v-if="f.status === 'ok'"
            :size="14"
            class="st-ok"
            aria-hidden="true"
          />
          <Lock
            v-else-if="f.status === 'password_required'"
            :size="14"
            class="st-warn"
            aria-hidden="true"
          />
          <AlertCircle v-else :size="14" class="st-err" aria-hidden="true" />
          <span class="file-name">{{ f.file_name }}</span>
          <small class="file-meta">
            <template v-if="f.status === 'ok'">
              {{ f.bank ? f.bank + " · " : ""
              }}{{
                f.record_count === 0
                  ? "Sem lançamentos mensais"
                  : f.record_count +
                    (f.record_count === 1 ? " lançamento" : " lançamentos")
              }}
            </template>
            <template v-else>
              {{ f.error || "Erro na leitura" }}
            </template>
          </small>
          <div
            v-if="findQueuedFileByName(f.file_name)"
            class="file-summary-source"
          >
            <AppSelect
              :model-value="getFileSourceKind(findQueuedFileByName(f.file_name)!)"
              :options="FILE_SOURCE_OPTIONS"
              :aria-label="'Tipo de fonte para ' + f.file_name"
              @update:model-value="(v) => setFileSourceKind(findQueuedFileByName(f.file_name)!, String(v))"
            />
          </div>
        </li>
      </ul>

      <div v-if="lockedFiles.length" class="locked-banner">
        <div class="locked-info">
          <Lock :size="16" aria-hidden="true" />
          <div>
            <strong>
              {{ lockedFiles.length }}
              {{
                lockedFiles.length === 1
                  ? "PDF protegido por senha"
                  : "PDFs protegidos por senha"
              }}
            </strong>
            <small>{{ lockedFiles.map((f) => f.file_name).join(", ") }}</small>
          </div>
        </div>
        <div class="locked-actions">
          <input
            v-if="files.length"
            type="password"
            v-model="pdfPassword"
            autocomplete="off"
            placeholder="Digite a senha dos PDFs"
            @keydown.enter.prevent="analyze"
          />
          <button
            v-if="files.length"
            type="button"
            :disabled="busy || !pdfPassword"
            @click="analyze"
          >
            {{ busy ? "Desbloqueando…" : "Desbloquear" }}
          </button>
          <small v-else class="muted">
            Para desbloquear este PDF, inicie uma nova análise enviando o arquivo com a senha.
          </small>
        </div>
      </div>

      <div v-if="failedFiles.length" class="failed-files-box" role="alert">
        <AlertCircle :size="16" aria-hidden="true" />
        <div>
          <strong>Alguns arquivos não puderam ser lidos:</strong>
          <ul>
            <li v-for="f in failedFiles" :key="f.file_name + f.file_sha256">
              <strong>{{ f.file_name }}</strong> — {{ f.error || "Erro na leitura do arquivo." }}
            </li>
          </ul>
        </div>
      </div>

      <div v-if="applying" class="applying-bar" role="status" aria-live="polite">
        <Loader2 :size="16" class="spin" aria-hidden="true" />
        <span>Gravando lançamentos e salvando padrões aprendidos…</span>
      </div>

      <div v-if="applyResult && (applyResult.applied > 0 || !applyResult.errors?.length)" class="apply-success">
        <CheckCircle2 :size="16" aria-hidden="true" />
        <div>
          <strong>
            {{ applyResult.applied }} lançamentos aplicados
            <template v-if="applyResult.expenses || applyResult.incomes || applyResult.investments">
              ({{ applyResult.expenses || 0 }} despesas,
              {{ applyResult.incomes || 0 }} rendas,
              {{ applyResult.investments || 0 }} investimentos)
            </template>
            e {{ applyResult.learned }} padrões aprendidos.
          </strong>
          <small v-if="coveredMonths">
            Período atualizado: {{ coveredMonths }}. Use o seletor de mês no
            topo para consultar meses anteriores.
          </small>
        </div>
      </div>

      <div v-if="applyResult?.errors?.length" class="failed-files-box" role="alert">
        <AlertCircle :size="16" aria-hidden="true" />
        <div>
          <strong>
            {{ applyResult.errors.length }}
            {{ applyResult.errors.length === 1 ? "lançamento não pôde ser aplicado" : "lançamentos não puderam ser aplicados" }}:
          </strong>
          <ul>
            <li v-for="(errMsg, eIdx) in applyResult.errors" :key="eIdx">
              {{ errMsg }}
            </li>
          </ul>
        </div>
      </div>

      <div class="filter-bar">
        <div class="filter-pills">
          <button
            type="button"
            :class="{ active: filterTab === 'all' }"
            @click="selectFilterTab('all')"
          >
            Todos ({{ monthScopedItems.length }})
          </button>
          <button
            type="button"
            :class="{ active: filterTab === 'review' }"
            @click="selectFilterTab('review')"
          >
            Revisar ({{ reviewCount }})
          </button>
          <button
            type="button"
            :class="{ active: filterTab === 'expense' }"
            @click="selectFilterTab('expense')"
          >
            Despesas
          </button>
          <button
            type="button"
            :class="{ active: filterTab === 'income' }"
            @click="selectFilterTab('income')"
          >
            Rendas
          </button>
          <button
            type="button"
            :class="{ active: filterTab === 'investment' }"
            @click="selectFilterTab('investment')"
          >
            Investimentos
          </button>
          <button
            type="button"
            :class="{ active: filterTab === 'ignored' }"
            @click="selectFilterTab('ignored')"
          >
            Ignorados
          </button>
        </div>
        <div class="filter-bar-right">
          <div class="review-search">
            <Search :size="15" class="review-search-icon" aria-hidden="true" />
            <input
              type="search"
              :value="reviewSearch"
              placeholder="Buscar por lançamento, destino, valor ou data…"
              aria-label="Buscar lançamentos na análise"
              @input="onReviewSearchInput(($event.target as HTMLInputElement).value)"
            />
            <button
              v-if="reviewSearch"
              type="button"
              class="review-search-clear"
              aria-label="Limpar busca"
              title="Limpar busca"
              @click="onReviewSearchInput('')"
            >
              <X :size="14" aria-hidden="true" />
            </button>
          </div>
          <div class="review-source-filter">
            <AppSelect
              :model-value="reviewSourceFilter"
              :options="REVIEW_SOURCE_OPTIONS"
              aria-label="Filtrar por tipo de fonte (extrato ou fatura)"
              @update:model-value="(v) => onReviewSourceFilterChange(String(v))"
            />
          </div>
          <div
            v-if="availableMonths.length > 1"
            ref="monthsDropdownRef"
            class="months-filter"
          >
            <button
              type="button"
              class="months-trigger"
              :class="{ open: monthsMenuOpen, filtered: selectedMonths.length < availableMonths.length }"
              :aria-expanded="monthsMenuOpen"
              @click="monthsMenuOpen = !monthsMenuOpen"
            >
              <Calendar :size="14" aria-hidden="true" />
              <span>{{ monthsButtonLabel }}</span>
              <ChevronLeft :size="14" class="months-caret" aria-hidden="true" />
            </button>
            <Transition name="sheet-fade">
              <div
                v-if="monthsMenuOpen"
                class="sheet-backdrop"
                aria-hidden="true"
                @click="monthsMenuOpen = false"
              />
            </Transition>
            <Transition name="dropdown">
            <div v-if="monthsMenuOpen" class="months-popover" role="group" aria-label="Selecionar meses para importar">
              <div class="sheet-chrome" aria-hidden="true">
                <span class="sheet-handle"></span>
                <span class="sheet-title">Meses para importar</span>
              </div>
              <div class="months-popover-head">
                <span>Meses para importar</span>
                <button
                  type="button"
                  class="link-btn"
                  @click="setAllMonths(selectedMonths.length < availableMonths.length)"
                >
                  {{ selectedMonths.length < availableMonths.length ? "Marcar todos" : "Desmarcar" }}
                </button>
              </div>
              <label
                v-for="m in availableMonths"
                :key="m.key"
                class="months-option"
              >
                <input
                  type="checkbox"
                  :checked="selectedMonthsSet.has(m.key)"
                  @change="toggleMonth(m.key)"
                />
                <span class="months-option-label">{{ m.label }}</span>
                <small class="months-option-count">{{ m.count }}</small>
              </label>
            </div>
            </Transition>
          </div>
        </div>
      </div>

      <div v-if="sortedGroupedRows.length" class="table-wrap import-table">
        <table>
          <thead>
            <tr>
              <th class="col-check">
                <input
                  type="checkbox"
                  aria-label="Selecionar todos"
                  :checked="
                    filteredItems.some((i) => i.selected) &&
                    filteredItems.every(
                      (i) =>
                        i.selected ||
                        i.target_type === 'ignore' ||
                        i.target_type === 'transfer' ||
                        i.target_type === 'card_payment',
                    )
                  "
                  @change="
                    toggleAllFiltered(($event.target as HTMLInputElement).checked)
                  "
                />
              </th>
              <SortTh label="Data" column="date" type="date" :sort="reviewSort" @sort="onReviewSort" />
              <SortTh label="Lançamento no extrato" column="desc" type="text" :sort="reviewSort" @sort="onReviewSort" />
              <SortTh label="Valor" column="amount" type="number" :sort="reviewSort" @sort="onReviewSort" />
              <SortTh label="Tipo" column="type" type="text" :sort="reviewSort" @sort="onReviewSort" />
              <SortTh label="Destino e categoria" column="dest" type="text" :sort="reviewSort" @sort="onReviewSort" />
              <th class="col-actions" aria-label="Restaurar"></th>
            </tr>
          </thead>
          <tbody>
            <template v-for="g in pagedGroups" :key="g.key">
              <tr
                :class="{
                  'row-muted': !g.allSelected || g.allAlreadyImported,
                  'row-needs-review': g.needsReview && g.allSelected,
                }"
              >
                <td data-label="Importar" class="col-check">
                  <input
                    type="checkbox"
                    :checked="g.allSelected"
                    :disabled="
                      g.primary.target_type === 'ignore' ||
                      g.primary.target_type === 'transfer' ||
                      g.primary.target_type === 'card_payment'
                    "
                    @change="
                      toggleGroupSelected(
                        g,
                        ($event.target as HTMLInputElement).checked,
                      )
                    "
                  />
                </td>
                <td data-label="Data e origem" class="col-date">
                  <span>{{ g.dateLabel }}</span>
                  <small>{{ g.banksLabel }}</small>
                  <small v-if="g.paymentLabel" class="origin-chip">{{ g.paymentLabel }}</small>
                </td>
                <td data-label="Lançamento" class="col-desc">
                  <div class="desc-head">
                    <span class="desc-text">{{
                      g.count > 1
                        ? g.primary.target_name || g.primary.description
                        : g.primary.description
                    }}</span>
                    <button
                      v-if="g.count > 1"
                      type="button"
                      class="group-toggle"
                      :class="{ open: expandedGroups[g.key] }"
                      :aria-expanded="Boolean(expandedGroups[g.key])"
                      @click="toggleGroupExpand(g.key)"
                    >
                      <span>{{ g.count }} lançamentos</span>
                      <ChevronLeft :size="13" aria-hidden="true" />
                    </button>
                  </div>
                  <div class="reason-row">
                    <span
                      class="reason-badge"
                      :class="'tone-' + (g.needsReview ? g.worstConfidence : suggestionMeta(g.primary, g.anyModified).tone)"
                    >
                      {{
                        g.allAlreadyImported
                          ? "Importado"
                          : g.needsReview
                            ? g.worstConfidence === "low"
                              ? "Revisar"
                              : "Conferir"
                            : suggestionMeta(g.primary, g.anyModified).badge
                      }}
                    </span>
                    <small
                      class="reason-tag"
                      :class="'conf-' + (g.needsReview ? g.worstConfidence : g.primary.confidence)"
                    >
                      {{
                        g.allAlreadyImported
                          ? "Já importado anteriormente"
                          : suggestionMeta(g.primary, g.anyModified).text
                      }}
                    </small>
                  </div>
                </td>
                <td
                  data-label="Valor"
                  class="col-val"
                  :class="{ positive: safePositive(g.totalCents) }"
                >
                  <div>{{ signedMoney(g.totalCents) }}</div>
                  <small v-if="groupOffsetInfo(g)" class="offset-preview">
                    Abatido: {{ money(groupOffsetInfo(g)!.offset.toString()) }} · Líquido:
                    {{ money(groupOffsetInfo(g)!.net.toString()) }}
                  </small>
                </td>
                <td data-label="Tipo" class="col-type">
                  <AppSelect
                    :model-value="g.primary.target_type"
                    aria-label="Tipo de lançamento"
                    :options="targetTypeOptions"
                    @update:model-value="onGroupTypeChange(g, String($event))"
                  />
                </td>
                <td data-label="Destino" class="col-dest">
                  <div
                    v-if="
                      g.primary.target_type !== 'ignore' &&
                      g.primary.target_type !== 'transfer' &&
                      g.primary.target_type !== 'card_payment'
                    "
                    class="dest-fields"
                  >
                    <div
                      v-if="customNameGroupKey === g.key"
                      class="custom-target-row"
                    >
                      <input
                        :value="g.primary.target_name"
                        placeholder="Digite o nome do destino"
                        aria-label="Nome de destino personalizado"
                        @input="
                          onGroupCustomNameInput(
                            g,
                            ($event.target as HTMLInputElement).value,
                          )
                        "
                        @keydown.enter="customNameGroupKey = null"
                        @keydown.escape="customNameGroupKey = null"
                        @blur="customNameGroupKey = null"
                      />
                    </div>
                    <AppSelect
                      v-else
                      :model-value="g.primary.target_name"
                      :placeholder="
                        g.primary.target_type === 'cost_offset'
                          ? 'Escolha a despesa a abater…'
                          : 'Selecione…'
                      "
                      :searchable="true"
                      :search-placeholder="
                        g.primary.target_type === 'cost_offset'
                          ? 'Pesquisar despesa…'
                          : 'Pesquisar destino…'
                      "
                      :aria-label="
                        g.primary.target_type === 'cost_offset'
                          ? 'Despesa a abater'
                          : 'Nome de destino'
                      "
                      :options="targetOptionsForItem(g.primary)"
                      @update:model-value="
                        onGroupTargetSelect(g, String($event))
                      "
                    />
                    <div
                      v-if="g.primary.target_type === 'cost_offset'"
                      class="offset-meta-row"
                    >
                      <small
                        class="offset-hint"
                        :class="{ active: Boolean(g.primary.target_name) }"
                      >
                        {{ 
                          g.primary.target_name
                            ? `Abate ${money(g.totalCents)} de "${g.primary.target_name}"`
                            : 'Selecione qual despesa será abatida'
                        }}
                      </small>
                      <button
                        v-if="g.count === 1 && splitItemId !== g.primary.id"
                        type="button"
                        class="split-offset-btn"
                        title="Repartir o valor desta ajuda entre duas ou mais despesas"
                        @click="openSplitOffset(g.primary)"
                      >
                        <Split :size="12" aria-hidden="true" />
                        Dividir
                      </button>
                    </div>
                    <div
                      v-if="g.count === 1 && splitItemId === g.primary.id"
                      class="split-panel"
                    >
                      <div class="split-panel-head">
                        <span>Dividir {{ money(g.primary.amount_cents) }} entre despesas</span>
                        <small :class="{ ok: splitRemainingCents(g.primary) === 0n, err: splitRemainingCents(g.primary) !== 0n }">
                          Restante: {{ money(splitRemainingCents(g.primary).toString()) }}
                        </small>
                      </div>
                      <div
                        v-for="(sr, sIdx) in splitRows"
                        :key="sIdx"
                        class="split-row"
                      >
                        <AppSelect
                          v-model="sr.target"
                          placeholder="Despesa…"
                          :searchable="true"
                          search-placeholder="Pesquisar despesa…"
                          :options="targetOptionsForItem(g.primary)"
                        />
                        <input
                          v-model="sr.amount"
                          inputmode="decimal"
                          placeholder="0,00"
                          class="split-amount-input"
                          aria-label="Valor da parte em reais"
                        />
                        <button
                          v-if="splitRows.length > 2"
                          type="button"
                          class="split-del-btn"
                          title="Remover parte"
                          @click="removeSplitRow(sIdx)"
                        >
                          <X :size="13" aria-hidden="true" />
                        </button>
                      </div>
                      <div class="split-panel-actions">
                        <button type="button" class="link-btn" @click="addSplitRow">
                          <Plus :size="12" aria-hidden="true" />
                          Adicionar parte
                        </button>
                        <div class="split-panel-right">
                          <button type="button" class="link-btn" @click="closeSplitOffset">
                            Cancelar
                          </button>
                          <button
                            type="button"
                            class="split-apply-btn"
                            :disabled="!canApplySplit(g.primary)"
                            @click="applySplitOffset(g.primary)"
                          >
                            Aplicar divisão
                          </button>
                        </div>
                      </div>
                    </div>
                    <div
                      v-if="g.primary.target_type !== 'cost_offset'"
                      class="dest-sub"
                    >
                      <AppSelect
                        v-if="g.primary.target_type === 'expense'"
                        :model-value="g.primary.category"
                        aria-label="Categoria"
                        :options="expenseCategoryOptions"
                        @update:model-value="
                          onGroupCategoryChange(g, String($event))
                        "
                      />
                      <AppSelect
                        v-else-if="
                          g.primary.target_type === 'investment_deposit' ||
                          g.primary.target_type === 'investment_withdraw'
                        "
                        :model-value="g.primary.category"
                        aria-label="Categoria do investimento"
                        :options="investCategoryOptions"
                        @update:model-value="
                          onGroupCategoryChange(g, String($event))
                        "
                      />
                      <AppSelect
                        v-if="accountOptions.length > 1"
                        :model-value="g.primary.account_id"
                        aria-label="Conta"
                        :options="accountOptions"
                        @update:model-value="
                          onGroupAccountChange(g, String($event))
                        "
                      />
                    </div>
                  </div>
                  <span v-else class="muted-cell">Não será lançado</span>
                </td>
                <td data-label="Ações" class="col-actions actions-cell">
                  <button
                    type="button"
                    class="revert-btn"
                    :disabled="!g.anyModified"
                    :title="
                      g.anyModified
                        ? 'Restaurar sugestão inicial'
                        : 'Sem alterações'
                    "
                    aria-label="Restaurar sugestão inicial"
                    @click="revertGroup(g)"
                  >
                    <RotateCcw :size="15" aria-hidden="true" />
                  </button>
                </td>
              </tr>
              <tr
                v-if="g.count > 1 && expandedGroups[g.key]"
                class="group-detail-row"
              >
                <td colspan="7" class="group-detail-cell">
                  <div class="group-detail-list">
                    <div
                      v-for="sub in g.items"
                      :key="sub.id"
                      class="group-detail-item"
                      :class="{ 'is-search-match': isSubItemSearchMatch(sub) }"
                    >
                      <span class="sub-date">{{ formatDateBr(sub.effective_date) }}</span>
                      <span class="sub-bank">
                        {{ sub.bank || sub.file_name }}
                        <template v-if="sub.payment_method && /^cart[aã]o\b/i.test(sub.payment_method)">
                          · {{ sub.payment_method }}
                        </template>
                      </span>
                      <span class="sub-desc">
                        {{ sub.description }}
                        <small class="sub-reason">
                          {{ sub.already_imported ? "Já importado anteriormente" : sub.reason }}
                        </small>
                      </span>
                      <span
                        class="sub-val"
                        :class="{ positive: safePositive(sub.amount_cents) }"
                      >{{ signedMoney(sub.amount_cents) }}</span>
                      <button
                        type="button"
                        class="unlink-btn"
                        title="Desvincular este lançamento do grupo"
                        @click="unlinkItem(sub)"
                      >
                        <Unlink :size="13" aria-hidden="true" />
                        Desvincular
                      </button>
                    </div>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>

      <div v-else-if="reviewSearch.trim()" class="review-empty-search">
        <span class="import-desc" style="margin: 0">
          Nenhum lançamento encontrado para "{{ reviewSearch.trim() }}".
        </span>
        <button type="button" class="link-btn" @click="onReviewSearchInput('')">
          Limpar busca
        </button>
      </div>
      <p v-else class="import-desc">
        Nenhum lançamento encontrado neste filtro.
      </p>

      <ErrorCard
        v-if="error"
        :error="error"
        variant="banner"
        dismissible
        @dismiss="error = null"
        @retry="apply"
      />

      <div class="bar dialog-footer review-footer">
        <div class="footer-left">
          <div
            v-if="page > 0 || sortedGroupedRows.length > pageSize"
            class="review-pager"
          >
            <button
              type="button"
              class="pager-btn"
              :disabled="page <= 0"
              aria-label="Página anterior"
              title="Página anterior"
              @click="page--"
            >
              <ChevronLeft :size="16" aria-hidden="true" />
            </button>
            <span class="pager-info">
              Página {{ page + 1 }} de
              {{ Math.max(1, Math.ceil(sortedGroupedRows.length / pageSize)) }}
            </span>
            <button
              type="button"
              class="pager-btn"
              :disabled="sortedGroupedRows.length <= (page + 1) * pageSize"
              aria-label="Próxima página"
              title="Próxima página"
              @click="page++"
            >
              <ChevronRight :size="16" aria-hidden="true" />
            </button>
          </div>
        </div>
        <div class="footer-right">
          <button
            v-if="modifiedCount > 0"
            type="button"
            class="revert-all-btn"
            :disabled="busy || applying"
            @click="revertAll"
          >
            <RotateCcw :size="15" aria-hidden="true" />
            Reverter alterações ({{ modifiedCount }})
          </button>
          <button
            type="button"
            :disabled="busy || applying"
            @click="props.inline ? openAnalyses() : (step = 'upload')"
          >
            Voltar
          </button>
          <button
            v-if="selectedCount > 0"
            type="button"
            class="primary"
            :disabled="busy || applying"
            @click="apply"
          >
            <Loader2 v-if="applying" :size="15" class="spin" aria-hidden="true" />
            {{
              applying
                ? "Aplicando…"
                : `Confirmar e aplicar (${selectedCount})`
            }}
          </button>
          <button
            v-else
            type="button"
            class="primary"
            :disabled="busy || applying"
            @click="close"
          >
            Concluir
          </button>
        </div>
      </div>
    </template>
  </component>
</template>

<style scoped>
.import-inline-page {
  display: flex;
  flex-direction: column;
  width: 100%;
  flex: 1 1 0;
  min-height: 0;
  overflow: hidden;
  margin: 0;
}
.import-inline-page > * {
  flex: 0 0 auto;
}
.import-inline-page > .import-table,
.import-inline-page > .analyses-table {
  flex: 0 1 auto;
  min-height: 0;
  max-height: none;
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: var(--divider) transparent;
}
.import-inline-page > .import-table thead th,
.import-inline-page > .analyses-table thead th {
  position: sticky;
  top: 0;
  z-index: 2;
}
.import-inline-page > .upload-files-block {
  flex: 0 1 auto;
  min-height: 0;
  overflow: hidden;
}
.import-inline-page .upload-files-table {
  flex: 0 1 auto;
  min-height: 0;
  max-height: none;
  overflow-y: auto;
}
.import-inline-page .review-footer,
.import-inline-page .upload-footer {
  margin-top: auto;
  padding-top: 14px;
}
.import-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.import-breadcrumb {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 1.05rem;
  font-weight: 600;
}
.crumb-link {
  background: none;
  border: 0;
  padding: 2px 6px;
  min-height: 0;
  color: var(--muted);
  font: inherit;
  cursor: pointer;
  border-radius: var(--radius-item);
}
.crumb-link:hover {
  color: var(--text);
  background: var(--soft);
}
.crumb-sep {
  color: var(--muted);
  opacity: 0.7;
}
.crumb-current {
  color: var(--text);
}
.analyses-empty {
  padding: 36px 16px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  color: var(--muted);
}
.analyses-table td.nowrap {
  white-space: nowrap;
}
.row-action-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  min-height: 0;
  border-radius: var(--radius-control);
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--text);
  font-size: 0.82rem;
  cursor: pointer;
}
.row-action-btn:hover {
  border-color: var(--green);
  color: var(--green);
}
.row-action-btn.danger:hover {
  border-color: var(--danger);
  color: var(--danger);
}
.import-dialog {
  width: min(680px, calc(100vw - 28px));
  max-height: calc(100vh - 36px);
  overflow-y: auto;
  padding: 24px;
}
.import-dialog-wide {
  width: min(1680px, calc(100vw - 32px));
  height: calc(100vh - 28px);
  max-height: calc(100vh - 28px);
  overflow: hidden;
}
.import-dialog-wide[open] {
  display: flex;
  flex-direction: column;
}
.import-dialog-wide > :not(.import-table) {
  flex: 0 0 auto;
}
.import-dialog .card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 0 0 8px;
}
.import-dialog .card-head h2 {
  margin: 0;
  font-size: 1.25rem;
}
.import-desc {
  color: var(--muted);
  font-size: 0.9rem;
  line-height: 1.45;
  margin: 0 0 16px;
}
.sr-file-input {
  display: none;
}
.dropzone {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 18px 20px;
  border: 1.5px dashed var(--divider);
  border-radius: var(--radius-control);
  background: var(--surface-alt, var(--soft));
  cursor: pointer;
  transition: border-color 0.15s var(--ease-out), background-color 0.15s var(--ease-out);
}
.dropzone:hover,
.dropzone:focus-visible {
  border-color: var(--green);
  outline: none;
}
.dropzone.active,
.dropzone.filled {
  border-style: solid;
  border-color: var(--green);
  background: color-mix(in srgb, var(--green) 6%, var(--panel));
}
.dropzone-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 44px;
  height: 44px;
  border-radius: var(--radius-control);
  background: color-mix(in srgb, var(--green) 12%, transparent);
  color: var(--green);
  flex-shrink: 0;
}
.dropzone-text {
  display: flex;
  flex-direction: column;
  gap: 3px;
  flex: 1;
  min-width: 0;
}
.dropzone-text strong {
  font-size: 0.95rem;
}
.dropzone-text small {
  color: var(--muted);
  font-size: 0.82rem;
}
.upload-options-row {
  display: grid;
  grid-template-columns: minmax(220px, 280px) minmax(0, 1fr);
  gap: 14px;
  align-items: end;
  margin-top: 16px;
}
@media (max-width: 720px) {
  .upload-options-row {
    grid-template-columns: 1fr;
  }
}
.source-kind-field,
.password-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 0;
}
.upload-files-block {
  display: flex;
  flex-direction: column;
  margin-top: 20px;
  min-height: 0;
}
.upload-files-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
  flex-shrink: 0;
}
.upload-files-title {
  display: flex;
  align-items: baseline;
  gap: 10px;
  flex-wrap: wrap;
}
.upload-files-title h3 {
  margin: 0;
  font-size: 0.95rem;
  font-weight: 600;
  color: var(--text);
}
.upload-files-meta {
  font-size: 0.82rem;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.upload-files-table {
  max-height: 280px;
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: var(--divider) transparent;
}
.upload-files-table thead th {
  position: sticky;
  top: 0;
  z-index: 1;
}
.upload-files-table th.col-idx,
.upload-files-table td.col-idx {
  width: 52px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.upload-files-table th.col-source,
.upload-files-table td.col-source {
  width: 186px;
  min-width: 168px;
}
.upload-files-table th.col-fmt,
.upload-files-table td.col-fmt {
  width: 104px;
  white-space: nowrap;
}
.upload-files-table th.col-size,
.upload-files-table td.col-size {
  width: 112px;
  text-align: right;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.upload-files-table td.actions-cell {
  width: 72px;
  text-align: center;
}
.upload-file-cell {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.upload-file-cell svg {
  color: var(--muted);
  flex-shrink: 0;
}
.upload-file-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.file-ext-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--divider);
  background: var(--surface-alt, var(--soft));
  color: var(--muted);
  font-size: 0.74rem;
  font-weight: 600;
  letter-spacing: 0.02em;
}
.upload-files-empty-cell {
  text-align: center !important;
  padding: 36px 16px !important;
  color: var(--muted);
  font-size: 0.88rem;
}
.import-inline-page .upload-footer {
  margin-top: 16px;
  flex-shrink: 0;
}
.analyzing-box {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 18px 20px;
  border: 1px solid var(--divider);
  border-radius: var(--radius-control);
  background: var(--surface-alt, var(--soft));
  margin: 8px 0 4px;
}
.analyzing-head {
  display: flex;
  align-items: center;
  gap: 12px;
}
.analyzing-head strong {
  display: block;
  font-size: 0.98rem;
}
.analyzing-head small {
  color: var(--muted);
  font-size: 0.85rem;
}
.analyzing-icon {
  color: var(--green);
  flex-shrink: 0;
}
.progress-track {
  position: relative;
  height: 6px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--green) 14%, transparent);
  overflow: hidden;
}
.progress-bar {
  position: absolute;
  inset: 0 auto 0 0;
  width: 42%;
  border-radius: 999px;
  background: var(--green);
  animation: import-progress 1.15s ease-in-out infinite;
}
@keyframes import-progress {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(340%);
  }
}
.stage-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.stage-list li {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 0.86rem;
  color: var(--muted);
}
.stage-list li.active {
  color: var(--text);
  font-weight: 500;
}
.stage-list li.done {
  color: var(--green);
}
.stage-dot {
  width: 7px;
  height: 7px;
  margin: 0 4px;
  border-radius: 999px;
  background: var(--divider);
  display: inline-block;
}
.spin {
  animation: spin 0.9s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.review-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 0.88rem;
  color: var(--muted);
  margin-bottom: 12px;
}
.review-summary strong {
  font-size: inherit;
  font-weight: 600;
  color: var(--text);
  background: none;
  padding: 0;
}
.review-summary-left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.link-btn {
  padding: 3px 10px;
  border: 1px solid var(--divider);
  border-radius: var(--radius-control);
  background: var(--panel);
  color: var(--text);
  font-size: 0.8rem;
  cursor: pointer;
}
.link-btn:hover {
  border-color: var(--green);
  color: var(--green);
}
.files-summary-list {
  list-style: none;
  margin: 0 0 12px;
  padding: 10px 12px;
  border: 1px solid var(--divider);
  border-radius: var(--radius-control);
  background: var(--surface-alt, var(--soft));
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 6px 14px;
  max-height: 150px;
  overflow-y: auto;
}
.files-summary-list li {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 0.82rem;
  min-width: 0;
  flex-wrap: wrap;
}
.file-meta {
  color: var(--muted);
  font-size: 0.76rem;
  overflow-wrap: anywhere;
}
.file-summary-source {
  margin-left: auto;
  width: 158px;
  flex-shrink: 0;
}
.review-source-filter {
  width: 168px;
  flex-shrink: 0;
}
.st-ok {
  color: var(--green);
  flex-shrink: 0;
}
.st-warn {
  color: var(--warn);
  flex-shrink: 0;
}
.st-err {
  color: var(--danger);
  flex-shrink: 0;
}
.review-hint {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--green);
  font-weight: 500;
}
.locked-banner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--divider);
  border-radius: var(--radius-control);
  background: var(--surface-alt, var(--soft));
  margin-bottom: 12px;
}
.locked-info {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  flex: 1;
  min-width: 200px;
}
.locked-info strong {
  display: block;
  font-size: 0.9rem;
}
.locked-info small {
  color: var(--muted);
  font-size: 0.8rem;
}
.locked-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.locked-actions input {
  width: 190px;
  margin: 0;
}
.warn-line {
  font-size: 0.84rem;
  color: var(--danger);
  margin: 0 0 10px;
}
.failed-files-box {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  margin-bottom: 12px;
  border-radius: var(--radius-popover);
  border: 1px solid color-mix(in srgb, var(--danger) 32%, var(--divider));
  border-left: 3px solid var(--danger);
  background: color-mix(in srgb, var(--danger) 7%, var(--panel));
  color: var(--text);
  font-size: 0.85rem;
}
.failed-files-box > svg {
  color: var(--danger);
  flex-shrink: 0;
  margin-top: 2px;
}
.failed-files-box ul {
  margin: 6px 0 0;
  padding-left: 16px;
  list-style: disc;
  display: grid;
  gap: 3px;
}
.applying-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-radius: var(--radius-control);
  background: var(--surface-alt, var(--soft));
  border: 1px solid var(--divider);
  color: var(--text);
  font-size: 0.88rem;
  margin-bottom: 12px;
}
.apply-success {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 12px 14px;
  border-radius: var(--radius-popover);
  background: color-mix(in srgb, var(--green) 12%, transparent);
  color: var(--green);
  font-size: 0.88rem;
  margin-bottom: 12px;
}
.apply-success strong {
  display: block;
  font-size: inherit;
  background: none;
  padding: 0;
}
.apply-success small {
  display: block;
  color: var(--text);
  opacity: 0.82;
  margin-top: 2px;
  font-weight: 400;
}
.filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  margin-bottom: 12px;
}
.filter-bar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1 1 280px;
  justify-content: flex-end;
  min-width: 0;
}
.review-search {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1 1 240px;
  max-width: 380px;
  min-width: 180px;
}
.review-search-icon {
  position: absolute;
  left: 11px;
  color: var(--muted);
  pointer-events: none;
}
.review-search input {
  width: 100%;
  margin: 0;
  padding: 7px 32px 7px 33px;
  min-height: 36px;
  font-size: 0.85rem;
  border-radius: var(--radius-control);
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--text);
  caret-color: var(--text);
}
.review-search input::-webkit-search-cancel-button {
  -webkit-appearance: none;
  appearance: none;
}
.review-search-clear {
  position: absolute;
  right: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  min-height: 0;
  padding: 0;
  border: 0;
  border-radius: var(--radius-item);
  background: transparent;
  color: var(--muted);
  cursor: pointer;
}
.review-search-clear:hover {
  color: var(--text);
  background: var(--soft);
}
.review-empty-search {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin: 12px 0;
}
.draft-status {
  font-size: 0.8rem;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.draft-status.saving {
  color: var(--green);
}
.filter-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.filter-pills button {
  padding: 6px 12px;
  border-radius: var(--radius-control);
  font-size: 0.84rem;
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--text);
}
.filter-pills button.active {
  background: var(--green);
  border-color: var(--green);
  color: var(--on-primary);
}
.months-filter {
  position: relative;
  flex-shrink: 0;
}
.months-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: var(--radius-control);
  font-size: 0.84rem;
  font-weight: 500;
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--text);
  cursor: pointer;
}
.months-trigger.filtered {
  border-color: var(--green);
  color: var(--green);
  background: var(--soft);
}
.months-caret {
  transform: rotate(0deg);
  transition: transform 0.16s var(--ease-out);
}
.months-trigger.open .months-caret {
  transform: rotate(-90deg);
}
.months-popover {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 30;
  min-width: 220px;
  padding: 8px;
  border-radius: var(--radius-popover);
  border: 1px solid var(--divider);
  background: var(--panel);
  box-shadow: var(--shadow-md);
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.months-popover-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 2px 6px 6px;
  border-bottom: 1px solid var(--divider);
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--muted);
}
.months-popover-head .link-btn {
  font-size: 0.76rem;
  padding: 0;
  border: 0;
  background: none;
  color: var(--green);
  cursor: pointer;
}
.months-option {
  display: flex;
  flex-direction: row;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--radius-item);
  cursor: pointer;
  font-size: 0.85rem;
  color: var(--text);
  margin: 0;
}
.months-option:hover {
  background: var(--soft);
}
.months-option input[type="checkbox"] {
  width: 15px;
  height: 15px;
  margin: 0;
  accent-color: var(--green);
  cursor: pointer;
}
.months-option-label {
  flex: 1 1 auto;
  font-variant-numeric: tabular-nums;
}
.months-option-count {
  font-size: 0.76rem;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.import-table {
  flex: 1 1 auto;
  min-height: 0;
  max-height: none;
  overflow-x: hidden;
  overflow-y: auto;
}
.import-table table {
  width: 100%;
  table-layout: fixed;
}
.col-check {
  width: 42px;
  text-align: center;
}
.import-table thead th:nth-child(2),
.col-date {
  width: 13%;
  overflow-wrap: anywhere;
}
.col-date small,
.col-desc small {
  display: block;
  font-size: 0.78rem;
  color: var(--muted);
  margin-top: 2px;
}
.import-table thead th:nth-child(3),
.col-desc {
  width: 28%;
  overflow-wrap: anywhere;
}
.desc-text {
  display: block;
  font-size: 0.88rem;
  line-height: 1.3;
}
.origin-chip {
  display: inline-block;
  margin-top: 4px;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--divider);
  background: var(--surface-alt);
  color: var(--muted);
  font-size: 0.72rem;
  font-weight: 600;
}
.reason-row {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}
.reason-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  font-size: 0.7rem;
  font-weight: 600;
  white-space: nowrap;
  border: 1px solid transparent;
}
.reason-badge.tone-high {
  background: color-mix(in srgb, var(--green) 12%, transparent);
  color: var(--green);
  border-color: color-mix(in srgb, var(--green) 26%, transparent);
}
.reason-badge.tone-medium {
  background: color-mix(in srgb, var(--warn) 14%, transparent);
  color: var(--warn);
  border-color: color-mix(in srgb, var(--warn) 32%, transparent);
}
.reason-badge.tone-low {
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  color: var(--danger);
  border-color: color-mix(in srgb, var(--danger) 30%, transparent);
}
.reason-badge.tone-muted {
  background: var(--surface-alt);
  color: var(--muted);
  border-color: var(--divider);
}
.reason-tag.conf-high {
  color: var(--green);
}
.reason-tag.conf-medium {
  color: var(--warn);
}
.reason-tag.conf-low {
  color: var(--danger);
  font-weight: 500;
}
.import-table tbody tr.row-needs-review td:first-child {
  box-shadow: inset 3px 0 0 var(--warn);
}
.sub-reason {
  display: block;
  margin-top: 2px;
  font-size: 0.74rem;
  font-weight: 400;
  color: var(--muted);
}
.import-table thead th:nth-child(4),
.col-val {
  width: 11%;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.col-val.positive {
  color: var(--green);
}
.import-table thead th:nth-child(5),
.col-type {
  width: 13%;
}
.col-dest {
  width: auto;
  min-width: 0;
}
.dest-fields {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  min-width: 0;
}
.col-type :deep(.app-select),
.dest-fields :deep(.app-select),
.dest-fields :deep(.app-select-trigger),
.col-type :deep(.app-select-trigger) {
  width: 100%;
  max-width: 100%;
  min-width: 0;
}
.dest-fields :deep(.app-select-value),
.col-type :deep(.app-select-value) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.desc-head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.group-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border: 1px solid var(--divider);
  border-radius: 999px;
  background: var(--bg);
  color: var(--green);
  font-size: 0.75rem;
  font-weight: 600;
  cursor: pointer;
}
.group-toggle svg {
  transform: rotate(0deg);
  transition: transform 0.16s ease;
}
.group-toggle.open svg {
  transform: rotate(-90deg);
}
.group-detail-row td.group-detail-cell {
  padding: 0;
  background: var(--bg);
}
.group-detail-list {
  display: flex;
  flex-direction: column;
  padding: 6px 14px 8px 42px;
  gap: 4px;
}
.group-detail-item {
  display: grid;
  grid-template-columns: 88px 110px 1fr auto auto;
  align-items: center;
  gap: 10px;
  padding: 5px 8px;
  border-radius: var(--radius-item);
  background: var(--panel);
  border: 1px solid var(--divider);
  font-size: 0.82rem;
}
.group-detail-item.is-search-match {
  border-color: var(--green);
  background: color-mix(in srgb, var(--green) 8%, var(--panel));
}
.sub-date {
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.sub-bank {
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sub-desc {
  font-weight: 500;
  word-break: break-word;
}
.sub-val {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.sub-val.positive {
  color: var(--green);
}
.unlink-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border: 1px solid var(--divider);
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--muted);
  font-size: 0.76rem;
  cursor: pointer;
}
.unlink-btn:hover {
  color: var(--danger);
  border-color: var(--danger);
}
.custom-target-row input {
  width: 100%;
  margin: 0;
  padding: 6px 10px;
  font-size: 0.85rem;
}
.dest-sub {
  display: flex;
  gap: 6px;
}
.dest-sub > * {
  flex: 1;
  min-width: 0;
}
.col-actions {
  width: 46px;
  text-align: center;
}
.revert-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: var(--radius-item);
  background: transparent;
  color: var(--muted);
  cursor: pointer;
}
.revert-btn:hover:not(:disabled) {
  color: var(--green);
  border-color: var(--divider);
  background: var(--panel);
}
.revert-btn:disabled {
  opacity: 0.25;
  cursor: default;
}
/* Never set opacity on <tr>: it creates a stacking context that traps AppSelect dropdowns. */
.row-muted .col-date,
.row-muted .col-desc,
.row-muted .col-val,
.row-muted .muted-cell {
  opacity: 0.55;
}
.muted-cell {
  color: var(--muted);
  font-size: 0.84rem;
}
.offset-preview {
  display: block;
  margin-top: 3px;
  font-size: 0.74rem;
  font-weight: 500;
  color: var(--green);
  white-space: nowrap;
}
.offset-meta-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 2px;
}
.offset-hint {
  display: block;
  font-size: 0.78rem;
  color: var(--muted);
  padding-left: 4px;
}
.offset-hint.active {
  color: var(--green);
  font-weight: 500;
}
.split-offset-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  min-height: 0;
  border-radius: var(--radius-control);
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--text);
  font-size: 0.74rem;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
}
.split-offset-btn:hover {
  border-color: var(--green);
  color: var(--green);
}
.split-panel {
  margin-top: 6px;
  padding: 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--divider);
  background: var(--soft);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.split-panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 0.78rem;
  font-weight: 600;
  color: var(--text);
}
.split-panel-head small.ok {
  color: var(--green);
}
.split-panel-head small.err {
  color: var(--danger);
}
.split-row {
  display: grid;
  grid-template-columns: 1fr 92px auto;
  gap: 6px;
  align-items: center;
}
.split-amount-input {
  width: 100%;
  padding: 5px 8px;
  font-size: 0.82rem;
  border-radius: var(--radius-control);
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--text);
  font-variant-numeric: tabular-nums;
}
.split-del-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  min-height: 0;
  border-radius: var(--radius-item);
  border: 1px solid var(--divider);
  background: var(--panel);
  color: var(--muted);
  cursor: pointer;
}
.split-del-btn:hover {
  color: var(--danger);
  border-color: var(--danger);
}
.split-panel-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 2px;
}
.split-panel-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.split-apply-btn {
  padding: 4px 10px;
  min-height: 0;
  border-radius: var(--radius-control);
  border: 0;
  background: var(--green);
  color: var(--on-primary);
  font-size: 0.78rem;
  font-weight: 600;
  cursor: pointer;
}
.split-apply-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
.review-pager {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
dialog.import-dialog .bar.review-footer button.pager-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  min-width: 34px;
  height: 34px;
  min-height: 34px;
  padding: 0;
  border: 1px solid var(--divider);
  border-radius: var(--radius-item);
  background: var(--panel);
  color: var(--text);
  flex-shrink: 0;
  cursor: pointer;
}
dialog.import-dialog .bar.review-footer button.pager-btn:hover:not(:disabled) {
  border-color: var(--green);
  color: var(--green);
  background: var(--soft);
}
dialog.import-dialog .bar.review-footer button.pager-btn:disabled {
  opacity: 0.35;
  cursor: default;
}
dialog.import-dialog .bar.review-footer button.pager-btn svg {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  display: block;
}
.pager-info {
  font-size: 0.84rem;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.dialog-footer {
  margin-top: 18px;
  justify-content: flex-end;
}
dialog.import-dialog .bar.review-footer {
  width: 100%;
  margin: 12px 0 0;
  padding: 12px 0 0;
  border-top: 1px solid var(--divider);
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.footer-left,
.footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.footer-left {
  margin-right: auto;
}
.revert-all-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 0.86rem;
}

@media (max-width: 767px) {
  .import-inline-page {
    overflow: visible;
  }
  .import-inline-page > .import-table,
  .import-inline-page > .analyses-table,
  .import-inline-page > .upload-files-block,
  .import-inline-page .upload-files-table {
    overflow: visible;
    max-height: none;
  }
  .dropzone {
    flex-direction: column;
    align-items: flex-start;
    padding: 16px;
    gap: 12px;
  }
  .dropzone .card-action {
    width: 100%;
    justify-content: center;
    min-height: 44px;
  }
  .locked-actions {
    width: 100%;
    flex-wrap: wrap;
  }
  .locked-actions input {
    flex: 1 1 180px;
    width: 100%;
    min-height: 44px;
    font-size: 16px;
  }
  .locked-actions button {
    min-height: 44px;
  }
  .filter-bar {
    flex-direction: column;
    align-items: stretch;
  }
  .filter-pills {
    flex-wrap: nowrap;
    overflow-x: auto;
    scrollbar-width: none;
    padding-bottom: 2px;
  }
  .filter-pills::-webkit-scrollbar {
    display: none;
  }
  .filter-pills button {
    flex: 0 0 auto;
    min-height: 40px;
  }
  .filter-bar-right {
    flex: 1 1 auto;
    width: 100%;
    flex-wrap: wrap;
  }
  .review-search {
    max-width: none;
    min-width: 0;
    flex: 1 1 100%;
  }
  .review-search input {
    min-height: 44px;
    font-size: 16px;
  }
  .months-filter {
    width: 100%;
  }
  .months-trigger {
    width: 100%;
    min-height: 44px;
    justify-content: space-between;
  }
  .months-popover {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    top: auto;
    z-index: 1000;
    min-width: 0;
    width: 100%;
    max-height: 72dvh;
    overflow-y: auto;
    border-radius: var(--radius-surface) var(--radius-surface) 0 0;
    border-bottom: 0;
    padding: 8px 14px calc(16px + env(safe-area-inset-bottom));
    box-shadow: 0 -10px 32px rgb(0 0 0 / 28%);
  }
  .months-option {
    min-height: 44px;
    font-size: 0.94rem;
  }
  .import-table table {
    table-layout: auto;
  }
  .import-table .col-check,
  .import-table .col-date,
  .import-table .col-desc,
  .import-table .col-val,
  .import-table .col-type,
  .import-table .col-dest,
  .import-table .col-actions {
    width: auto !important;
    text-align: left;
  }
  .import-table tbody > tr > td.col-desc,
  .import-table tbody > tr > td.col-type,
  .import-table tbody > tr > td.col-dest {
    flex-direction: column;
    align-items: stretch;
    text-align: left;
    gap: 6px;
  }
  .import-table tbody > tr > td.col-date {
    flex-wrap: wrap;
  }
  .import-table tbody > tr > td.col-check input[type="checkbox"] {
    width: 22px;
    height: 22px;
  }
  .import-table .dest-sub {
    flex-direction: column;
  }
  .import-table .revert-btn {
    width: 44px;
    height: 44px;
  }
  .group-detail-list {
    padding: 4px 0;
    gap: 8px;
  }
  .group-detail-item {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 6px;
    padding: 10px 12px;
  }
  .sub-bank {
    white-space: normal;
  }
  .unlink-btn {
    align-self: flex-start;
    min-height: 38px;
    padding: 6px 12px;
  }
  .split-row {
    grid-template-columns: 1fr;
  }
  .review-footer,
  .upload-footer {
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
  }
  .footer-left,
  .footer-right {
    width: 100%;
    margin-right: 0;
    flex-wrap: wrap;
    justify-content: space-between;
  }
  .footer-right > button,
  .upload-footer > button {
    flex: 1 1 auto;
    min-height: 46px;
  }
  .review-pager {
    width: 100%;
    justify-content: space-between;
  }
  .review-pager .pager-btn {
    width: 44px !important;
    min-width: 44px !important;
    height: 44px !important;
    min-height: 44px !important;
  }
  .import-head .bar {
    width: 100%;
  }
  .import-head .bar > button {
    flex: 1 1 auto;
    min-height: 44px;
  }
  .upload-files-table .upload-file-name {
    white-space: normal;
    overflow-wrap: anywhere;
  }
}
</style>

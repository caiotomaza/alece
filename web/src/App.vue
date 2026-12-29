<script setup lang="ts">
import Plan from "./features/planning/Plan.vue";
import Group from "./features/expenses/Group.vue";
import Mail from "./features/settings/Mail.vue";
import SettingsAccount from "./features/settings/SettingsAccount.vue";
import SettingsAccounts from "./features/settings/SettingsAccounts.vue";
import SettingsProfiles from "./features/settings/SettingsProfiles.vue";
import SettingsLogs from "./features/settings/SettingsLogs.vue";
import SettingsBackup from "./features/settings/SettingsBackup.vue";
import SettingsUpdates from "./features/settings/SettingsUpdates.vue";
import SettingsHosting from "./features/settings/SettingsHosting.vue";
import Combined from "./features/reports/Combined.vue";
import ImportPanel from "./features/imports/Import.vue";
import ExpenseTrend from "./components/ExpenseTrend.vue";
import Investments from "./features/investments/Investments.vue";
import { portfolio, reserveBase } from "./features/investments/portfolio";
import {
  smartExpenseDefaults,
  smartIncomeDefaults,
} from "./smartDefaults";
import RowActions from "./components/RowActions.vue";
import DeleteDialog from "./components/DeleteDialog.vue";
import {
  ArrowLeft,
  UserRound,
  Palette,
  FolderKey,
  Globe,
  BookOpen,
  Github,
  Mail as MailIcon,
  ScrollText,
  HardDriveDownload,
  RefreshCw,
  Server,
  Banknote,
  CheckCircle2,
  Loader2,
  WifiOff,
} from "lucide-vue-next";
import AleceLogo from "./components/AleceLogo.vue";
import AppSelect from "./components/AppSelect.vue";
import DonutChart, { type DonutSlice } from "./components/DonutChart.vue";
import ExpenseRankingChart, { type ExpenseRankingItem } from "./components/ExpenseRankingChart.vue";
import SidebarMenu from "./components/SidebarMenu.vue";
import HelpPanel from "./components/HelpPanel.vue";
import BalancesModal from "./components/BalancesModal.vue";
import ErrorCard from "./components/ErrorCard.vue";
import FieldError from "./components/FieldError.vue";
import SortTh from "./components/SortTh.vue";
import { createSortState, sortRows, toggleSort, type SortType } from "./lib/tableSort";
import { AppError } from "./lib/errors";
import {
  focusFirstInvalidField,
  hasFieldErrors,
  parseMoneyInput,
  validateDateISO,
  validateEmail,
  validateInstallment,
  validateNasUrlInput,
  validatePassword,
  validatePositiveInt,
  validateRequiredText,
  validateUsername,
  type FieldErrors,
} from "./lib/validation";
import {
  clearNasSessionToken,
  isDesktopClient,
  loadConnectionConfig,
  saveConnectionConfig,
  setNasSessionToken,
  testNasConnection,
  type ConnectionMode,
} from "./lib/connection";
import { useAvatarUrl } from "./lib/avatar";
import { checkServerReachable, syncThemeColorMeta } from "./lib/pwa";
import { ref, reactive, computed, watch, onMounted, onUnmounted, nextTick } from "vue";
import {
  Menu,
  ChevronLeft,
  ArrowDownLeft,
  ArrowUpRight,
  LayoutDashboard,
  Wallet,
  Landmark,
  ArrowLeftRight,
  TrendingUp,
  Users,
  Receipt,
  LogOut,
  Plus,
  ChevronRight,
  Settings,
  HelpCircle,
  PanelLeftClose,
  Table2,
} from "lucide-vue-next";
import {
  requestId,
  api,
  money,
  signedMoney,
  cents,
  today,
  fifthBusinessDay,
  prevYearMonth,
  coalesceExpenseTrend,
  buildExpenseTargetOptions,
  computeExpenseStatus as calcExpenseStatus,
  computeExpenseOutOfPocketCents,
  computeGroupRemainingCents,
  computeRemainingBalanceAfterMonth,
} from "./finance";
type Row = Record<string, any>;
const nav = [
  "Visão geral",
  "Saldos",
  "Movimentações",
  "Despesas",
  "",
  "Faturas",
  "Perfis",
  "Configurações",
  "Investimentos",
];
const primaryNav = [
  { label: "Visão geral", page: 0, icon: LayoutDashboard },
  { label: "Despesas", page: 3, icon: Receipt },
  { label: "Investimentos", page: 8, icon: TrendingUp },
  { label: "Movimentações", page: 2, icon: ArrowLeftRight },
];
const validPages = [0, 2, 3, 5, 7, 8];
const savedPage = Number(localStorage.getItem("alece_last_page"));
const page = ref(validPages.includes(savedPage) ? savedPage : 0),
  user = ref<Row>(),
  mode = ref(""),
  profile = ref(""),
  month = ref(today().slice(0, 7)),
  busy = ref(false),
  error = ref<unknown>(null),
  notice = ref("");
const accessFormEl = ref<HTMLFormElement | null>(null);
const accessErrors = reactive<FieldErrors>({});
const formErrors = reactive<FieldErrors>({});
const onboardingErr = ref("");
const pendingErrors = reactive<FieldErrors>({});
const invoiceErrors = reactive<FieldErrors>({});
function clearErrorsMap(map: FieldErrors) {
  for (const k of Object.keys(map)) delete map[k];
}
function clearFormField(key: string) {
  if (formErrors[key]) delete formErrors[key];
}
function clearAccessField(key: string) {
  if (accessErrors[key]) delete accessErrors[key];
}
const profiles = ref<Row[]>([]),
  data = ref<Row>({}),
  codes = ref<string[]>([]),
  week = ref(0);
const form = ref(""),
  keepAddingExpense = ref(false),
  v = ref<Row>({}),
  target = ref<Row>({}),
  dialog = ref<HTMLDialogElement>(),
  balancesModal = ref<InstanceType<typeof BalancesModal> | null>(null),
  planEditor = ref<InstanceType<typeof Plan> | null>(null),
  expenseGroupDialog = ref<InstanceType<typeof Group> | null>(null),
  importPanel = ref<InstanceType<typeof ImportPanel> | null>(null),
  movementsView = ref<"list" | "import">("list"),
  expenseListView = ref<"table" | "chart">("table"),
  isDenseView = computed(() => page.value === 2 && movementsView.value === "import"),
  isTabletViewport = ref(false),
  tabletSidebarExpanded = ref(false),
  sidebarCollapsedPref = ref(localStorage.getItem("alece_sidebar_collapsed") === "1"),
  denseSidebarExpanded = ref(false),
  sidebarCollapsed = computed(() =>
    isDenseView.value
      ? !denseSidebarExpanded.value
      : isTabletViewport.value
        ? !tabletSidebarExpanded.value
        : sidebarCollapsedPref.value,
  ),
  noBalanceDialog = ref<HTMLDialogElement | null>(null),
  pendingIncomeDialog = ref<HTMLDialogElement | null>(null),
  pendingIncomeItem = ref<Row | null>(null),
  pendingIncomeForm = ref<Row>({}),
  shownPendingIncomes = new Set<string>(),
  invoiceReminderDialog = ref<HTMLDialogElement | null>(null),
  invoiceReminder = ref<{
    month: string;
    monthLabel: string;
    items: Row[];
    totalCents: bigint;
    cards: string[];
  } | null>(null),
  invoiceReminderAccount = ref(""),
  invoiceReminderDate = ref(today()),
  checkedInvoiceReminders = new Set<string>(),
  unpayDialog = ref<HTMLDialogElement | null>(null),
  unpayTarget = ref<{
    name: string;
    eventIds: string[];
    totalCents: bigint;
  } | null>(null);
watch(isDenseView, (dense) => {
  if (!dense) denseSidebarExpanded.value = false;
});
function toggleSidebar() {
  if (isDenseView.value) {
    denseSidebarExpanded.value = !denseSidebarExpanded.value;
    return;
  }
  if (isTabletViewport.value) {
    tabletSidebarExpanded.value = !tabletSidebarExpanded.value;
    return;
  }
  sidebarCollapsedPref.value = !sidebarCollapsedPref.value;
  localStorage.setItem(
    "alece_sidebar_collapsed",
    sidebarCollapsedPref.value ? "1" : "0",
  );
}
function expandSidebarFromBrand() {
  if (sidebarCollapsed.value) toggleSidebar();
}
const settings = ref(localStorage.getItem("alece_last_settings") || "Aparência");
function selectSettingsTab(label: string) {
  settings.value = label;
  localStorage.setItem("alece_last_settings", label);
}
const runtimeMode = ref<string>("");
const isServerMode = computed(() => runtimeMode.value === "docker-nas");
const admin = computed(() => user.value?.Role === "admin");
const settingsNav = computed(() => [
  { label: "Voltar", icon: ArrowLeft, page: 0 },
  { label: "Aparência", icon: Palette, page: 7 },
  { label: "Conta", icon: UserRound, page: 7 },
  ...(admin.value
    ? [
        { label: "Contas", icon: Users, page: 7 },
        { label: "Perfis", icon: FolderKey, page: 7 },
        { label: "E-mail", icon: MailIcon, page: 7 },
        { label: "Logs", icon: ScrollText, page: 7 },
        { label: "Backup", icon: HardDriveDownload, page: 7 },
        { label: "Atualização", icon: RefreshCw, page: 7 },
        ...(isServerMode.value
          ? [{ label: "Hospedagem", icon: Server, page: 7 }]
          : []),
      ]
    : []),
]);
function ensureValidSettingsTab() {
  const allowed = settingsNav.value.some(
    (item) => item.page === 7 && item.label === settings.value,
  );
  if (!allowed) {
    selectSettingsTab("Aparência");
  }
}
watch(settingsNav, ensureValidSettingsTab);
const savedTheme = localStorage.getItem("theme");
const theme = ref(
  savedTheme === "light" || savedTheme === "dark"
    ? savedTheme
    : "auto",
);
const history = computed(() =>
  (data.value.history || [])
    .filter(
      (item: Row) =>
        !week.value ||
        Math.min(4, Math.ceil(Number(item.Date.slice(-2)) / 7)) === week.value,
    )
    .slice()
    .sort((a: Row, b: Row) =>
      String(b.Date || "").localeCompare(String(a.Date || "")),
    ),
);
const importedMovements = computed(() =>
  (data.value.importedMovements || [])
    .filter(
      (item: Row) =>
        !week.value ||
        Math.min(4, Math.ceil(Number(String(item.date || "").slice(-2)) / 7)) ===
          week.value,
    )
    .slice()
    .sort((a: Row, b: Row) =>
      String(b.date || "").localeCompare(String(a.date || "")),
    ),
);
function formatDateBR(iso: string) {
  const s = String(iso || "").slice(0, 10);
  return /^\d{4}-\d{2}-\d{2}$/.test(s) ? s.split("-").reverse().join("/") : s || "—";
}
function isPositiveMovement(rawCents: string) {
  try {
    return BigInt(rawCents || "0") > 0n;
  } catch {
    return false;
  }
}
function formatMovementValue(rawCents: string) {
  try {
    return signedMoney(rawCents || "0");
  } catch {
    return money(rawCents || "0");
  }
}
const periods = computed(() =>
  [
    ...new Set<string>([
      ...(data.value.periods || []),
      today().slice(0, 7),
      month.value,
    ]),
  ]
    .filter(Boolean)
    .sort()
    .reverse(),
);
const MONTH_SHORT = [
  "jan",
  "fev",
  "mar",
  "abr",
  "mai",
  "jun",
  "jul",
  "ago",
  "set",
  "out",
  "nov",
  "dez",
];
function formatMonthLabel(ym: string) {
  const [y, m] = ym.split("-");
  if (!y || !m) return ym;
  return `${m.padStart(2, "0")}/${y}`;
}
function formatBrDate(iso: string) {
  if (!iso || !/^\d{4}-\d{2}-\d{2}$/.test(iso)) return iso || "";
  return `${iso.slice(8, 10)}/${iso.slice(5, 7)}/${iso.slice(0, 4)}`;
}
function formatShortDate(iso: string) {
  if (!iso || iso.length < 10) return iso || "—";
  const m = Number(iso.slice(5, 7));
  const d = iso.slice(8, 10);
  return `${d} ${MONTH_SHORT[(m || 1) - 1] || ""}`;
}
const PROFILE_EMOJI_OPTIONS = ["🏠", "👤", "💼", "💳", "🌱", "👨‍👩‍👧", "💰", "🎯"];
function loadProfileEmojis(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem("alece_profile_emojis") || "{}");
  } catch {
    return {};
  }
}
const profileEmojis = ref<Record<string, string>>(loadProfileEmojis());
function getProfileEmoji(id?: string): string {
  if (!id) return "";
  const remote = profiles.value.find((p) => p.id === id)?.emoji;
  if (remote) return remote;
  return profileEmojis.value[id] || "";
}
function setProfileEmoji(id: string, emoji: string) {
  const next = { ...profileEmojis.value };
  if (emoji) next[id] = emoji;
  else delete next[id];
  profileEmojis.value = next;
  localStorage.setItem("alece_profile_emojis", JSON.stringify(next));
}
const userInitials = computed(() => {
  const parts = String(user.value?.DisplayName || "U")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  if (!parts.length) return "U";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
});
const rawUserAvatarUrl = computed(() => {
  if (!user.value?.AvatarPath || !user.value?.ID) return "";
  const v = encodeURIComponent(
    user.value.AvatarUpdatedAt || user.value.AvatarPath,
  );
  return `/api/avatar/${encodeURIComponent(user.value.ID)}?v=${v}`;
});
const userAvatarUrl = useAvatarUrl(rawUserAvatarUrl);
const currentProfileName = computed(
  () => profiles.value.find((p) => p.id === profile.value)?.name || "Perfis",
);
const onboardingName = ref("");
const onboardingEmoji = ref("🏠");
const helpDialog = ref<HTMLDialogElement>();
const statement = ref<Row[]>([]),
  active = ref("");
function showAccount(id: string) {
  task(async () => {
    if (active.value === id) {
      active.value = "";
      return;
    }
    statement.value = await api("statement", { ...context(), id });
    active.value = id;
  });
}
const accounts = computed<Row[]>(() => data.value.accounts || []);
function accountBalance(id?: string | null): string | null {
  if (!id) return null;
  return (
    data.value.balances?.accounts?.find((b: Row) => b.account_id === id)
      ?.amount_cents ?? null
  );
}
const totalBalanceCents = computed<string | null>(
  () =>
    data.value.balances?.total_cents ??
    data.value.balances?.known_subtotal_cents ??
    null,
);
const overviewAccounts = computed(() => accounts.value.slice(0, 3));
const overviewOpenExpenses = computed(() =>
  (data.value.expenses?.entries || []).filter(
    (e: Row) => e.position?.outstanding_cents !== "0",
  ),
);
const overviewOpenTotal = computed(() =>
  overviewOpenExpenses.value
    .reduce(
      (sum: bigint, e: Row) =>
        sum + BigInt(e.position?.outstanding_cents || "0"),
      0n,
    )
    .toString(),
);
const investments = ref<InstanceType<typeof Investments>>();
const book = computed(() => {
  return portfolio(
    data.value.portfolio || [],
    month.value,
    today(),
    data.value.plan?.Months ?? 9,
    reserveBase(month.value, data.value.plan, data.value.expenseTrend || []),
  );
});
const overviewSlices = computed<DonutSlice[]>(() => {
  const plan = data.value.plan;
  const budget = (key: string) => BigInt(plan?.[key] ?? "0");
  const categoryTotal = (cat: string): bigint =>
    groupedExpenseRows.value.reduce(
      (sum: bigint, g: ExpenseGroup) => {
        if (g.category !== cat) return sum;
        const effective = g.spentCents > 0n ? g.spentCents : g.plannedCents;
        return sum + effective;
      },
      0n,
    );
  const slices: DonutSlice[] = [
    {
      label: "Essenciais",
      valueCents: plan?.Revision
        ? budget("Essential")
        : categoryTotal("Essential"),
      color: "#398979",
    },
    {
      label: "Estratégicas",
      valueCents: plan?.Revision
        ? budget("Strategic")
        : categoryTotal("Strategic"),
      color: "#5EA996",
    },
    {
      label: "Discricionárias",
      valueCents: plan?.Revision
        ? budget("Optional")
        : categoryTotal("Optional"),
      color: "#A4D1C2",
    },
  ];
  if (!plan?.Revision) {
    const unexpected = categoryTotal("Unexpected");
    if (unexpected > 0n) {
      slices.push({
        label: "Imprevisíveis",
        valueCents: unexpected,
        color: "#D97757",
      });
    }
  }
  slices.push(
    {
      label: "Reserva de emergência",
      valueCents: budget("Reserve"),
      color: "#86C8A6",
    },
    {
      label: "Aquisição patrimonial",
      valueCents: budget("Assets"),
      color: "#F0B750",
    },
    {
      label: "Consumo planejado",
      valueCents: budget("Consumption"),
      color: "#DE8279",
    },
    {
      label: "Desenvolvimento pessoal e profissional",
      valueCents: budget("Development"),
      color: "#83A4D0",
    },
  );
  return slices.filter((s) => s.valueCents > 0n);
});
const menuOpen = ref(false);
const menuToggle = ref<HTMLButtonElement>();
function hideNavigation() {
  if (menuOpen.value) {
    menuOpen.value = false;
    menuToggle.value?.focus();
  }
}

const categories: Record<string, string> = {
  Essential: "Essenciais",
  Strategic: "Estratégicas",
  Optional: "Discricionárias",
  Unexpected: "Imprevisíveis",
};
const deletion = ref<InstanceType<typeof DeleteDialog>>();
function canEditExpense(e: Row) {
  return !!e?.expense.category || e?.expense.kind === "unexpected";
}
function findExpenseGroupForEntry(e: Row): ExpenseGroup | undefined {
  const id = String(e?.expense?.id || "");
  if (!id) return undefined;
  return groupedExpenseRows.value.find(
    (g) =>
      g.key !== UNEXPECTED_GROUP_KEY &&
      g.items.some((it: Row) => String(it.ID || it.entry?.expense?.id || "") === id),
  );
}
function editExpense(e: Row, group?: ExpenseGroup) {
  if (!data.value.rights?.Edit || !canEditExpense(e)) return;
  const grp = group || findExpenseGroupForEntry(e);
  const outstanding = BigInt(e?.position?.outstanding_cents ?? e?.expense?.amount_cents ?? "0");
  const settled = BigInt(e?.position?.settled_cents ?? "0");
  const fallbackBase = computeExpenseStatus(
    outstanding === 0n && settled > 0n,
    BigInt(e?.expense?.amount_cents || "0"),
    settled,
    String(e?.expense?.frequency || ""),
    month.value,
    today(),
    settled > 0n,
    false,
    outstanding > 0n && String(e?.expense?.frequency || "").trim() === "Única",
  );
  const fallbackStatus = applyExpenseStatusOverride(
    fallbackBase,
    String(e?.expense?.id || ""),
  ).status;
  const fallbackEventIds = Array.isArray(e?.payments)
    ? e.payments.map((p: Row) => String(p.event_id || "")).filter(Boolean)
    : [];
  open("Editar despesa", {
    ...e.expense,
    _group: grp,
    _entry: e,
    _status: grp?.status || fallbackStatus,
    _eventIds: fallbackEventIds,
  });
}
function editExpensePayment(p: ExpensePaymentItem, g: ExpenseGroup) {
  const e = p.parentRow?.entry;
  if (!data.value.rights?.Edit || !e || !canEditExpense(e)) return;
  const fallbackEventIds = Array.isArray(e?.payments)
    ? e.payments.map((pay: Row) => String(pay.event_id || "")).filter(Boolean)
    : [];
  open("Editar lançamento", {
    ...e.expense,
    payment: p,
    groupKey: g.key,
    groupName: g.name,
    isUnexpectedGroup: g.key === UNEXPECTED_GROUP_KEY,
    costOffsets: p.costOffsets || [],
    observation: p.observation || "",
    _settledCents: String(e?.position?.settled_cents || "0"),
    _eventIds: fallbackEventIds,
  });
}
function removeExpense(e: Row, payments?: Row[]) {
  const resolvedPayments =
    payments ??
    expenseRows.value.find((r: Row) => r.entry?.expense?.id === e.id)?.entry
      ?.payments ??
    [];
  const activeEventIds = resolvedPayments
    .map((p: Row) => String(p.event_id || ""))
    .filter(Boolean);
  deletion.value?.ask(
    "Você quer realmente excluir essa despesa?",
    e.name +
      (e.kind === "predictable"
        ? " · A exclusão vale deste mês em diante. Pagamentos registrados serão preservados."
        : activeEventIds.length
          ? " · O pagamento vinculado também será estornado."
          : ""),
    async () => {
      if (e.kind !== "predictable" && activeEventIds.length) {
        for (const evId of activeEventIds) {
          await api("reverse", {
            ...context(),
            id: evId,
            key: requestId(),
            date: today(),
          });
        }
      }
      await api("deleteExpense", { ...context(), id: e.id });
      if (dialog.value?.open) close();
      await refresh();
    },
  );
}
function removeExpensePayment(p: ExpensePaymentItem) {
  const entry = p.parentRow?.entry;
  if (!entry) return;
  const e = entry.expense;
  const isRecurring = e?.kind === "predictable";
  if (p.eventId && isRecurring) {
    deletion.value?.ask(
      "Você quer realmente excluir este lançamento?",
      `${p.description || e.name} · O pagamento será estornado e a despesa recorrente continuará cadastrada.`,
      async () => {
        await api("reverse", {
          ...context(),
          id: p.eventId,
          key: requestId(),
          date: today(),
        });
        await refresh();
      },
    );
    return;
  }
  removeExpense(e, Array.isArray(entry.payments) ? entry.payments : []);
}
function expenseDay(row: Row) {
  const match = String(row.Frequency || "").match(/^(\d+)\s*\/\s*m[eê]s$/i);
  if (match) return Number(match[1]);
  if (row.Date && /^\d{4}-\d{2}-\d{2}$/.test(String(row.Date)))
    return Number(String(row.Date).slice(8, 10));
  return 99;
}
const expandedExpense = ref("");
function normExpenseName(s: string) {
  return String(s || "")
    .trim()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/\s+/g, " ")
    .toLocaleLowerCase("pt-BR");
}
function hasExpenseDiacritics(s: string) {
  return /[\u0300-\u036f]/.test(String(s || "").normalize("NFD"));
}
const BCB_SHORT_BANK_ALIASES: Array<[string, string]> = [
  ["itau unibanco", "Itaú"],
  ["banco itau", "Itaú"],
  ["itaucard", "Itaú"],
  ["unibanco", "Itaú"],
  ["itau", "Itaú"],
  ["banco inter", "Inter"],
  ["intermedium", "Inter"],
  ["nu pagamentos", "Nubank"],
  ["nu financeira", "Nubank"],
  ["nubank", "Nubank"],
  ["caixa economica federal", "Caixa"],
  ["caixa economica", "Caixa"],
  ["banco bradesco", "Bradesco"],
  ["bradescard", "Bradesco"],
  ["bradesco", "Bradesco"],
  ["banco do brasil", "Banco do Brasil"],
  ["banco santander", "Santander"],
  ["santander", "Santander"],
  ["banco c6", "C6 Bank"],
  ["c6 bank", "C6 Bank"],
  ["btg pactual", "BTG Pactual"],
  ["mercado pago", "Mercado Pago"],
  ["picpay", "PicPay"],
  ["pagseguro", "PagBank"],
  ["pagbank", "PagBank"],
  ["banco xp", "XP"],
  ["xp investimentos", "XP"],
  ["banco safra", "Safra"],
  ["sicredi", "Sicredi"],
  ["sicoob", "Sicoob"],
  ["banrisul", "Banrisul"],
  ["banco original", "Original"],
  ["banco pan", "Banco Pan"],
  ["banco bmg", "BMG"],
  ["daycoval", "Daycoval"],
  ["sofisa", "Sofisa"],
  ["banco votorantim", "BV"],
  ["banco bv", "BV"],
  ["neon pagamentos", "Neon"],
  ["banco neon", "Neon"],
  ["stone instituicao", "Stone"],
  ["stone pagamentos", "Stone"],
  ["cora sociedade", "Cora"],
  ["banco cora", "Cora"],
  ["infinitepay", "InfinitePay"],
  ["cloudwalk", "InfinitePay"],
  ["asaas", "Asaas"],
  ["gerencianet", "Efí"],
  ["efi bank", "Efí"],
  ["will bank", "Will Bank"],
  ["99pay", "99Pay"],
  ["revolut", "Revolut"],
  ["cresol", "Cresol"],
  ["unicred", "Unicred"],
  ["ailos", "Ailos"],
  ["banco de brasilia", "BRB"],
  ["banco do nordeste", "Banco do Nordeste"],
  ["banco da amazonia", "Banco da Amazônia"],
];

function cleanAccountLabel(s: string) {
  const trimmed = String(s || "").trim();
  if (!trimmed) return "";
  // Keep explicit card labels intact (e.g. "Cartão - 3928")
  if (/^cart[aã]o\b/i.test(trimmed)) return trimmed;
  const norm = normExpenseName(trimmed);
  for (const [alias, canon] of BCB_SHORT_BANK_ALIASES) {
    if (norm.includes(alias)) return canon;
  }
  const stripped = norm.replace(/\bbanco\b/g, "").trim();
  if (stripped === "inter") return "Inter";
  if (stripped === "cef" || stripped === "caixa") return "Caixa";
  if (stripped === "bb") return "Banco do Brasil";
  return trimmed;
}
const expenseRows = computed(() => {
  const entries = new Map<string, Row>(
    (data.value.expenses?.entries || []).map((e: Row) => [e.expense.id, e]),
  );
  return (data.value.expenseTrend || [])
    .filter((i: Row) => i.Month === month.value)
    .map((i: Row) => ({ ...i, entry: entries.get(i.ID) }))
    .sort(
      (a: Row, b: Row) =>
        expenseDay(a) - expenseDay(b) ||
        String(a.Name || "").localeCompare(String(b.Name || ""), "pt-BR"),
    );
});
type ExpenseStatus = "paid" | "pending" | "overdue";
const EXPENSE_STATUS_OPTIONS: Array<{ value: ExpenseStatus; label: string }> = [
  { value: "pending", label: "Para pagar" },
  { value: "paid", label: "Pago" },
  { value: "overdue", label: "Atrasado" },
];
const EXPENSE_STATUS_LABELS: Record<ExpenseStatus, string> = {
  pending: "Para pagar",
  paid: "Pago",
  overdue: "Atrasado",
};
const expenseStatusOverrides = ref<Record<string, "pending" | "overdue">>({});
function statusOverrideStorageKey(p = profile.value, m = month.value): string {
  return `alece_expense_status_overrides::${p || "default"}::${m || ""}`;
}
function loadExpenseStatusOverrides() {
  try {
    const raw = localStorage.getItem(statusOverrideStorageKey());
    const parsed = raw ? JSON.parse(raw) : {};
    const next: Record<string, "pending" | "overdue"> = {};
    if (parsed && typeof parsed === "object") {
      for (const [k, val] of Object.entries(parsed)) {
        if (val === "pending" || val === "overdue") next[k] = val;
      }
    }
    expenseStatusOverrides.value = next;
  } catch {
    expenseStatusOverrides.value = {};
  }
}
function setExpenseStatusOverrides(
  keys: string[],
  status: "pending" | "overdue" | null,
) {
  const next = { ...expenseStatusOverrides.value };
  for (const k of keys) {
    if (!k) continue;
    if (status === "pending" || status === "overdue") next[k] = status;
    else delete next[k];
  }
  expenseStatusOverrides.value = next;
  try {
    localStorage.setItem(statusOverrideStorageKey(), JSON.stringify(next));
  } catch {
    // ignore storage quota errors
  }
}
function applyExpenseStatusOverride(
  base: { status: ExpenseStatus; statusLabel: string },
  ...keys: string[]
): { status: ExpenseStatus; statusLabel: string } {
  if (base.status === "paid") return base;
  for (const k of keys) {
    if (!k) continue;
    const ov = expenseStatusOverrides.value[k];
    if (ov === "pending" || ov === "overdue") {
      return { status: ov, statusLabel: EXPENSE_STATUS_LABELS[ov] };
    }
  }
  return base;
}
watch([profile, month], loadExpenseStatusOverrides, { immediate: true });
type CostOffsetInfo = {
  id: string;
  origin: string;
  amountCents: string;
  date: string;
  source: string;
};
type ExpensePaymentItem = {
  id: string;
  eventId?: string;
  date: string;
  description: string;
  account: string;
  amountCents: string;
  observation: string;
  isCostOffset: boolean;
  costOffsets: CostOffsetInfo[];
  status: ExpenseStatus;
  statusLabel: string;
  parentRow: Row;
};
type ExpenseGroup = {
  key: string;
  name: string;
  category: string;
  frequency: string;
  installment: string;
  account: string;
  plannedCents: bigint;
  spentCents: bigint;
  unpaidActualCents: bigint;
  unpaidForecastCents: bigint;
  overBudget: boolean;
  allPaid: boolean;
  status: ExpenseStatus;
  statusLabel: string;
  primary: Row;
  editTarget: Row;
  items: Row[];
  payments: ExpensePaymentItem[];
};
function computeExpenseStatus(
  allPaid: boolean,
  plannedCents: bigint,
  spentCents: bigint,
  frequency: string,
  compMonth: string,
  todayStr: string,
  hasSettledPayment = false,
  hasUnpaidInvoice = false,
  hasUnpaidManualOneOff = false,
): { status: ExpenseStatus; statusLabel: string } {
  return calcExpenseStatus({
    allPaid,
    plannedCents,
    spentCents,
    frequency,
    compMonth,
    todayStr,
    hasSettledPayment,
    hasUnpaidInvoice,
    hasUnpaidManualOneOff,
  });
}
const overviewExpenseSort = reactive(createSortState());
const expenseSort = reactive(createSortState());
const expensePaymentSort = reactive(createSortState("date", "desc"));
const movementsSort = reactive(createSortState("date", "desc"));

const overviewExpenseRows = computed(() => {
  const groupByKey = new Map<string, ExpenseGroup>();
  const recurringKeys = new Set<string>();
  for (const g of groupedExpenseRows.value) {
    groupByKey.set(g.key, g);
    if (g.key !== UNEXPECTED_GROUP_KEY) {
      const hasRec = g.items.some(
        (it: Row) =>
          String(it.Frequency || "").trim() !== "Única" &&
          it.Category !== "Unexpected",
      );
      if (hasRec) recurringKeys.add(g.key);
    }
  }
  const rows: Row[] = [];
  const emittedGroup = new Set<string>();
  for (const r of expenseRows.value) {
    const isOneOff =
      String(r.Frequency || "").trim() === "Única" ||
      r.Category === "Unexpected";
    const gKey =
      r.Category === "Unexpected"
        ? UNEXPECTED_GROUP_KEY
        : JSON.stringify([normExpenseName(r.Name), r.Category || ""]);
    if (!isOneOff) {
      if (emittedGroup.has(gKey)) continue;
      emittedGroup.add(gKey);
      const grp = groupByKey.get(gKey);
      const eventIds = Array.from(
        new Set(
          (grp?.payments || [])
            .map((p) => p.eventId || "")
            .filter((id) => Boolean(id)),
        ),
      );
      const spentCents = grp ? grp.spentCents : 0n;
      const plannedCents = grp ? grp.plannedCents : BigInt(r.Amount || "0");
      const isPaid = grp ? grp.status === "paid" : false;
      const unpaidActual = grp ? grp.unpaidActualCents : 0n;
      const unpaidForecast = grp ? grp.unpaidForecastCents : 0n;
      const remainingCents = computeGroupRemainingCents({
        isPaid,
        unpaidActualCents: unpaidActual,
        unpaidForecastCents: unpaidForecast,
        plannedCents,
      });
      rows.push({
        ...r,
        displayAmountCents: spentCents,
        plannedCents,
        remainingCents,
        effectiveValueCents: isPaid
          ? spentCents > 0n
            ? spentCents
            : plannedCents
          : remainingCents,
        isPaid,
        payEntry: grp?.primary?.entry ?? r.entry,
        eventIds,
      });
      continue;
    }
    // Skip one-off items already consolidated under a recurring predictable expense
    if (recurringKeys.has(gKey)) continue;
    // Standalone/Imprevisíveis of the selected month appear individually with their own name and amount
    const itemAmount = BigInt(r.Amount || "0");
    const settledOneOff = BigInt(r.entry?.position?.settled_cents ?? "0");
    const outstandingOneOff = BigInt(r.entry?.position?.outstanding_cents ?? itemAmount.toString());
    const isPaid = Boolean(r.entry && outstandingOneOff === 0n);
    const remainingCents = isPaid ? 0n : outstandingOneOff;
    const rawOneOffPayments = Array.isArray(r.entry?.payments) ? r.entry.payments : [];
    const outOfPocketOneOff = isPaid
      ? computeExpenseOutOfPocketCents(settledOneOff > 0n ? settledOneOff : itemAmount, rawOneOffPayments)
      : 0n;
    const eventIds = Array.from(
      new Set(
        rawOneOffPayments
          .map((p: Row) => String(p.event_id || p.id || ""))
          .filter(Boolean),
      ),
    );
    rows.push({
      ...r,
      displayAmountCents: outOfPocketOneOff,
      plannedCents: itemAmount,
      remainingCents,
      effectiveValueCents: isPaid ? (outOfPocketOneOff > 0n ? outOfPocketOneOff : itemAmount) : remainingCents,
      isPaid,
      payEntry: r.entry,
      eventIds,
    });
  }
  return rows;
});
const sortedOverviewExpenseRows = computed(() =>
  sortRows(overviewExpenseRows.value, overviewExpenseSort, {
    name: { type: "text", get: (r: Row) => String(r.Name || "") },
    value: { type: "number", get: (r: Row) => r.effectiveValueCents ?? 0n },
    status: { type: "number", get: (r: Row) => (r.isPaid ? 1 : 0) },
  }),
);

function toggleOverviewPaid(row: Row) {
  if (!data.value.rights?.Edit || busy.value) return;
  if (!row.isPaid) {
    const entry = row.payEntry;
    if (
      !entry ||
      matches(entry.expense.id).some((m) => m.Linked) ||
      entry.position?.outstanding_cents === "0"
    ) {
      return;
    }
    open("Pagar despesa", {
      ...entry.expense,
      ...entry.position,
    });
    return;
  }
  const eventIds: string[] = Array.isArray(row.eventIds) ? row.eventIds : [];
  if (!eventIds.length) {
    notice.value = "Nenhum pagamento estornável encontrado para esta despesa.";
    return;
  }
  unpayTarget.value = {
    name: String(row.Name || ""),
    eventIds,
    totalCents: row.displayAmountCents ?? 0n,
  };
  unpayDialog.value?.showModal();
}

function confirmUnpayExpense() {
  const tgt = unpayTarget.value;
  if (!tgt || !tgt.eventIds.length) return;
  task(async () => {
    for (const evId of tgt.eventIds) {
      await api("reverse", {
        ...context(),
        id: evId,
        key: requestId(),
        date: today(),
      });
    }
    unpayDialog.value?.close();
    unpayTarget.value = null;
    notice.value = `Pagamento de ${tgt.name} desmarcado.`;
    await load();
  });
}

function sortedExpensePayments(payments: ExpensePaymentItem[]): ExpensePaymentItem[] {
  return sortRows(payments, expensePaymentSort, {
    name: { type: "text", get: (p) => p.description || "Pagamento registrado" },
    date: { type: "date", get: (p) => p.date || "" },
    account: { type: "text", get: (p) => p.account || "" },
    amount: { type: "number", get: (p) => p.amountCents || "0" },
    observation: { type: "text", get: (p) => p.observation || "" },
    status: { type: "text", get: (p) => p.statusLabel || "" },
  });
}

const investmentCategories: Record<string, string> = {
  Reserve: "Reserva de emergência",
  Assets: "Aquisição patrimonial",
  AssetsAccount: "Aquisição patrimonial",
  Consumption: "Consumo planejado",
  Development: "Desenvolvimento pessoal e profissional",
};

const movementMetaIndex = computed(() => {
  const expenseByNorm = new Map<string, { category: string; account: string }>();
  const investByNorm = new Map<string, { category: string; institution: string }>();
  const accountById = new Map<string, string>();
  const accountByNorm = new Map<string, string>();

  for (const a of data.value.accounts || []) {
    const name = String(a?.name || a?.Name || "").trim();
    if (!name) continue;
    if (a?.id || a?.ID) accountById.set(String(a.id || a.ID), name);
    accountByNorm.set(normExpenseName(name), name);
  }

  for (const e of data.value.expenses?.entries || []) {
    const exp = e?.expense || e;
    const name = String(exp?.name || exp?.Name || "").trim();
    if (!name) continue;
    const catKey = String(exp?.category || exp?.Category || "");
    const accId = String(exp?.account_id || exp?.AccountID || "");
    const accName =
      String(e?.account || exp?.account || "").trim() ||
      accountById.get(accId) ||
      "";
    const key = normExpenseName(name);
    if (!expenseByNorm.has(key)) {
      expenseByNorm.set(key, {
        category: categories[catKey] || catKey || "",
        account: accName,
      });
    }
  }

  for (const ob of data.value.expenses?.obligations || []) {
    const name = String(ob?.name || ob?.Name || "").trim();
    if (!name) continue;
    const catKey = String(ob?.category || ob?.Category || "");
    const accId = String(ob?.account_id || ob?.AccountID || "");
    const accName =
      String(ob?.account || "").trim() || accountById.get(accId) || "";
    const key = normExpenseName(name);
    if (!expenseByNorm.has(key)) {
      expenseByNorm.set(key, {
        category: categories[catKey] || catKey || "",
        account: accName,
      });
    }
  }

  for (const inv of data.value.portfolio || []) {
    const name = String(inv?.Name || inv?.name || "").trim();
    if (!name) continue;
    const catKey = String(inv?.Category || inv?.category || "");
    const inst = String(inv?.Institution || inv?.institution || "").trim();
    const key = normExpenseName(name);
    if (!investByNorm.has(key)) {
      investByNorm.set(key, {
        category: investmentCategories[catKey] || catKey || "",
        institution: inst,
      });
    }
  }

  return { expenseByNorm, investByNorm, accountByNorm };
});

function movementTypeLabel(r: Row): string {
  const t = String(r?.target_type || "").toLowerCase();
  if (t === "expense") return "Despesa";
  if (t === "investment") return "Investimentos";
  if (t === "income") return "Renda";
  return "—";
}

const GENERIC_PAYMENT_METHODS = new Set([
  "pix",
  "cartao",
  "credito",
  "debito",
  "ted",
  "doc",
  "boleto",
  "transferencia",
  "dinheiro",
  "especie",
  "fatura",
]);

function movementSourceLabel(r: Row): string {
  const { expenseByNorm, investByNorm, accountByNorm } = movementMetaIndex.value;
  const key = normExpenseName(String(r?.target_name || r?.name || ""));
  const t = String(r?.target_type || "").toLowerCase();

  const pm = String(r?.payment_method || "").trim();
  if (pm) {
    const stripped = pm
      .replace(/^(cart[aã]o(\s+de\s+cr[eé]dito|\s+de\s+d[eé]bito)?|pix|ted|doc|d[eé]bito|cr[eé]dito|transfer[eê]ncia|boleto)\s*[-–:]?\s*/i, "")
      .trim();
    const matchedAcc =
      accountByNorm.get(normExpenseName(pm)) ||
      (stripped ? accountByNorm.get(normExpenseName(stripped)) : "");
    if (matchedAcc) return matchedAcc;
    if (stripped && !GENERIC_PAYMENT_METHODS.has(normExpenseName(stripped))) {
      return stripped;
    }
    if (!GENERIC_PAYMENT_METHODS.has(normExpenseName(pm))) {
      return pm;
    }
  }

  if (t === "investment") {
    const inv = investByNorm.get(key);
    if (inv?.institution) return inv.institution;
  } else if (t === "expense") {
    const exp = expenseByNorm.get(key);
    if (exp?.account) return exp.account;
  }

  const src = String(r?.source || "").trim();
  if (src) {
    const srcNorm = normExpenseName(src);
    for (const [accNorm, accName] of accountByNorm.entries()) {
      if (accNorm && srcNorm.includes(accNorm)) return accName;
    }
    if (!/\.(pdf|ofx|csv|txt|xlsx)$/i.test(src)) return src;
  }
  return "—";
}

function movementCategoryLabel(r: Row): string {
  const { expenseByNorm, investByNorm } = movementMetaIndex.value;
  const t = String(r?.target_type || "").toLowerCase();
  const key = normExpenseName(String(r?.target_name || r?.name || ""));
  if (t === "expense") {
    const exp = expenseByNorm.get(key);
    if (exp?.category) return exp.category;
    return "Imprevisíveis";
  }
  if (t === "investment") {
    const inv = investByNorm.get(key);
    if (inv?.category) return inv.category;
    return "—";
  }
  return "—";
}

const sortedImportedMovements = computed(() =>
  sortRows(importedMovements.value, movementsSort, {
    date: { type: "date", get: (r: Row) => String(r.date || "") },
    name: { type: "text", get: (r: Row) => String(r.name || "") },
    source: { type: "text", get: (r: Row) => movementSourceLabel(r) },
    type: { type: "text", get: (r: Row) => movementTypeLabel(r) },
    category: { type: "text", get: (r: Row) => movementCategoryLabel(r) },
    amount: { type: "number", get: (r: Row) => String(r.amount_cents || "0") },
  }),
);

const UNEXPECTED_GROUP_KEY = "__unexpected_group__";
const groupedExpenseRows = computed<ExpenseGroup[]>(() => {
  // Index imported credit-card invoice expenses for the current month so unpaid
  // current-month invoice items still count toward Gasto atual while keeping Situação = Para pagar.
  const importedCardPool = new Map<
    string,
    Array<{ paymentMethod: string; description: string; rawAmountCents: bigint; used?: boolean }>
  >();
  const importedCardByNameDate = new Map<
    string,
    Array<{ paymentMethod: string; description: string; rawAmountCents: bigint; used?: boolean }>
  >();
  const importedExpenseRawByNameDate = new Map<string, bigint[]>();
  const costOffsetsByExpense = new Map<string, CostOffsetInfo[]>();
  for (const m of importedMovements.value || []) {
    if (m.target_type === "cost_offset") {
      const rawAmt = BigInt(m.amount_cents || "0");
      const absAmt = rawAmt < 0n ? -rawAmt : rawAmt;
      const targetKey = normExpenseName(m.target_name || "");
      if (targetKey && absAmt > 0n) {
        const info: CostOffsetInfo = {
          id: String(m.id || `${targetKey}:${m.date || ""}:${absAmt.toString()}`),
          origin: String(m.name || "").trim() || "Ajuda de custo",
          amountCents: absAmt.toString(),
          date: String(m.date || ""),
          source: cleanAccountLabel(m.payment_method || m.source || "") || "Extrato",
        };
        const list = costOffsetsByExpense.get(targetKey);
        if (list) list.push(info);
        else costOffsetsByExpense.set(targetKey, [info]);
      }
      continue;
    }
    if (m.target_type !== "expense") continue;
    const rawAmt = BigInt(m.amount_cents || "0");
    const absAmt = rawAmt < 0n ? -rawAmt : rawAmt;
    const normN = normExpenseName(m.target_name || m.name);
    const dStr = String(m.date || "");
    const ndKey = `${normN}|${dStr}`;
    if (absAmt > 0n) {
      const rawList = importedExpenseRawByNameDate.get(ndKey);
      if (rawList) rawList.push(absAmt);
      else importedExpenseRawByNameDate.set(ndKey, [absAmt]);
    }
    const pm = String(m.payment_method || "").trim();
    if (!/^cart[aã]o\b/i.test(pm)) continue;
    const key = `${normN}|${dStr}|${absAmt.toString()}`;
    const entry = {
      paymentMethod: pm,
      description: String(m.name || "").trim(),
      rawAmountCents: absAmt,
      used: false,
    };
    const arr = importedCardPool.get(key);
    if (arr) arr.push(entry);
    else importedCardPool.set(key, [entry]);
    const ndArr = importedCardByNameDate.get(ndKey);
    if (ndArr) ndArr.push(entry);
    else importedCardByNameDate.set(ndKey, [entry]);
  }
  const groups = new Map<string, Row[]>();
  for (const row of expenseRows.value) {
    const isUnexpected = row.Category === "Unexpected";
    const key = isUnexpected
      ? UNEXPECTED_GROUP_KEY
      : JSON.stringify([normExpenseName(row.Name), row.Category || ""]);
    const list = groups.get(key);
    if (list) list.push(row);
    else groups.set(key, [row]);
  }
  const result: ExpenseGroup[] = [];
  for (const [key, list] of groups.entries()) {
    const isUnexpectedGroup = key === UNEXPECTED_GROUP_KEY;
    let displayName = isUnexpectedGroup
      ? "Imprevisíveis"
      : String(list[0].Name || "").trim();
    const accounts: string[] = [];
    const accSeen = new Set<string>();
    let recurringItem: Row | null = null;
    let unpaidInvoiceItem: Row | null = null;
    let installment = "";
    let recurringPlanned = 0n;
    let totalAmount = 0n;
    let spentCents = 0n;
    let unpaidActualCents = 0n;
    let unpaidForecastCents = 0n;
    let hasSettledPayment = false;
    let hasUnpaidInvoice = false;
    let hasUnpaidManualOneOff = false;
    const payments: ExpensePaymentItem[] = [];
    for (const r of list) {
      if (
        !isUnexpectedGroup &&
        !hasExpenseDiacritics(displayName) &&
        hasExpenseDiacritics(r.Name)
      ) {
        displayName = String(r.Name || "").trim();
      }
      const acc = cleanAccountLabel(r.Account || "");
      if (acc) {
        const ak = normExpenseName(acc);
        if (!accSeen.has(ak)) {
          accSeen.add(ak);
          accounts.push(acc);
        }
      }
      if (!installment && r.Installment) installment = String(r.Installment);
      const isRecurring =
        r.Frequency &&
        r.Frequency !== "Única" &&
        (isUnexpectedGroup || r.Category !== "Unexpected");
      if (isRecurring) {
        if (!recurringItem) recurringItem = r;
        recurringPlanned += BigInt(r.Amount || "0");
      }
      const rowAmt = BigInt(r.Amount || "0");
      totalAmount += rowAmt;
      const settled = BigInt(r.entry?.position?.settled_cents || "0");
      const outstanding = BigInt(r.entry?.position?.outstanding_cents || "0");
      if (isRecurring && outstanding > 0n) {
        unpaidForecastCents += outstanding;
      }
      const rawPayments = Array.isArray(r.entry?.payments) ? r.entry.payments : [];
      if (settled > 0n) {
        const outOfPocket = computeExpenseOutOfPocketCents(settled, rawPayments);
        spentCents += outOfPocket;
        hasSettledPayment = true;
      }
      let matchedCard:
        | { paymentMethod: string; description: string; rawAmountCents: bigint; used?: boolean }
        | undefined;
      if (!isRecurring && settled === 0n && outstanding > 0n) {
        const normN = normExpenseName(r.Name);
        const dStr = String(r.Date || "");
        const cKey = `${normN}|${dStr}|${outstanding.toString()}`;
        const exact = (importedCardPool.get(cKey) || []).find((e) => !e.used);
        if (exact) {
          exact.used = true;
          matchedCard = exact;
        } else {
          const byDate = (importedCardByNameDate.get(`${normN}|${dStr}`) || []).find((e) => !e.used);
          if (byDate) {
            byDate.used = true;
            matchedCard = byDate;
          }
        }
      }
      if (matchedCard) {
        hasUnpaidInvoice = true;
        if (!unpaidInvoiceItem) unpaidInvoiceItem = r;
        spentCents += outstanding;
        unpaidActualCents += outstanding;
        const cardAcc = cleanAccountLabel(matchedCard.paymentMethod);
        if (cardAcc) {
          const ck = normExpenseName(cardAcc);
          if (!accSeen.has(ck)) {
            accSeen.add(ck);
            accounts.push(cardAcc);
          }
        }
      } else if (!isRecurring && outstanding > 0n) {
        hasUnpaidManualOneOff = true;
        spentCents += outstanding;
        unpaidActualCents += outstanding;
      } else if (!r.entry && rowAmt > 0n) {
        hasUnpaidInvoice = true;
        if (!unpaidInvoiceItem) unpaidInvoiceItem = r;
        spentCents += rowAmt;
        unpaidActualCents += rowAmt;
      }
      const groupCostOffsets = isUnexpectedGroup
        ? []
        : costOffsetsByExpense.get(normExpenseName(displayName)) || [];
      const entryPayments = rawPayments;
      if (entryPayments.length > 0) {
        for (const p of entryPayments) {
          const payAcc = cleanAccountLabel(p.account || r.Account || "");
          if (payAcc) {
            const pk = normExpenseName(payAcc);
            if (!accSeen.has(pk)) {
              accSeen.add(pk);
              accounts.push(payAcc);
            }
          }
          const desc =
            String(p.description || "").trim() ||
            String(r.entry?.expense?.description || "").trim() ||
            (isUnexpectedGroup ? String(r.Name || "").trim() : "");
          const isSelfCostOffset =
            normExpenseName(payAcc) === "ajuda de custo" ||
            /^coberto por ajuda de custo\b/i.test(desc);
          const paidAmt = BigInt(p.amount_cents || "0");
          const payDate = String(p.date || r.Date || "");
          const importedRawAmts =
            importedExpenseRawByNameDate.get(`${normExpenseName(r.Name)}|${payDate}`) || [];
          const reducedByOffset =
            !isSelfCostOffset &&
            groupCostOffsets.length > 0 &&
            importedRawAmts.some((raw) => raw > paidAmt);
          const itemOffsets: CostOffsetInfo[] = isSelfCostOffset
            ? groupCostOffsets.length > 0
              ? groupCostOffsets
              : [
                  {
                    id: String(p.event_id || r.ID || ""),
                    origin:
                      desc.replace(/^coberto por ajuda de custo\s*[—–-]?\s*/i, "").trim() ||
                      "Ajuda de custo",
                    amountCents: String(p.amount_cents || "0"),
                    date: payDate,
                    source: "Ajuda de custo",
                  },
                ]
            : reducedByOffset
              ? groupCostOffsets
              : [];
          payments.push({
            id:
              p.event_id ||
              `${r.ID}:${p.date || ""}:${p.amount_cents || "0"}:${payments.length}`,
            eventId: String(p.event_id || ""),
            date: payDate,
            description: desc,
            account: payAcc,
            amountCents: String(p.amount_cents || "0"),
            observation: itemOffsets.length > 0 ? "Ajuda de custo" : "",
            isCostOffset: isSelfCostOffset || itemOffsets.length > 0,
            costOffsets: itemOffsets,
            status: "paid",
            statusLabel: "Pago",
            parentRow: r,
          });
        }
        // Se o lançamento avulso foi pago parcialmente, exibe também a parcela ainda em aberto.
        if (!isRecurring && outstanding > 0n) {
          const remStatus = applyExpenseStatusOverride(
            computeExpenseStatus(
              false,
              0n,
              settled,
              "Única",
              month.value,
              today(),
              false,
              false,
              true,
            ),
            String(r.ID || ""),
          );
          payments.push({
            id: `${r.ID}:pending`,
            date: String(r.Date || ""),
            description:
              String(r.entry?.expense?.description || "").trim() ||
              String(r.Name || "").trim(),
            account: cleanAccountLabel(r.Account || ""),
            amountCents: outstanding.toString(),
            observation: "",
            isCostOffset: false,
            costOffsets: [],
            status: remStatus.status,
            statusLabel: remStatus.statusLabel,
            parentRow: r,
          });
        }
      } else if (matchedCard) {
        const invStatus = applyExpenseStatusOverride(
          computeExpenseStatus(
            false,
            0n,
            0n,
            "Única",
            month.value,
            today(),
            false,
            true,
            false,
          ),
          String(r.ID || ""),
        );
        const cardReducedByOffset =
          groupCostOffsets.length > 0 && matchedCard.rawAmountCents > outstanding;
        payments.push({
          id: r.ID,
          date: String(r.Date || ""),
          description:
            String(r.entry?.expense?.description || "").trim() ||
            matchedCard.description ||
            String(r.Name || "").trim(),
          account: cleanAccountLabel(matchedCard.paymentMethod),
          amountCents: String(outstanding),
          observation: cardReducedByOffset ? "Ajuda de custo" : "",
          isCostOffset: cardReducedByOffset,
          costOffsets: cardReducedByOffset ? groupCostOffsets : [],
          status: invStatus.status,
          statusLabel: invStatus.statusLabel,
          parentRow: r,
        });
      } else if (!isRecurring && rowAmt > 0n) {
        const oneOffStatus = applyExpenseStatusOverride(
          computeExpenseStatus(
            outstanding === 0n && settled > 0n,
            0n,
            settled,
            "Única",
            month.value,
            today(),
            settled > 0n,
            false,
            outstanding > 0n,
          ),
          String(r.ID || ""),
        );
        payments.push({
          id: r.ID,
          date: String(r.Date || ""),
          description:
            String(r.entry?.expense?.description || "").trim() ||
            String(r.Name || "").trim(),
          account: cleanAccountLabel(r.Account || ""),
          amountCents: String(r.Amount || "0"),
          observation: "",
          isCostOffset: false,
          costOffsets: [],
          status: oneOffStatus.status,
          statusLabel: oneOffStatus.statusLabel,
          parentRow: r,
        });
      } else if (!r.entry && rowAmt > 0n) {
        const invStatus = applyExpenseStatusOverride(
          computeExpenseStatus(
            false,
            0n,
            0n,
            "Única",
            month.value,
            today(),
            false,
            true,
            false,
          ),
          String(r.ID || ""),
        );
        payments.push({
          id: r.ID,
          date: String(r.Date || ""),
          description: String(r.Name || "").trim(),
          account: cleanAccountLabel(r.Account || ""),
          amountCents: String(r.Amount || "0"),
          observation: "",
          isCostOffset: false,
          costOffsets: [],
          status: invStatus.status,
          statusLabel: invStatus.statusLabel,
          parentRow: r,
        });
      }
    }
    // Para Imprevisíveis, Previsto só existe se houver previsão recorrente explícita; nunca infla com gastos avulsos.
    const plannedCents = isUnexpectedGroup
      ? recurringItem
        ? recurringPlanned
        : 0n
      : recurringItem
        ? recurringPlanned
        : totalAmount;
    const primary =
      unpaidInvoiceItem ||
      list.find(
        (r) => r.entry && r.entry.position?.outstanding_cents !== "0",
      ) ||
      recurringItem ||
      list[0];
    const editTarget = recurringItem || primary;
    const withEntry = list.filter((r) => Boolean(r.entry));
    const rawAllPaid =
      withEntry.length > 0 &&
      withEntry.every((r) => r.entry.position?.outstanding_cents === "0");
    const sortedItems = [...list].sort((a, b) =>
      String(b.Date || "").localeCompare(String(a.Date || "")),
    );
    payments.sort((a, b) =>
      String(b.date || "").localeCompare(String(a.date || "")),
    );
    const accountSummary =
      accounts.length <= 2
        ? accounts.join(", ")
        : `${accounts.slice(0, 2).join(", ")} +${accounts.length - 2}`;
    const frequencyLabel = isUnexpectedGroup
      ? recurringItem?.Frequency || "Variável"
      : recurringItem?.Frequency || list[0].Frequency || "—";
    const { status, statusLabel } = applyExpenseStatusOverride(
      computeExpenseStatus(
        rawAllPaid,
        plannedCents,
        spentCents,
        frequencyLabel,
        month.value,
        today(),
        hasSettledPayment,
        hasUnpaidInvoice,
        hasUnpaidManualOneOff,
      ),
      `group::${key}`,
      String(editTarget?.ID || ""),
    );
    const allPaid = status === "paid";
    result.push({
      key,
      name: displayName,
      category: isUnexpectedGroup ? "Unexpected" : list[0].Category || "",
      frequency: frequencyLabel,
      installment: isUnexpectedGroup ? "" : installment,
      account: accountSummary || "—",
      plannedCents,
      spentCents,
      unpaidActualCents,
      unpaidForecastCents,
      overBudget: spentCents > plannedCents && plannedCents > 0n,
      allPaid,
      status,
      statusLabel,
      primary,
      editTarget,
      items: sortedItems,
      payments,
    });
  }
  if (!groups.has(UNEXPECTED_GROUP_KEY)) {
    result.push({
      key: UNEXPECTED_GROUP_KEY,
      name: "Imprevisíveis",
      category: "Unexpected",
      frequency: "Variável",
      installment: "",
      account: "—",
      plannedCents: 0n,
      spentCents: 0n,
      unpaidActualCents: 0n,
      unpaidForecastCents: 0n,
      overBudget: false,
      allPaid: true,
      status: "paid",
      statusLabel: "Sem gastos",
      primary: {},
      editTarget: {},
      items: [],
      payments: [],
    });
  }
  if (expenseSort.key) {
    return sortRows(result, expenseSort, {
      name: { type: "text", get: (g) => g.name },
      category: { type: "text", get: (g) => categories[g.category] || "Sem categoria" },
      frequency: {
        type: "text",
        get: (g) => (g.installment ? `${g.frequency} (${g.installment})` : g.frequency),
      },
      account: { type: "text", get: (g) => g.account },
      planned: { type: "number", get: (g) => g.plannedCents },
      spent: { type: "number", get: (g) => g.spentCents },
      status: { type: "text", get: (g) => g.statusLabel },
    });
  }
  // Default order: keep Imprevisíveis cleanly anchored at the bottom after predictable/recurring expenses.
  result.sort((a, b) => {
    const au = a.key === UNEXPECTED_GROUP_KEY ? 1 : 0;
    const bu = b.key === UNEXPECTED_GROUP_KEY ? 1 : 0;
    return au - bu;
  });
  return result;
});
const expenseEntryTargetOptions = computed(() =>
  buildExpenseTargetOptions(groupedExpenseRows.value, UNEXPECTED_GROUP_KEY),
);
watch(expenseEntryTargetOptions, (opts) => {
  if (
    (form.value === "Lançamento" || form.value === "Editar lançamento") &&
    v.value.expenseTarget &&
    !opts.some((o) => o.value === v.value.expenseTarget)
  ) {
    v.value.expenseTarget = opts[0]?.value || "__unexpected__";
  }
});
const historicalForecastForDraft = computed(() => {
  const name = normExpenseName(v.value.name || "");
  if (!name || v.value.category === "Unexpected") return null;
  const byMonth = new Map<string, bigint>();
  for (const row of data.value.expenseTrend || []) {
    if (!row.Month || row.Month >= month.value) continue;
    if (normExpenseName(row.Name) !== name) continue;
    const amt = BigInt(row.Amount || "0");
    if (amt <= 0n) continue;
    byMonth.set(row.Month, (byMonth.get(row.Month) ?? 0n) + amt);
  }
  if (byMonth.size === 0) return null;
  const recentValues = [...byMonth.entries()]
    .sort((a, b) => b[0].localeCompare(a[0]))
    .slice(0, 3)
    .map(([, val]) => val);
  let total = 0n;
  for (const val of recentValues) total += val;
  const n = BigInt(recentValues.length);
  const avgCents = (total + n / 2n) / n;
  return { months: recentValues.length, avgCents };
});
function applyForecastAverage() {
  const f = historicalForecastForDraft.value;
  if (!f) return;
  const whole = f.avgCents / 100n;
  const frac = (f.avgCents % 100n).toString().padStart(2, "0");
  v.value.amount = `${whole},${frac}`;
}
const thisMonthTotalExpensesCents = computed<bigint>(() =>
  groupedExpenseRows.value.reduce(
    (sum: bigint, g: ExpenseGroup) =>
      sum + (g.spentCents > 0n ? g.spentCents : g.plannedCents),
    0n,
  ),
);
const expenseTrendChartItems = computed(() =>
  coalesceExpenseTrend(
    data.value.expenseTrend || [],
    month.value,
    groupedExpenseRows.value,
  ),
);
const expenseRankingItems = computed<ExpenseRankingItem[]>(() =>
  groupedExpenseRows.value.map((g) => ({
    key: g.key,
    name: g.name,
    categoryLabel: categories[g.category] || "Sem categoria",
    valueCents: g.spentCents > 0n ? g.spentCents : g.plannedCents,
    spentCents: g.spentCents,
    plannedCents: g.plannedCents,
  })),
);
const thisMonthPlannedTotalCents = computed<bigint>(() =>
  groupedExpenseRows.value.reduce(
    (sum: bigint, g: ExpenseGroup) => sum + g.plannedCents,
    0n,
  ),
);
const thisMonthSpentTotalCents = computed<bigint>(() =>
  groupedExpenseRows.value.reduce(
    (sum: bigint, g: ExpenseGroup) => sum + g.spentCents,
    0n,
  ),
);
function unpaidUnexpectedEntries(g: ExpenseGroup): Row[] {
  return g.items
    .map((it: Row) => it.entry)
    .filter(
      (e: Row | undefined): e is Row =>
        Boolean(
          e &&
            e.position?.outstanding_cents !== "0" &&
            !matches(e.expense.id).length,
        ),
    );
}
function payExpenseGroup(g: ExpenseGroup) {
  if (g.key === UNEXPECTED_GROUP_KEY) {
    const unpaid = unpaidUnexpectedEntries(g);
    if (unpaid.length > 1) {
      expenseGroupDialog.value?.open("Unexpected");
      return;
    }
    if (unpaid.length === 1) {
      open("Pagar despesa", {
        ...unpaid[0].expense,
        ...unpaid[0].position,
      });
    }
    return;
  }
  if (g.primary.entry) {
    open("Pagar despesa", {
      ...g.primary.entry.expense,
      ...g.primary.entry.position,
    });
  }
}
const monthBalanceSummary = computed(() =>
  computeRemainingBalanceAfterMonth(
    totalBalanceCents.value === null ? null : BigInt(totalBalanceCents.value),
    overviewExpenseRows.value.map((row: Row) => ({
      isPaid: Boolean(row.isPaid),
      remainingCents: BigInt(row.remainingCents ?? 0n),
    })),
  ),
);
const thisMonthRemainingCents = computed<bigint>(() => monthBalanceSummary.value.unpaidTotalCents);
const simulatedAfterMonthCents = computed<bigint | null>(
  () => monthBalanceSummary.value.remainingBalanceCents,
);
function scheduleDueDateForMonth(
  year: number,
  month1Based: number,
  rule: string,
  dayOfMonth: number,
): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  if (rule === "fifth_business_day") {
    let business = 0;
    for (let d = 1; d <= 15; d++) {
      const dow = new Date(Date.UTC(year, month1Based - 1, d)).getUTCDay();
      if (dow !== 0 && dow !== 6) {
        business++;
        if (business === 5) {
          return `${year}-${pad(month1Based)}-${pad(d)}`;
        }
      }
    }
    return `${year}-${pad(month1Based)}-07`;
  }
  const lastDay = new Date(Date.UTC(year, month1Based, 0)).getUTCDate();
  const day = Math.min(Math.max(dayOfMonth || 1, 1), lastDay);
  return `${year}-${pad(month1Based)}-${pad(day)}`;
}
function nextDueDateForSchedule(s: Row, todayIso: string): string | null {
  if (!s?.active || !s.start_date) return null;
  const start = String(s.start_date).slice(0, 10);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(start)) return null;
  if (s.rule === "once") {
    return start >= todayIso ? start : null;
  }
  const floor = start > todayIso ? start : todayIso;
  let year = Number(floor.slice(0, 4));
  let m = Number(floor.slice(5, 7));
  for (let i = 0; i < 24; i++) {
    let due = scheduleDueDateForMonth(
      year,
      m,
      String(s.rule || ""),
      Number(s.day_of_month || 1),
    );
    if (due < start && due.slice(0, 7) === start.slice(0, 7)) {
      due = start;
    }
    if (due >= floor) return due;
    m++;
    if (m > 12) {
      m = 1;
      year++;
    }
  }
  return null;
}
const nextIncomeSchedule = computed<{
  dueDate: string;
  source: string;
  amountCents: string;
} | null>(() => {
  const todayIso = today();
  const schedules: Row[] = data.value.incomeSchedules || [];
  let best: { dueDate: string; source: string; amountCents: string } | null =
    null;
  for (const s of schedules) {
    const due = nextDueDateForSchedule(s, todayIso);
    if (!due) continue;
    if (!best || due < best.dueDate) {
      best = {
        dueDate: due,
        source: String(s.source || "Renda"),
        amountCents: String(s.amount_cents || "0"),
      };
    }
  }
  return best;
});
function selectExpenseMonth(m: string) {
  if (m === month.value || busy.value) return;
  month.value = m;
  change();
}
function openMovementsImport(mode: "upload" | "analyses") {
  movementsView.value = "import";
  nextTick(() => {
    if (mode === "analyses") {
      void importPanel.value?.openAnalyses();
    } else {
      importPanel.value?.open();
    }
  });
}
function goTo(targetPage: number, scrollToId?: string) {
  movementsView.value = "list";
  if (
    [3, 8].includes(targetPage) &&
    month.value.slice(0, 4) === today().slice(0, 4)
  )
    selectExpenseMonth(today().slice(0, 7));
  menuOpen.value = false;
  nextTick(() => {
    if (scrollToId) {
      const target = document.getElementById(scrollToId);
      if (target) {
        target.scrollIntoView({ behavior: "smooth", block: "start" });
        return;
      }
    }
    document.querySelector(".content")?.scrollTo(0, 0);
    window.scrollTo(0, 0);
    document
      .querySelector<HTMLElement>(".page-header h1")
      ?.focus({ preventScroll: true });
  });
  if (targetPage === 7 && page.value !== 7 && !settings.value) {
    settings.value = "Aparência";
  }
  page.value = targetPage;
  localStorage.setItem("alece_last_page", String(targetPage));
  localStorage.setItem("alece_last_settings", settings.value);
  codes.value = [];
  error.value = null;
  notice.value = "";
}
function selectProfile(id: string) {
  if (profile.value === id) return;
  profile.value = id;
  change();
}
function createFirstProfile() {
  onboardingErr.value = "";
  const err = validateRequiredText(onboardingName.value, "o nome do perfil", { max: 90 });
  if (err) {
    onboardingErr.value = err;
    return;
  }
  const name = onboardingName.value.trim();
  task(async () => {
    const result = await api("profile", {
      key: requestId(),
      profileData: {
        name,
        emoji: onboardingEmoji.value || "",
        timezone: "America/Fortaleza",
      },
    });
    if (onboardingEmoji.value)
      setProfileEmoji(result.id, onboardingEmoji.value);
    profile.value = result.id;
    onboardingName.value = "";
    notice.value = "Perfil criado com sucesso.";
    await refresh();
  });
}
const context = () => ({
  profile: profile.value,
  month: month.value,
  date: today(),
});
const desktopClient = isDesktopClient();
const initialConn = loadConnectionConfig();
const connectionMode = ref<ConnectionMode>(desktopClient ? initialConn.mode : "local");
const nasUrlInput = ref(initialConn.nasUrl);
const isLocalDesktopMode = computed(
  () => desktopClient && connectionMode.value === "local",
);

const serverOffline = ref(
  !isLocalDesktopMode.value && typeof navigator !== "undefined"
    ? navigator.onLine === false
    : false,
);
const reconnecting = ref(false);

function isNetworkFailure(e: unknown): boolean {
  if (isLocalDesktopMode.value) return false;
  if (e instanceof AppError) {
    if (e.isNetwork) return true;
    if (typeof e.status === "number" && e.status > 0) return false;
  }
  if (typeof navigator !== "undefined" && navigator.onLine === false) return true;
  const msg = String((e as { message?: string })?.message || e || "");
  return /failed to fetch|networkerror|load failed|err_internet_disconnected|err_connection/i.test(
    msg,
  );
}

async function tryReconnect() {
  if (reconnecting.value || isLocalDesktopMode.value) return;
  reconnecting.value = true;
  try {
    const ok = await checkServerReachable();
    if (ok) {
      serverOffline.value = false;
      error.value = null;
      await task(user.value ? load : status);
    } else {
      serverOffline.value = true;
    }
  } finally {
    reconnecting.value = false;
  }
}

async function task(f: () => Promise<void>) {
  if (busy.value) return;
  error.value = null;
  notice.value = "";
  busy.value = true;
  try {
    await f();
    serverOffline.value = false;
  } catch (e) {
    if (isNetworkFailure(e)) {
      serverOffline.value = true;
    }
    error.value = e;
  } finally {
    busy.value = false;
  }
}

function switchConnectionMode(nextMode: ConnectionMode) {
  if (connectionMode.value === nextMode) return;
  connectionMode.value = nextMode;
  if (nextMode === "local") serverOffline.value = false;
  error.value = "";
  notice.value = "";
  saveConnectionConfig({ mode: nextMode, nasUrl: nasUrlInput.value });
  if (nextMode === "local") {
    task(status);
  } else {
    user.value = undefined;
    mode.value = "Entrar";
    v.value = { remember: true };
    if (nasUrlInput.value.trim()) {
      task(status);
    }
  }
}

async function status() {
  if (desktopClient && connectionMode.value === "nas" && !nasUrlInput.value.trim()) {
    user.value = undefined;
    mode.value = "Entrar";
    v.value = { remember: true };
    return;
  }
  const s = await api("status");
  runtimeMode.value = String(s.runtime_mode || "");
  user.value = s.user.ID ? s.user : undefined;
  ensureValidSettingsTab();
  mode.value = s.initialized ? "Entrar" : "Criar administrador";
  v.value = { remember: true };
  if (user.value) await refresh();
}
async function refresh() {
  profiles.value = (await api("profiles")) || [];
  const merged = { ...profileEmojis.value };
  for (const p of profiles.value) {
    if (p.emoji) merged[p.id] = p.emoji;
  }
  profileEmojis.value = merged;
  localStorage.setItem("alece_profile_emojis", JSON.stringify(merged));
  if (!profiles.value.some((p) => p.id === profile.value))
    profile.value = profiles.value[0]?.id || "";
  await load();
}
let loadGeneration = 0;
let loadController: AbortController | null = null;
async function load() {
  const generation = ++loadGeneration;
  loadController?.abort();
  const controller = new AbortController();
  loadController = controller;
  const signal = controller.signal;
  active.value = "";
  statement.value = [];
  const params = context();
  const basePromises: Array<Promise<[string, any]>> = [
    api("recovery", {}, signal).then((res) => ["recovery", res]),
  ];
  if (admin.value) {
    basePromises.push(
      api("users", params, signal).then((res) => ["users", res || []]),
    );
  }
  const hasScope = Boolean(profile.value && month.value);
  if (hasScope) {
    for (const name of [
      "rights",
      "periods",
      "lastIncome",
      "pendingIncomes",
      "incomeSchedules",
      "accounts",
      "balances",
      "expenses",
      "expenseTrend",
      "portfolio",
      "summary",
      "plan",
      "history",
      "importedMovements",
      "matches",
      "evidence",
      "cards",
    ]) {
      basePromises.push(api(name, params, signal).then((res) => [name, res ?? []]));
    }
    if (month.value < today().slice(0, 7)) {
      const [y, m] = month.value.split("-").map(Number);
      basePromises.push(
        api(
          "balances",
          {
            ...params,
            date: new Date(y, m, 0).toLocaleDateString("sv-SE"),
          },
          signal,
        ).then((res) => ["cut", res]),
      );
    }
  }
  const d: Row = Object.fromEntries(await Promise.all(basePromises));
  if (hasScope) {
    const cardInvoices = await Promise.all(
      (d.cards || []).map(async (card: Row) => {
        const list = (await api("invoices", { ...params, id: card.id }, signal)) || [];
        return Promise.all(
          list.map(async (inv: Row) => {
            const pos = await api("invoice", { ...params, id: inv.id }, signal);
            return { ...inv, ...pos, name: card.name };
          }),
        );
      }),
    );
    d.invoices = cardInvoices.flat();
  }
  if (generation !== loadGeneration || params.profile !== profile.value || params.month !== month.value) return;
  data.value = d;
  if (d.rights?.Edit && Array.isArray(d.pendingIncomes) && d.pendingIncomes.length) {
    const next = d.pendingIncomes.find(
      (item: Row) => !shownPendingIncomes.has(`${item.schedule_id}:${item.competence}`),
    );
    if (next && !pendingIncomeDialog.value?.open && !dialog.value?.open) {
      openPendingIncome(next);
    }
  }
  if (d.rights?.Edit && profile.value && !pendingIncomeDialog.value?.open && !dialog.value?.open) {
    void checkPrevMonthInvoiceReminder();
  }
}

const INVOICE_REMINDER_DISMISS_KEY = "alece_invoice_reminder_dismissed_v1";
async function checkPrevMonthInvoiceReminder() {
  const prof = profile.value;
  if (!prof || invoiceReminderDialog.value?.open) return;
  const todayStr = today();
  const curMonth = todayStr.slice(0, 7);
  const fifth = fifthBusinessDay(curMonth);
  if (!fifth || todayStr < fifth) return;
  const prevM = prevYearMonth(curMonth);
  if (!prevM) return;
  const checkKey = `${prof}:${prevM}:${todayStr}`;
  if (checkedInvoiceReminders.has(checkKey)) return;
  checkedInvoiceReminders.add(checkKey);
  try {
    const dismissed = JSON.parse(localStorage.getItem(INVOICE_REMINDER_DISMISS_KEY) || "{}");
    if (dismissed[prof] === `${prevM}:${todayStr}`) return;
  } catch {
    // ignore storage errors
  }
  try {
    const [prevExps, prevMovs] = await Promise.all([
      api("expenses", { profile: prof, month: prevM }),
      api("importedMovements", { profile: prof, month: prevM }),
    ]);
    const cardPool = new Map<string, string[]>();
    for (const m of prevMovs || []) {
      if (m.target_type !== "expense") continue;
      const pm = String(m.payment_method || "").trim();
      if (!/^cart[aã]o\b/i.test(pm)) continue;
      const rawAmt = BigInt(m.amount_cents || "0");
      const absAmt = rawAmt < 0n ? -rawAmt : rawAmt;
      const k = `${normExpenseName(m.target_name || m.name)}|${String(m.date || "")}|${absAmt.toString()}`;
      const list = cardPool.get(k);
      if (list) list.push(pm);
      else cardPool.set(k, [pm]);
    }
    if (cardPool.size === 0) return;
    const unpaidItems: Row[] = [];
    const cardSet = new Set<string>();
    let totalCents = 0n;
    for (const entry of prevExps?.entries || []) {
      const out = BigInt(entry?.position?.outstanding_cents || "0");
      if (out <= 0n) continue;
      const exp = entry.expense;
      if (!exp || String(exp.frequency || "").trim() !== "Única") continue;
      const k = `${normExpenseName(exp.name)}|${String(exp.date || "")}|${out.toString()}`;
      const pool = cardPool.get(k);
      if (pool && pool.length > 0) {
        const pm = pool.shift()!;
        cardSet.add(pm);
        unpaidItems.push({ entry, card: pm, outstandingCents: out });
        totalCents += out;
      }
    }
    if (!unpaidItems.length || prof !== profile.value) return;
    const defaultAcc =
      unpaidItems.find((i) => i.entry?.expense?.funding_id)?.entry?.expense?.funding_id ||
      accounts.value[0]?.id ||
      "";
    invoiceReminderAccount.value = defaultAcc;
    invoiceReminderDate.value = todayStr;
    invoiceReminder.value = {
      month: prevM,
      monthLabel: formatMonthLabel(prevM),
      items: unpaidItems,
      totalCents,
      cards: [...cardSet],
    };
    if (!pendingIncomeDialog.value?.open && !dialog.value?.open) {
      invoiceReminderDialog.value?.showModal();
    }
  } catch {
    // non-blocking reminder
  }
}

function dismissInvoiceReminder() {
  const rem = invoiceReminder.value;
  if (rem && profile.value) {
    try {
      const dismissed = JSON.parse(localStorage.getItem(INVOICE_REMINDER_DISMISS_KEY) || "{}");
      dismissed[profile.value] = `${rem.month}:${today()}`;
      localStorage.setItem(INVOICE_REMINDER_DISMISS_KEY, JSON.stringify(dismissed));
    } catch {
      // ignore storage errors
    }
  }
  invoiceReminderDialog.value?.close();
  invoiceReminder.value = null;
}

function payInvoiceReminder(external: boolean) {
  const rem = invoiceReminder.value;
  if (!rem || busy.value) return;
  clearErrorsMap(invoiceErrors);
  error.value = null;
  if (!external && !invoiceReminderAccount.value) {
    invoiceErrors.account = "Selecione a conta usada para pagar a fatura.";
  }
  const dateErr = validateDateISO(invoiceReminderDate.value, { label: "data do pagamento" });
  if (dateErr) invoiceErrors.date = dateErr;
  if (hasFieldErrors(invoiceErrors)) {
    nextTick(() => focusFirstInvalidField(invoiceReminderDialog.value));
    return;
  }
  task(async () => {
    for (const item of rem.items) {
      const exp = item.entry.expense;
      const out = String(item.outstandingCents);
      await api("settle", {
        ...context(),
        month: rem.month,
        id: exp.id,
        payment: {
          idempotency_key: requestId(),
          date: invoiceReminderDate.value || today(),
          mode: "full",
          external,
          sources: external
            ? []
            : [{ account_id: invoiceReminderAccount.value, amount_cents: out }],
        },
      });
    }
    invoiceReminderDialog.value?.close();
    invoiceReminder.value = null;
    notice.value = external
      ? `Fatura de ${rem.monthLabel} marcada como paga (fonte externa).`
      : `Fatura de ${rem.monthLabel} quitada com sucesso.`;
    await load();
  });
}
function openPendingIncome(item: Row) {
  clearErrorsMap(pendingErrors);
  error.value = null;
  pendingIncomeItem.value = item;
  pendingIncomeForm.value = {
    account: item.account_id || accounts.value[0]?.id || "",
    amount: money(item.amount_cents).replace("R$ ", "").replaceAll(".", ""),
    date: item.due_date <= today() ? item.due_date : today(),
    key: requestId(),
  };
  pendingIncomeDialog.value?.showModal();
}
function confirmPendingIncome() {
  const item = pendingIncomeItem.value;
  if (!item || busy.value) return;
  clearErrorsMap(pendingErrors);
  error.value = null;
  if (!pendingIncomeForm.value.account) {
    pendingErrors.account = "Selecione a conta de recebimento.";
  }
  const amtParsed = parseMoneyInput(pendingIncomeForm.value.amount, {
    allowZero: false,
    label: "valor recebido",
  });
  if (!amtParsed.ok) pendingErrors.amount = amtParsed.error;
  const dateErr = validateDateISO(pendingIncomeForm.value.date, {
    label: "data do recebimento",
  });
  if (dateErr) pendingErrors.date = dateErr;
  if (hasFieldErrors(pendingErrors)) {
    nextTick(() => focusFirstInvalidField(pendingIncomeDialog.value));
    return;
  }
  task(async () => {
    await api("confirmIncome", {
      ...context(),
      month: item.competence,
      id: item.schedule_id,
      income: {
        source: item.source,
        account_id: pendingIncomeForm.value.account,
        amount_cents: amtParsed.ok ? amtParsed.cents : cents(pendingIncomeForm.value.amount),
        effective_date: pendingIncomeForm.value.date,
        competence: item.competence,
        idempotency_key: pendingIncomeForm.value.key,
      },
    });
    shownPendingIncomes.add(`${item.schedule_id}:${item.competence}`);
    pendingIncomeDialog.value?.close();
    pendingIncomeItem.value = null;
    await load();
  });
}
function skipPendingIncome() {
  const item = pendingIncomeItem.value;
  if (!item) return;
  task(async () => {
    await api("skipIncome", {
      ...context(),
      month: item.competence,
      id: item.schedule_id,
    });
    shownPendingIncomes.add(`${item.schedule_id}:${item.competence}`);
    pendingIncomeDialog.value?.close();
    pendingIncomeItem.value = null;
    await load();
  });
}
function matches(id: string): Row[] {
  return data.value.matches.filter((m: Row) => m.Expense === id);
}
async function change() {
  codes.value = [];
  error.value = null;
  notice.value = "";
  const seq = loadGeneration + 1;
  busy.value = true;
  try {
    await load();
  } catch (e) {
    if ((e as Error)?.name === "AbortError") return;
    error.value = e;
  } finally {
    if (loadGeneration === seq) busy.value = false;
  }
}
function shiftMonth(delta: number) {
  const [year, m] = month.value.split("-").map(Number);
  if (!year || !m) return;
  month.value = new Date(year, m - 1 + delta, 1)
    .toLocaleDateString("sv-SE")
    .slice(0, 7);
  change();
}
function switchExpenseCreateKind(kind: "Despesa" | "Lançamento") {
  if (form.value === kind) return;
  form.value = kind;
  const expenseSmart = smartExpenseDefaults(
    (data.value.expenseTrend || []).length
      ? data.value.expenseTrend
      : expenseRows.value,
    accounts.value,
  );
  const defaultAccount =
    expenseSmart.account || accounts.value[0]?.id || "";
  v.value = {
    ...v.value,
    key: requestId(),
    name: "",
    amount: "",
    installment: "",
    account: v.value.account || defaultAccount,
    category: expenseSmart.category || "Essential",
    dueDay: expenseSmart.dueDay || "",
    date:
      kind === "Lançamento"
        ? today()
        : !today().startsWith(month.value)
          ? month.value + "-01"
          : today(),
    expenseTarget:
      v.value.expenseTarget ||
      expenseEntryTargetOptions.value[0]?.value ||
      "__unexpected__",
  };
  error.value = "";
  nextTick(() =>
    dialog.value
      ?.querySelector<HTMLElement>("input:not([type=checkbox]),select")
      ?.focus({ preventScroll: true }),
  );
}
function open(name: string, row: Row = {}) {
  if ((name === "Despesa" || name === "Lançamento") && !accounts.value.length) {
    noBalanceDialog.value?.showModal();
    return;
  }
  target.value = row;
  form.value = name;
  keepAddingExpense.value = false;
  const expenseSmart =
    name === "Despesa" || name === "Lançamento"
      ? smartExpenseDefaults(
          (data.value.expenseTrend || []).length
            ? data.value.expenseTrend
            : expenseRows.value,
          accounts.value,
        )
      : null;
  const incomeSmart =
    name === "Renda"
      ? smartIncomeDefaults(data.value.incomeSchedules || [], accounts.value)
      : null;
  const defaultAccount =
    row.funding_id ||
    expenseSmart?.account ||
    incomeSmart?.account ||
    accounts.value[0]?.id;
  v.value = {
    key: requestId(),
    date:
      name === "Despesa" && !today().startsWith(month.value)
        ? month.value + "-01"
        : today(),
    category: row.category || expenseSmart?.category || "Essential",
    expenseTarget:
      row.expenseTarget ||
      expenseEntryTargetOptions.value[0]?.value ||
      "__unexpected__",
    dueDay: expenseSmart?.dueDay || "",
    frequency: "",
    incomeRule: incomeSmart?.incomeRule || "once",
    kind: name === "Conta" ? "bank" : "predictable",
    owner: user.value?.DisplayName,
    day: 1,
    closing: 5,
    due: 12,
    count: 1,
    method: "undefined",
    account: defaultAccount,
    to:
      name === "Transferência"
        ? accounts.value.find((a) => a.id !== defaultAccount)?.id || ""
        : "",
    card: data.value.cards?.[0]?.id,
    name: row.name || "",
    external: false,
    amount: row.outstanding_cents
      ? money(row.outstanding_cents).replace("R$ ", "").replaceAll(".", "")
      : "",
    ...(name === "Editar conta"
      ? { owner: row.owner, institution: row.institution }
      : {}),
  };
  if (name === "Editar despesa") {
    const rawFreq = String(row.frequency || "").trim();
    const freqMatch = /^(\d{1,2})\/mês$/i.exec(rawFreq);
    const grp: ExpenseGroup | undefined = row._group;
    const currentStatus: ExpenseStatus = (grp?.status || row._status || "pending") as ExpenseStatus;
    Object.assign(v.value, {
      category: row.kind === "unexpected" ? "Unexpected" : row.category,
      date: row.date,
      dueDay: freqMatch ? freqMatch[1] : "",
      isOneOff: rawFreq === "Única",
      installment: row.installment,
      amount: money(row.amount_cents).replace("R$ ", "").replaceAll(".", ""),
      status: currentStatus,
      initialStatus: currentStatus,
      groupKey: grp?.key || "",
      groupItems: grp?.items || [],
      groupPayments: grp?.payments || [],
    });
  }
  if (name === "Editar lançamento") {
    const isUnexp = row.kind === "unexpected" || Boolean(row.isUnexpectedGroup);
    const targetNorm = normExpenseName(row.name || row.groupName || "");
    const matchedOpt = isUnexp
      ? null
      : expenseEntryTargetOptions.value.find(
          (o) => o.value !== "__unexpected__" && normExpenseName(o.value) === targetNorm,
        );
    const paymentStatus: ExpenseStatus = (row.payment?.status || "pending") as ExpenseStatus;
    Object.assign(v.value, {
      expenseTarget: matchedOpt ? matchedOpt.value : "__unexpected__",
      name: String(row.payment?.description || row.description || row.name || "").trim(),
      date: String(row.payment?.date || row.date || today()).slice(0, 10),
      account: row.funding_id || defaultAccount,
      amount: money(row.amount_cents).replace("R$ ", "").replaceAll(".", ""),
      status: paymentStatus,
      initialStatus: paymentStatus,
      paymentEventId: String(row.payment?.eventId || ""),
      groupKey: String(row.groupKey || ""),
      costOffsets: Array.isArray(row.costOffsets) ? row.costOffsets : [],
      observation: String(row.observation || ""),
    });
  }
  if (name === "Perfil" || name === "Renomear perfil")
    v.value.emoji = row.id ? getProfileEmoji(row.id) : "";
  if (name === "Permissões")
    Object.assign(v.value, {
      access: row.Edit ? "edit" : row.View ? "view" : "none",
      view: row.View,
      edit: row.Edit,
      delete: row.Delete,
    });
  if (name === "Meus dados")
    Object.assign(v.value, {
      login: user.value?.Username,
      email: user.value?.Email,
      display: user.value?.DisplayName,
    });
  if (name === "Renda" && row.Name)
    Object.assign(v.value, {
      name: row.Name,
      amount: money(row.Expected).replace("R$ ", "").replaceAll(".", ""),
    });
  if (name === "Transferência" && row.to)
    Object.assign(v.value, {
      to: row.to,
      amount: row.amount || "",
      account: accounts.value.find((a) => a.id !== row.to)?.id,
    });
  error.value = null;
  clearErrorsMap(formErrors);
  nextTick(() => {
    if (!form.value) return;
    dialog.value?.showModal();
    dialog.value
      ?.querySelector<HTMLElement>("input:not([type=checkbox]),select")
      ?.focus({ preventScroll: true });
  });
}
function close() {
  target.value = {};
  dialog.value?.close();
  v.value = {};
  form.value = "";
  error.value = null;
  clearErrorsMap(formErrors);
}
function register() {
  const x = v.value;
  return {
    DisplayName: x.display,
    Username: x.login,
    Email: x.email,
    Password: x.password,
  };
}
const codeDialog = ref<HTMLDialogElement>();
function downloadCodes() {
  const url = URL.createObjectURL(
    new Blob([codes.value.join("\r\n")], { type: "text/plain" }),
  );
  const a = document.createElement("a");
  a.href = url;
  a.download = "alece-codigos.txt";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
function access() {
  if (busy.value || !mode.value) return;
  clearErrorsMap(accessErrors);
  error.value = null;
  const x = v.value;
  if (desktopClient && connectionMode.value === "nas") {
    const nasErr = validateNasUrlInput(nasUrlInput.value);
    if (nasErr) accessErrors.nasUrl = nasErr;
  }
  if (mode.value === "Criar administrador") {
    const dispErr = validateRequiredText(x.display, "o nome de exibição", { max: 90 });
    if (dispErr) accessErrors.display = dispErr;
    const loginErr = validateUsername(x.login);
    if (loginErr) accessErrors.login = loginErr;
    const emailErr = validateEmail(x.email, true);
    if (emailErr) accessErrors.email = emailErr;
    const passErr = validatePassword(x.password, { required: true, minLength: 8 });
    if (passErr) accessErrors.password = passErr;
  } else if (mode.value === "Recuperar senha") {
    const emailErr = validateEmail(x.email, true);
    if (emailErr) accessErrors.email = emailErr;
    const codeErr = validateRequiredText(x.code, "o código de recuperação", { max: 64 });
    if (codeErr) accessErrors.code = codeErr;
    const passErr = validatePassword(x.password, { required: true, minLength: 8 });
    if (passErr) accessErrors.password = passErr;
    if (!String(x.confirm || "")) {
      accessErrors.confirm = "Confirme a nova senha.";
    } else if (x.confirm !== x.password) {
      accessErrors.confirm = "A confirmação não confere com a senha informada.";
    }
  } else {
    const loginErr = validateRequiredText(x.login, "seu e-mail ou nome de usuário", { max: 254 });
    if (loginErr) accessErrors.login = loginErr;
    if (!String(x.password || "")) {
      accessErrors.password = "Informe sua senha.";
    }
  }
  if (hasFieldErrors(accessErrors)) {
    nextTick(() => focusFirstInvalidField(accessFormEl.value));
    return;
  }

  task(async () => {
    if (desktopClient && connectionMode.value === "nas") {
      const check = await testNasConnection(nasUrlInput.value);
      if (!check.ok) {
        throw new AppError(
          check.error || "Não foi possível conectar ao servidor NAS.",
          { isNetwork: true, endpoint: "/api/status" },
        );
      }
      nasUrlInput.value = check.url;
      saveConnectionConfig({ mode: "nas", nasUrl: check.url });
    } else if (desktopClient) {
      saveConnectionConfig({ mode: "local" });
    }
    if (mode.value === "Recuperar senha") {
      await api("recover", {
        email: String(x.email || "").trim(),
        password: x.password,
        confirmation: x.confirm,
        code: String(x.code || "").trim(),
      });
      mode.value = "Entrar";
      v.value = { remember: true };
      notice.value = "Senha alterada. Entre com a nova senha.";
      return;
    }
    if (mode.value === "Criar administrador") {
      await api("bootstrap", { registration: register() });
      mode.value = "Entrar";
    }
    const loginRes = await api("login", {
      identifier: String(x.login || "").trim(),
      password: x.password,
      remember: x.remember !== false,
    });
    if (desktopClient && connectionMode.value === "nas" && loginRes && typeof loginRes === "object" && loginRes.token) {
      setNasSessionToken(String(loginRes.token));
    }
    await status();
    if (data.value.recovery?.Pending) {
      page.value = 0;
      codes.value = await api("codes");
      data.value.recovery = await api("recovery");
      codeDialog.value?.showModal();
    }
  });
}
function clearSessionState() {
  loadGeneration++;
  loadController?.abort();
  loadController = null;
  clearNasSessionToken();
  user.value = undefined;
  profile.value = "";
  page.value = 0;
  settings.value = "Aparência";
  data.value = {};
  profiles.value = [];
  codes.value = [];
  target.value = {};
  v.value = { remember: true };
  try {
    localStorage.removeItem("alece_last_page");
    localStorage.removeItem("alece_last_settings");
  } catch {
    // ignore storage errors
  }
}
function logout() {
  task(async () => {
    try {
      await api("logout");
    } finally {
      clearSessionState();
    }
    await status();
  });
}
function validateEditorForm(): boolean {
  clearErrorsMap(formErrors);
  const x = v.value;
  switch (form.value) {
    case "Perfil":
    case "Renomear perfil": {
      const e = validateRequiredText(x.name, "o nome do perfil", { max: 90 });
      if (e) formErrors.name = e;
      break;
    }
    case "Conta":
    case "Editar conta": {
      const nErr = validateRequiredText(x.name, "o nome da conta", { max: 90 });
      if (nErr) formErrors.name = nErr;
      const oErr = validateRequiredText(x.owner, "o titular", { max: 90 });
      if (oErr) formErrors.owner = oErr;
      if (x.kind === "bank" || String(x.institution || "").trim()) {
        const iErr = validateRequiredText(x.institution, "a instituição", { max: 90 });
        if (x.kind === "bank" && iErr) formErrors.institution = iErr;
        else if (String(x.institution || "").trim().length > 90) {
          formErrors.institution = "A instituição pode ter no máximo 90 caracteres.";
        }
      }
      if (form.value === "Conta") {
        if (String(x.amount || "").trim()) {
          const parsed = parseMoneyInput(x.amount, {
            allowZero: true,
            allowNegative: true,
            required: false,
            label: "saldo inicial",
          });
          if (!parsed.ok) formErrors.amount = parsed.error;
        }
        const dErr = validateDateISO(x.date, { label: "data" });
        if (dErr) formErrors.date = dErr;
      }
      break;
    }
    case "Despesa":
    case "Editar despesa": {
      const nErr = validateRequiredText(x.name, "o nome da despesa", { max: 120 });
      if (nErr) formErrors.name = nErr;
      if (!x.category) formErrors.category = "Selecione a categoria.";
      if (!x.account) formErrors.account = "Selecione a forma de pagamento.";
      if (x.category !== "Unexpected" && String(x.dueDay ?? "").trim() !== "") {
        const dayErr = validatePositiveInt(x.dueDay, "o dia da cobrança", 1, 31, false);
        if (dayErr) formErrors.dueDay = dayErr;
      }
      const instErr = validateInstallment(x.installment || "");
      if (instErr) formErrors.installment = instErr;
      const amt = parseMoneyInput(x.amount, { allowZero: false, label: "valor" });
      if (!amt.ok) formErrors.amount = amt.error;
      break;
    }
    case "Lançamento":
    case "Editar lançamento": {
      if (form.value === "Lançamento" || x.expenseTarget === "__unexpected__") {
        const nErr = validateRequiredText(x.name, "o nome do lançamento", { max: 120 });
        if (nErr) formErrors.name = nErr;
      }
      const dErr = validateDateISO(x.date, { label: "data" });
      if (dErr) formErrors.date = dErr;
      if (!x.account) formErrors.account = "Selecione a forma de pagamento.";
      const amt = parseMoneyInput(x.amount, { allowZero: false, label: "valor" });
      if (!amt.ok) formErrors.amount = amt.error;
      break;
    }
    case "Renda": {
      const nErr = validateRequiredText(x.name, "a fonte de renda", { max: 120 });
      if (nErr) formErrors.name = nErr;
      if (!x.account) formErrors.account = "Selecione a conta.";
      const amt = parseMoneyInput(x.amount, { allowZero: false, label: "valor" });
      if (!amt.ok) formErrors.amount = amt.error;
      const dErr = validateDateISO(x.date, { label: "data" });
      if (dErr) formErrors.date = dErr;
      break;
    }
    case "Transferência": {
      if (!x.account) formErrors.account = "Selecione a conta de origem.";
      if (!x.to) formErrors.to = "Selecione a conta de destino.";
      else if (x.to === x.account) {
        formErrors.to = "A conta de destino precisa ser diferente da conta de origem.";
      }
      const amt = parseMoneyInput(x.amount, { allowZero: false, label: "valor" });
      if (!amt.ok) formErrors.amount = amt.error;
      const dErr = validateDateISO(x.date, { label: "data" });
      if (dErr) formErrors.date = dErr;
      break;
    }
    case "Pagar despesa":
    case "Pagar fatura": {
      const dErr = validateDateISO(x.date, { label: "data" });
      if (dErr) formErrors.date = dErr;
      const isExternal = form.value === "Pagar despesa" && Boolean(x.external);
      if (!isExternal) {
        if (!x.account) formErrors.account = "Selecione a conta para débito.";
        const amt = parseMoneyInput(x.amount, { allowZero: false, label: "valor" });
        if (!amt.ok) formErrors.amount = amt.error;
        if (x.second) {
          if (x.second === x.account) {
            formErrors.second = "Escolha uma segunda conta diferente da primeira.";
          }
          const extraParsed = parseMoneyInput(x.extra, {
            allowZero: false,
            label: "valor adicional",
          });
          if (!extraParsed.ok) formErrors.extra = extraParsed.error;
        }
      }
      break;
    }
    case "Cartão": {
      const nErr = validateRequiredText(x.name, "o nome do cartão", { max: 90 });
      if (nErr) formErrors.name = nErr;
      const iErr = validateRequiredText(x.issuer, "o emissor", { max: 90 });
      if (iErr) formErrors.issuer = iErr;
      const cErr = validatePositiveInt(x.closing, "o dia de fechamento", 1, 31);
      if (cErr) formErrors.closing = cErr;
      const duErr = validatePositiveInt(x.due, "o dia de vencimento", 1, 31);
      if (duErr) formErrors.due = duErr;
      if (!x.account) formErrors.account = "Selecione a conta de pagamento.";
      break;
    }
    case "Compra": {
      const nErr = validateRequiredText(x.name, "o nome da compra", { max: 120 });
      if (nErr) formErrors.name = nErr;
      if (!x.card) formErrors.card = "Selecione o cartão.";
      const cntErr = validatePositiveInt(x.count, "a quantidade de parcelas", 1, 120);
      if (cntErr) formErrors.count = cntErr;
      const amt = parseMoneyInput(x.amount, { allowZero: false, label: "valor" });
      if (!amt.ok) formErrors.amount = amt.error;
      const dErr = validateDateISO(x.date, { label: "data" });
      if (dErr) formErrors.date = dErr;
      break;
    }
    case "Estornar": {
      const dErr = validateDateISO(x.date, { label: "data" });
      if (dErr) formErrors.date = dErr;
      break;
    }
    case "Usuário": {
      const dErr = validateRequiredText(x.display, "o nome de exibição", { max: 90 });
      if (dErr) formErrors.display = dErr;
      const lErr = validateUsername(x.login);
      if (lErr) formErrors.login = lErr;
      const eErr = validateEmail(x.email, true);
      if (eErr) formErrors.email = eErr;
      const pErr = validatePassword(x.password, { required: true, minLength: 8 });
      if (pErr) formErrors.password = pErr;
      break;
    }
    case "Meus dados": {
      const dErr = validateRequiredText(x.display, "o nome de exibição", { max: 90 });
      if (dErr) formErrors.display = dErr;
      const lErr = validateUsername(x.login);
      if (lErr) formErrors.login = lErr;
      const eErr = validateEmail(x.email, true);
      if (eErr) formErrors.email = eErr;
      if (!String(x.password || "")) formErrors.password = "Informe sua senha atual.";
      if (String(x.newPassword || "")) {
        const npErr = validatePassword(x.newPassword, { required: false, minLength: 8 });
        if (npErr) formErrors.newPassword = npErr;
        if (x.confirm !== x.newPassword) {
          formErrors.confirm = "A confirmação não confere com a nova senha.";
        }
      }
      break;
    }
    case "Códigos de recuperação": {
      if (!String(x.password || "")) formErrors.password = "Informe sua senha atual.";
      break;
    }
  }
  if (hasFieldErrors(formErrors)) {
    nextTick(() => focusFirstInvalidField(dialog.value));
    return false;
  }
  return true;
}
function save() {
  if (busy.value) return;
  if (!validateEditorForm()) return;
  task(async () => {
    const x = v.value,
      t = target.value,
      key = x.key,
      p = context(),
      name = x.name,
      currency = "BRL",
      date = x.date,
      competence = p.month;
    const send = (op: string, body: Row = {}) =>
      api(op, { ...p, id: t.id || t.ID, key, ...body });
    const amount = () => cents(x.amount);
    const sources = () => [
      { account_id: x.account, amount_cents: amount() },
      ...(x.second
        ? [{ account_id: x.second, amount_cents: cents(x.extra) }]
        : []),
    ];
    switch (form.value) {
      case "Perfil":
      case "Renomear perfil": {
        const result = await send(t.id ? "rename" : "profile", {
          profileData: {
            name,
            emoji: x.emoji || "",
            timezone: t.timezone || "America/Fortaleza",
          },
        });
        const targetId = t.id || result.id;
        if (targetId) setProfileEmoji(targetId, x.emoji || "");
        if (!t.id) profile.value = result.id;
        break;
      }
      case "Conta":
        await send("account", {
          account: {
            name,
            kind: x.kind,
            owner: x.owner,
            institution: x.institution,
            currency,
            opening_balance_cents: x.amount ? amount() : null,
            reference_date: date,
          },
        });
        break;
      case "Editar conta":
        await send("editAccount", {
          update: { name, owner: x.owner, institution: x.institution },
        });
        break;
      case "Renda": {
        const rule = x.incomeRule || "once";
        if (date > today()) {
          await send("incomeSchedule", {
            incomeSchedule: {
              source: name,
              account_id: x.account,
              amount_cents: amount(),
              rule,
              start_date: date,
            },
          });
        } else {
          await send("income", {
            income: {
              source: name,
              account_id: x.account,
              amount_cents: amount(),
              effective_date: date,
              competence,
              idempotency_key: key,
            },
          });
          if (rule !== "once") {
            const [y, m, d] = date.split("-").map(Number);
            const nextMonth = new Date(y, m, 1);
            const lastDay = new Date(nextMonth.getFullYear(), nextMonth.getMonth() + 1, 0).getDate();
            const nextStart = `${nextMonth.getFullYear()}-${String(nextMonth.getMonth() + 1).padStart(2, "0")}-${String(Math.min(d, lastDay)).padStart(2, "0")}`;
            await send("incomeSchedule", {
              incomeSchedule: {
                source: name,
                account_id: x.account,
                amount_cents: amount(),
                rule,
                start_date: nextStart,
              },
            });
          }
        }
        break;
      }
      case "Transferência":
        await send("transfer", {
          transfer: {
            from_account_id: x.account,
            to_account_id: x.to,
            amount_cents: amount(),
            effective_date: date,
            idempotency_key: key,
          },
        });
        break;
      case "Editar despesa":
      case "Despesa": {
        const dayNum = Number(x.dueDay);
        const freq =
          x.category === "Unexpected"
            ? "Única"
            : dayNum >= 1 && dayNum <= 31
              ? `${dayNum}/mês`
              : form.value === "Editar despesa" && x.isOneOff
                ? "Única"
                : "Mensal";
        await send(form.value === "Despesa" ? "expense" : "updateExpense", {
          expense: {
            category: x.category === "Unexpected" ? "" : x.category,
            funding_id: x.account,
            frequency: freq,
            installment: x.installment?.trim() || "",
            name,
            currency,
            kind: x.category === "Unexpected" ? "unexpected" : "predictable",
            amount_cents: amount(),
            date,
            competence,
          },
        });
        if (form.value === "Editar despesa" && x.status && x.status !== x.initialStatus) {
          const items: Row[] = Array.isArray(x.groupItems) ? x.groupItems : [];
          const overrideKeys = Array.from(
            new Set(
              [
                x.groupKey ? `group::${x.groupKey}` : "",
                String(t.id || ""),
                ...items.map((it: Row) => String(it.ID || it.entry?.expense?.id || "")),
              ].filter(Boolean),
            ),
          );
          if (x.status === "paid") {
            setExpenseStatusOverrides(overrideKeys, null);
            const unpaidOneOffs = items.filter((it: Row) => {
              const isRec =
                it.Frequency && it.Frequency !== "Única" && it.Category !== "Unexpected";
              const out = BigInt(it.entry?.position?.outstanding_cents || "0");
              return !isRec && out > 0n && it.entry?.expense?.id;
            });
            const toPay: Array<{ id: string; amount_cents: string; account_id: string }> = [];
            if (unpaidOneOffs.length > 0) {
              for (const it of unpaidOneOffs) {
                const eid = String(it.entry.expense.id);
                const amt = eid === String(t.id || "") ? amount() : String(it.entry.position.outstanding_cents);
                toPay.push({
                  id: eid,
                  amount_cents: amt,
                  account_id: it.entry.expense.funding_id || x.account,
                });
              }
            } else {
              const unpaidRec = items.filter(
                (it: Row) =>
                  BigInt(it.entry?.position?.outstanding_cents || "0") > 0n &&
                  it.entry?.expense?.id,
              );
              if (unpaidRec.length > 0) {
                for (const it of unpaidRec) {
                  const eid = String(it.entry.expense.id);
                  const amt = eid === String(t.id || "") ? amount() : String(it.entry.position.outstanding_cents);
                  toPay.push({
                    id: eid,
                    amount_cents: amt,
                    account_id: x.account || it.entry.expense.funding_id,
                  });
                }
              } else if (t.id) {
                toPay.push({
                  id: String(t.id),
                  amount_cents: amount(),
                  account_id: x.account,
                });
              }
            }
            for (const item of toPay) {
              if (BigInt(item.amount_cents || "0") <= 0n) continue;
              await api("pay", {
                ...context(),
                id: item.id,
                payment: {
                  date: today(),
                  idempotency_key: requestId(),
                  mode: "full",
                  sources: [{ account_id: item.account_id, amount_cents: item.amount_cents }],
                },
              });
            }
          } else {
            if (x.initialStatus === "paid") {
              const evIds = Array.from(
                new Set(
                  [
                    ...(Array.isArray(x.groupPayments)
                      ? x.groupPayments.map((p: ExpensePaymentItem) => String(p.eventId || ""))
                      : []),
                    ...(Array.isArray(t._eventIds) ? t._eventIds.map(String) : []),
                  ].filter(Boolean),
                ),
              );
              for (const evId of evIds) {
                await api("reverse", {
                  ...context(),
                  id: evId,
                  key: requestId(),
                  date: today(),
                });
              }
            }
            setExpenseStatusOverrides(overrideKeys, x.status);
          }
        }
        break;
      }
      case "Lançamento": {
        const selectedOpt = expenseEntryTargetOptions.value.find(
          (o) => o.value === x.expenseTarget,
        );
        const isUnexpected =
          !selectedOpt || selectedOpt.value === "__unexpected__";
        await send("expenseEntry", {
          expenseEntry: {
            expense_name: isUnexpected ? "" : selectedOpt.label,
            category: isUnexpected ? "Unexpected" : selectedOpt.category,
            description: name,
            account_id: x.account,
            amount_cents: amount(),
            date,
            competence: date ? date.slice(0, 7) : competence,
            idempotency_key: key,
          },
        });
        break;
      }
      case "Editar lançamento": {
        const selectedOpt = expenseEntryTargetOptions.value.find(
          (o) => o.value === x.expenseTarget,
        );
        const isUnexpected =
          !selectedOpt || selectedOpt.value === "__unexpected__";
        await send("updateExpense", {
          expense: {
            category: isUnexpected ? "" : selectedOpt.category,
            funding_id: x.account,
            frequency: "Única",
            installment: "",
            name: isUnexpected ? name : selectedOpt.label,
            description: name,
            currency,
            kind: isUnexpected ? "unexpected" : "predictable",
            amount_cents: amount(),
            date,
            competence: date ? date.slice(0, 7) : competence,
          },
        });
        if (x.status && x.status !== x.initialStatus) {
          const entryId = String(t.id || "");
          if (x.groupKey) setExpenseStatusOverrides([`group::${x.groupKey}`], null);
          if (x.status === "paid") {
            setExpenseStatusOverrides([entryId], null);
            const alreadySettled = BigInt(t._settledCents || "0");
            const newAmt = BigInt(amount() || "0");
            const payAmt = newAmt > alreadySettled ? newAmt - alreadySettled : newAmt;
            if (entryId && payAmt > 0n) {
              await api("pay", {
                ...context(),
                id: entryId,
                payment: {
                  date: date || today(),
                  idempotency_key: requestId(),
                  mode: "full",
                  sources: [{ account_id: x.account, amount_cents: payAmt.toString() }],
                },
              });
            }
          } else {
            if (x.initialStatus === "paid") {
              const evIds = Array.from(
                new Set(
                  [
                    String(x.paymentEventId || ""),
                    ...(Array.isArray(t._eventIds) ? t._eventIds.map(String) : []),
                  ].filter(Boolean),
                ),
              );
              for (const evId of evIds) {
                await api("reverse", {
                  ...context(),
                  id: evId,
                  key: requestId(),
                  date: today(),
                });
              }
            }
            setExpenseStatusOverrides([entryId], x.status);
          }
        }
        break;
      }
      case "Pagar despesa":
      case "Pagar fatura": {
        if (form.value === "Pagar despesa" && x.external) {
          await send("pay", {
            payment: {
              date,
              idempotency_key: key,
              mode: "full",
              external: true,
              description: "Pagamento externo",
              account_name: "Fonte externa",
            },
          });
          break;
        }
        const list = sources();
        const partial =
          list.reduce((n, s) => n + BigInt(s.amount_cents), 0n) <
          BigInt(t.outstanding_cents);
        if (form.value === "Pagar despesa")
          await send("pay", {
            payment: {
              date,
              idempotency_key: key,
              mode: partial ? "partial" : "full",
              sources: list,
            },
          });
        else
          await send("payInvoice", {
            invoicePayment: {
              Date: date,
              IdempotencyKey: key,
              Partial: partial,
              Sources: list,
            },
          });
        break;
      }
      case "Cartão":
        await send("card", {
          card: {
            name,
            currency,
            issuer: x.issuer,
            closing_day: x.closing,
            due_day: x.due,
            payment_account_id: x.account,
          },
        });
        break;
      case "Compra":
        await send("purchase", {
          id: x.card,
          purchase: {
            name,
            currency,
            date,
            amount_cents: amount(),
            installments: x.count,
          },
        });
        break;
      case "Vincular compra":
        await send("link", { id: t.Recurrence, purchase: { id: t.Purchase } });
        break;
      case "Estornar":
        await send("reverse", { date });
        break;
      case "Arquivar conta":
        await send("archiveAccount");
        break;
      case "Arquivar perfil":
        await send("archiveProfile");
        break;
      case "Meus dados":
        await send("self", {
          registration: { ...register(), Password: x.newPassword || "" },
          password: x.password,
          confirmation: x.confirm || "",
        });
        close();
        codes.value = [];
        data.value = {};
        profiles.value = [];
        profile.value = "";
        page.value = 0;
        await status();
        notice.value = "Dados atualizados. Entre novamente.";
        return;
      case "Usuário":
        await send("user", { registration: register(), admin: !!x.admin });
        break;
      case "Permissões":
        await send("permissions", {
          userID: t.ID,
          permissions: {
            View: x.access !== "none",
            Edit: x.access === "edit",
            Delete: x.access === "edit",
          },
        });
        break;
      case "Códigos de recuperação":
        codes.value = await send("codes", { password: x.password || "" });
        break;
      default:
        throw Error("Operação desconhecida");
    }
    const savedForm = form.value;
    const keepOpen =
      (savedForm === "Despesa" || savedForm === "Lançamento") &&
      keepAddingExpense.value;
    const auto = savedForm === "Compra";
    const needsProfiles = [
      "Perfil",
      "Renomear perfil",
      "Arquivar perfil",
    ].includes(savedForm);
    if (!keepOpen) close();
    notice.value = "Operação concluída.";
    if (auto) {
      const list: Row[] = await api("matches", p);
      for (const item of list) {
        if (
          item.Exact &&
          !item.Linked &&
          list.filter(
            (m) => m.Expense === item.Expense || m.Purchase === item.Purchase,
          ).length === 1
        ) {
          await send("link", {
            id: item.Recurrence,
            purchase: { id: item.Purchase },
          });
          notice.value =
            "Compra vinculada por cartão, nome, data e valor iguais.";
        }
      }
    }
    if (needsProfiles) await refresh();
    else await load();
    if (keepOpen) {
      const expenseSmart = smartExpenseDefaults(
        (data.value.expenseTrend || []).length
          ? data.value.expenseTrend
          : expenseRows.value,
        accounts.value,
      );
      v.value = {
        ...v.value,
        key: requestId(),
        name: "",
        installment: "",
        amount: "",
        date:
          savedForm === "Lançamento"
            ? today()
            : !today().startsWith(month.value)
              ? month.value + "-01"
              : today(),
        category: expenseSmart.category || "Essential",
        account:
          savedForm === "Lançamento"
            ? v.value.account || expenseSmart.account || accounts.value[0]?.id
            : expenseSmart.account || accounts.value[0]?.id,
        dueDay: expenseSmart.dueDay || "",
        expenseTarget:
          v.value.expenseTarget ||
          expenseEntryTargetOptions.value[0]?.value ||
          "__unexpected__",
      };
      error.value = "";
      nextTick(() =>
        dialog.value
          ?.querySelector<HTMLInputElement>("input[required]")
          ?.focus({ preventScroll: true }),
      );
    }
  });
}
function exportCSV() {
  const escape = (s: string) =>
    '"' + (/^[=+@\-\s]/.test(s) ? "'" : "") + s.replaceAll('"', '""') + '"';
  const csv = [
    "Data;Nome;Fonte;Tipo;Categoria;Valor",
    ...importedMovements.value.map((r: Row) =>
      [
        formatDateBR(r.date),
        String(r.name || ""),
        movementSourceLabel(r),
        movementTypeLabel(r),
        movementCategoryLabel(r),
        formatMovementValue(r.amount_cents),
      ]
        .map(escape)
        .join(";"),
    ),
  ].join("\r\n");
  const a = document.createElement("a");
  a.href = URL.createObjectURL(new Blob(["\ufeff", csv], { type: "text/csv" }));
  a.download = "alece-movimentacoes-" + month.value + ".csv";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
function setTheme() {
  localStorage.theme = theme.value;
  syncThemeColorMeta(theme.value);
}
watch(theme, (nextTheme) => syncThemeColorMeta(nextTheme), { immediate: true });
let lastMonth = today().slice(0, 7);
function checkMonth() {
  const current = today().slice(0, 7);
  if (
    current === lastMonth ||
    busy.value ||
    !user.value ||
    document.querySelector("dialog[open]")
  )
    return;
  if (month.value === lastMonth) month.value = current;
  lastMonth = current;
  change();
}
const tick = window.setInterval(checkMonth, 60000);
const overviewGoalsCard = ref<HTMLElement | null>(null);
const overviewGoalsList = ref<HTMLElement | null>(null);
const overviewPlanCard = ref<HTMLElement | null>(null);
const overviewGoalLimit = ref(5);
let overviewResizeObserver: ResizeObserver | null = null;
let overviewLayoutRaf = 0;
function recalcOverviewGoalLimit() {
  const goalsEl = overviewGoalsCard.value;
  const listEl = overviewGoalsList.value;
  const planEl = overviewPlanCard.value;
  if (!goalsEl || !listEl || !planEl) return;
  const goalsRect = goalsEl.getBoundingClientRect();
  const planRect = planEl.getBoundingClientRect();
  if (Math.abs(goalsRect.top - planRect.top) >= 20) {
    overviewGoalLimit.value = 5;
    return;
  }
  const lastPlanChild = planEl.lastElementChild;
  if (!lastPlanChild) return;
  const planPadBottom = parseFloat(getComputedStyle(planEl).paddingBottom || "0") || 0;
  const naturalPlanHeight =
    lastPlanChild.getBoundingClientRect().bottom - planRect.top + planPadBottom;
  const listTopOffset = listEl.getBoundingClientRect().top - goalsRect.top;
  const goalsPadBottom = parseFloat(getComputedStyle(goalsEl).paddingBottom || "0") || 0;
  const available = naturalPlanHeight - listTopOffset - goalsPadBottom;
  const rows = Array.from(listEl.querySelectorAll<HTMLElement>(".kv-row"));
  let standardRowHeight = 58;
  if (rows.length > 1) {
    const nonLast = rows.slice(0, -1).map((r) => r.getBoundingClientRect().height).filter((h) => h > 0);
    if (nonLast.length) {
      standardRowHeight = nonLast.reduce((sum, h) => sum + h, 0) / nonLast.length;
    }
  } else if (rows.length === 1) {
    const h = rows[0].getBoundingClientRect().height;
    if (h > 0) standardRowHeight = h + 10;
  }
  const fit = Math.floor((available + 10) / standardRowHeight);
  overviewGoalLimit.value = Math.max(4, fit);
}
function scheduleOverviewGoalRecalc() {
  if (overviewLayoutRaf) window.cancelAnimationFrame(overviewLayoutRaf);
  overviewLayoutRaf = window.requestAnimationFrame(() => {
    overviewLayoutRaf = 0;
    recalcOverviewGoalLimit();
  });
}
watch([overviewGoalsCard, overviewPlanCard], ([goalsEl, planEl]) => {
  overviewResizeObserver?.disconnect();
  if (typeof ResizeObserver !== "undefined" && goalsEl && planEl) {
    overviewResizeObserver = new ResizeObserver(scheduleOverviewGoalRecalc);
    overviewResizeObserver.observe(goalsEl);
    overviewResizeObserver.observe(planEl);
  }
  nextTick(scheduleOverviewGoalRecalc);
});
watch(
  () => [page.value, book.value.goals.length, overviewSlices.value.length],
  () => {
    if (page.value === 0) nextTick(scheduleOverviewGoalRecalc);
  },
);
function onBackupRestored() {
  clearNasSessionToken();
  sessionStorage.setItem(
    "alece_restored_notice",
    "Backup restaurado com sucesso. Entre novamente.",
  );
  window.location.reload();
}
function onFactoryReset() {
  clearNasSessionToken();
  sessionStorage.setItem(
    "alece_restored_notice",
    "ALECE restaurado para o modo de fábrica. Crie uma nova conta de administrador para começar.",
  );
  window.location.reload();
}
let tabletMql: MediaQueryList | null = null;
let colorSchemeMql: MediaQueryList | null = null;
function syncTabletViewport() {
  if (!tabletMql) return;
  isTabletViewport.value = tabletMql.matches;
  if (!tabletMql.matches) tabletSidebarExpanded.value = false;
}
function onSystemColorSchemeChange() {
  if (theme.value === "auto") syncThemeColorMeta("auto");
}
function onWindowOffline() {
  if (!isLocalDesktopMode.value) serverOffline.value = true;
}
function onWindowOnline() {
  if (!isLocalDesktopMode.value) void tryReconnect();
}
onMounted(() => {
  if (typeof window !== "undefined" && typeof window.matchMedia === "function") {
    tabletMql = window.matchMedia("(min-width: 768px) and (max-width: 1180px)");
    syncTabletViewport();
    tabletMql.addEventListener?.("change", syncTabletViewport);

    colorSchemeMql = window.matchMedia("(prefers-color-scheme: dark)");
    colorSchemeMql.addEventListener?.("change", onSystemColorSchemeChange);
  }
  syncThemeColorMeta(theme.value);
  window.addEventListener("offline", onWindowOffline);
  window.addEventListener("online", onWindowOnline);
  window.addEventListener("focus", checkMonth);
  window.addEventListener("resize", scheduleOverviewGoalRecalc);
  const restoredNotice = sessionStorage.getItem("alece_restored_notice");
  if (restoredNotice) {
    sessionStorage.removeItem("alece_restored_notice");
  }
  task(status).finally(() => {
    if (restoredNotice) {
      notice.value = restoredNotice;
    }
  });
});
onUnmounted(() => {
  tabletMql?.removeEventListener?.("change", syncTabletViewport);
  colorSchemeMql?.removeEventListener?.("change", onSystemColorSchemeChange);
  window.removeEventListener("offline", onWindowOffline);
  window.removeEventListener("online", onWindowOnline);
  window.clearInterval(tick);
  window.removeEventListener("focus", checkMonth);
  window.removeEventListener("resize", scheduleOverviewGoalRecalc);
  overviewResizeObserver?.disconnect();
  loadController?.abort();
  if (overviewLayoutRaf) window.cancelAnimationFrame(overviewLayoutRaf);
});
</script>
<template>
  <div class="app" :data-theme="theme">
    <div
      v-if="serverOffline && !isLocalDesktopMode"
      class="offline-banner"
      role="alert"
      aria-live="assertive"
    >
      <div class="offline-banner__body">
        <WifiOff :size="18" class="offline-banner__icon" aria-hidden="true" />
        <div class="offline-banner__copy">
          <strong>Servidor inacessível</strong>
          <span>
            A conexão com o ALECE foi interrompida. Por segurança, seus dados financeiros não ficam salvos offline no navegador.
          </span>
        </div>
      </div>
      <button
        type="button"
        class="primary offline-banner__btn"
        :disabled="reconnecting"
        @click="tryReconnect"
      >
        <Loader2 v-if="reconnecting" :size="15" class="spin" aria-hidden="true" />
        <RefreshCw v-else :size="15" aria-hidden="true" />
        {{ reconnecting ? "Reconectando…" : "Tentar reconectar" }}
      </button>
    </div>
    <main v-if="!user" class="access">
      <form ref="accessFormEl" novalidate @submit.prevent="access">
        <AleceLogo />
        <div v-if="desktopClient" class="access-mode-switch" role="tablist" aria-label="Modo de conexão">
          <button
            type="button"
            role="tab"
            :aria-selected="connectionMode === 'local'"
            :class="{ active: connectionMode === 'local' }"
            @click="switchConnectionMode('local')"
          >
            Este computador
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="connectionMode === 'nas'"
            :class="{ active: connectionMode === 'nas' }"
            @click="switchConnectionMode('nas')"
          >
            Servidor NAS
          </button>
        </div>
        <h1>{{ mode || "Carregando…" }}</h1>
        <label v-if="desktopClient && connectionMode === 'nas'">
          URL da API do NAS
          <input
            required
            v-model="nasUrlInput"
            placeholder="ex.: 192.168.1.10:8080"
            autocomplete="url"
            spellcheck="false"
            :aria-invalid="Boolean(accessErrors.nasUrl)"
            :aria-describedby="accessErrors.nasUrl ? 'acc-nas-err' : undefined"
            @input="clearAccessField('nasUrl')"
          />
          <FieldError id="acc-nas-err" :message="accessErrors.nasUrl" />
        </label>
        <template v-if="mode === 'Criar administrador'"
          ><label
            >Nome de exibição<input
              required
              maxlength="90"
              v-model="v.display"
              autocomplete="name"
              :aria-invalid="Boolean(accessErrors.display)"
              :aria-describedby="accessErrors.display ? 'acc-disp-err' : undefined"
              @input="clearAccessField('display')"
            /><FieldError id="acc-disp-err" :message="accessErrors.display" /></label
        ></template>
        <label v-if="mode !== 'Recuperar senha'"
          >{{
            mode === "Entrar" ? "E-mail ou nome de usuário" : "Nome de usuário"
          }}<input
            required
            v-model="v.login"
            autocomplete="username"
            :aria-invalid="Boolean(accessErrors.login)"
            :aria-describedby="accessErrors.login ? 'acc-login-err' : undefined"
            @input="clearAccessField('login')"
          /><FieldError id="acc-login-err" :message="accessErrors.login"
        /></label>
        <label v-if="mode !== 'Entrar'"
          >E-mail<input
            required
            type="email"
            v-model="v.email"
            autocomplete="email"
            :aria-invalid="Boolean(accessErrors.email)"
            :aria-describedby="accessErrors.email ? 'acc-mail-err' : undefined"
            @input="clearAccessField('email')"
          /><FieldError id="acc-mail-err" :message="accessErrors.email"
        /></label>
        <label v-if="mode === 'Recuperar senha'"
          >Código de recuperação<input
            required
            v-model="v.code"
            autocomplete="off"
            spellcheck="false"
            :aria-invalid="Boolean(accessErrors.code)"
            :aria-describedby="accessErrors.code ? 'acc-code-err' : undefined"
            @input="clearAccessField('code')"
          /><FieldError id="acc-code-err" :message="accessErrors.code"
        /></label>
        <label
          >Senha<input
            required
            type="password"
            v-model="v.password"
            :autocomplete="mode === 'Entrar' ? 'current-password' : 'new-password'"
            :aria-invalid="Boolean(accessErrors.password)"
            :aria-describedby="accessErrors.password ? 'acc-pass-err' : undefined"
            @input="clearAccessField('password')"
          /><FieldError id="acc-pass-err" :message="accessErrors.password"
        /></label>
        <label v-if="mode === 'Recuperar senha'"
          >Confirmar senha<input
            required
            type="password"
            v-model="v.confirm"
            autocomplete="new-password"
            :aria-invalid="Boolean(accessErrors.confirm)"
            :aria-describedby="accessErrors.confirm ? 'acc-conf-err' : undefined"
            @input="clearAccessField('confirm')"
          /><FieldError id="acc-conf-err" :message="accessErrors.confirm"
        /></label>
        <label
          v-if="mode === 'Entrar'"
          style="display: flex; align-items: center; gap: 10px; cursor: pointer; font-weight: 500"
        >
          <input
            type="checkbox"
            :checked="v.remember !== false"
            @change="v.remember = ($event.target as HTMLInputElement).checked"
          />
          <span>Relembrar meu acesso</span>
        </label>
        <button class="primary" :disabled="busy || !mode">
          <Loader2 v-if="busy" :size="15" class="spin" aria-hidden="true" />
          {{ mode }}
        </button>
        <button
          v-if="mode === 'Entrar' || mode === 'Recuperar senha'"
          type="button"
          @click="
            mode = mode === 'Entrar' ? 'Recuperar senha' : 'Entrar';
            v = { remember: true };
            error = null;
            clearErrorsMap(accessErrors);
          "
        >
          {{ mode === "Entrar" ? "Esqueci minha senha" : "Voltar" }}
        </button>
        <ErrorCard v-if="error" :error="error" variant="inline" @retry="access" />
        <p>{{ notice }}</p>
      </form>
      <footer class="access-footer">
        <nav class="access-links" aria-label="Links do ALECE">
          <a
            href="https://caiotomaza.github.io/projetos/alece/"
            target="_blank"
            rel="noopener noreferrer"
            aria-label="Site do ALECE"
            title="Site do ALECE"
            ><Globe :size="20"
          /></a>
          <a
            href="https://caiotomaza.github.io/projetos/alece/documentacao/"
            target="_blank"
            rel="noopener noreferrer"
            aria-label="Documentação do ALECE"
            title="Documentação do ALECE"
            ><BookOpen :size="20"
          /></a>
          <a
            href="https://github.com/caiotomaza/alece"
            target="_blank"
            rel="noopener noreferrer"
            aria-label="Repositório do ALECE"
            title="Repositório do ALECE"
            ><Github :size="20"
          /></a>
        </nav>
      </footer>
    </main>
    <template v-else>
      <div class="sidebar-shell" :class="{ 'is-rail': sidebarCollapsed }">
      <aside class="sidebar" @keydown.esc="hideNavigation">
        <button
          type="button"
          class="nav-toggle"
          aria-controls="main-nav"
          aria-label="Menu principal"
          :aria-expanded="menuOpen"
          ref="menuToggle"
          @click="menuOpen = !menuOpen"
        >
          <Menu :size="21" />
        </button>
        <div class="sidebar-brand-row">
          <button
            v-if="sidebarCollapsed"
            type="button"
            class="brand-expand-btn"
            title="Expandir barra lateral"
            aria-label="Expandir barra lateral"
            @click="expandSidebarFromBrand"
          >
            <AleceLogo />
          </button>
          <template v-else>
            <AleceLogo />
            <button
              type="button"
              class="sidebar-pin-btn"
              title="Recolher barra lateral"
              aria-label="Recolher barra lateral"
              :aria-pressed="false"
              @click="toggleSidebar"
            >
              <PanelLeftClose :size="18" aria-hidden="true" />
            </button>
          </template>
        </div>
        <nav
          id="main-nav"
          :class="{ expanded: menuOpen }"
          class="sidebar-nav"
          :aria-label="page === 7 ? 'Configurações' : 'Navegação principal'"
        >
          <button
            v-for="item in page === 7 ? settingsNav : primaryNav"
            :key="item.label"
            class="nav-pill"
            :title="item.label"
            :aria-label="item.label"
            :aria-current="
              page === 7
                ? settings === item.label
                  ? 'page'
                  : undefined
                : page === item.page ||
                    (item.page === 0 && page === 1) ||
                    (item.page === 2 && page === 5)
                  ? 'page'
                  : undefined
            "
            @click="
              goTo(item.page);
              if (item.page === 7) selectSettingsTab(item.label);
            "
          >
            <component :is="item.icon" :size="20" aria-hidden="true" />
            <span class="nav-pill-label">{{ item.label }}</span>
          </button>
        </nav>
        <div class="sidebar-footer">
          <SidebarMenu
            panel-id="profiles-popover"
            :label="currentProfileName"
            :ariaLabel="'Perfis financeiros'"
            :emoji="getProfileEmoji(profile)"
          >
            <template #icon>
              <Users :size="20" aria-hidden="true" />
            </template>
            <template #default="{ close: closeMenu }">
              <button
                type="button"
                class="menu-item"
                :aria-current="page === 6 ? 'page' : undefined"
                @click="
                  closeMenu();
                  goTo(6);
                "
              >
                <Users :size="16" aria-hidden="true" />
                <span>Todos os perfis</span>
              </button>
              <div
                v-if="profiles.length"
                class="menu-divider"
                role="separator"
              ></div>
              <button
                v-for="p in profiles"
                :key="p.id"
                type="button"
                class="menu-item"
                :aria-pressed="profile === p.id"
                @click="
                  closeMenu();
                  selectProfile(p.id);
                "
              >
                <span
                  v-if="getProfileEmoji(p.id)"
                  class="menu-emoji"
                  aria-hidden="true"
                  >{{ getProfileEmoji(p.id) }}</span
                >
                <Users v-else :size="16" aria-hidden="true" />
                <span>{{ p.name }}</span>
              </button>
              <template v-if="admin">
                <div class="menu-divider" role="separator"></div>
                <button
                  type="button"
                  class="menu-item"
                  @click="
                    closeMenu();
                    open('Perfil');
                  "
                >
                  <Plus :size="16" aria-hidden="true" />
                  <span>Novo perfil</span>
                </button>
              </template>
            </template>
          </SidebarMenu>
          <SidebarMenu
            panel-id="user-popover"
            :label="user.DisplayName || 'Conta'"
            :ariaLabel="'Menu do usuário'"
            :initials="userInitials"
            :avatar-url="userAvatarUrl"
          >
            <template #default="{ close: closeMenu }">
              <button
                type="button"
                class="menu-item"
                :aria-current="page === 7 ? 'page' : undefined"
                @click="
                  closeMenu();
                  selectSettingsTab('Aparência');
                  goTo(7);
                "
              >
                <Settings :size="16" aria-hidden="true" />
                <span>Configurações</span>
              </button>
              <button
                type="button"
                class="menu-item"
                @click="
                  closeMenu();
                  helpDialog?.showModal();
                "
              >
                <HelpCircle :size="16" aria-hidden="true" />
                <span>Ajuda e feedback</span>
              </button>
              <div class="menu-divider" role="separator"></div>
              <button
                type="button"
                class="menu-item danger"
                :disabled="busy"
                @click="
                  closeMenu();
                  logout();
                "
              >
                <LogOut :size="16" aria-hidden="true" />
                <span>Sair</span>
              </button>
            </template>
          </SidebarMenu>
        </div>
      </aside>
      </div>
      <main class="content" :class="{ 'dense-content': isDenseView }">
        <div
          v-if="busy"
          class="top-loader"
          role="progressbar"
          aria-label="Carregando"
        />
        <div class="workspace" :class="{ 'dense-workspace': isDenseView }">
          <header class="page-header">
            <h1 tabindex="-1" :key="page + '-' + movementsView" class="page-title-row">
              <template v-if="page === 2 && movementsView === 'import'">
                <button
                  type="button"
                  class="page-crumb-link"
                  @click="movementsView = 'list'"
                >
                  Movimentações
                </button>
                <ChevronRight :size="22" class="page-crumb-sep" aria-hidden="true" />
                <span>Análises</span>
              </template>
              <template v-else>
                {{ page === 7 ? settings : nav[page] }}
              </template>
            </h1>
            <button
              class="primary expense-new"
              v-if="page === 8 && data.rights?.Edit"
              @click="investments?.open()"
            >
              <Plus :size="19" /> Novo
            </button>
            <button
              class="primary expense-new"
              v-if="page === 3 && data.rights?.Edit"
              :disabled="busy"
              @click="open('Despesa')"
            >
              <Plus :size="19" /> Novo
            </button>
            <div
              class="bar"
              v-if="page !== 8 && page !== 3 && page !== 7 && !(page === 2 && movementsView === 'import') && profile"
            >
              <button
                :disabled="busy"
                aria-label="Mês anterior"
                @click="shiftMonth(-1)"
              >
                <ChevronLeft :size="18" />
              </button>
              <AppSelect
                variant="bar"
                aria-label="Competência"
                v-model="month"
                :options="
                  periods.map((m) => ({ value: m, label: formatMonthLabel(m) }))
                "
                :disabled="busy"
                @change="change"
              />
              <button
                aria-label="Próximo mês"
                :disabled="busy"
                @click="shiftMonth(1)"
              >
                <ChevronRight :size="18" />
              </button>
              <button
                v-if="month !== today().slice(0, 7)"
                :disabled="busy"
                @click="
                  month = today().slice(0, 7);
                  change();
                "
              >
                Mês atual
              </button>
            </div>
          </header>
          <button v-if="page === 5" @click="goTo(3)">
            ‹ Voltar a Despesas
          </button>
          <p v-if="notice && !busy" class="status-toast" role="status" aria-live="polite">
            <CheckCircle2 :size="16" aria-hidden="true" />
            <span>{{ notice }}</span>
          </p>
          <p v-else class="sr-only" role="status" aria-live="polite">
            {{ busy ? "Carregando…" : "" }}
          </p>
          <ErrorCard
            v-if="!form && error"
            :error="error"
            :variant="profile && !data.summary && page !== 7 ? 'panel' : 'banner'"
            dismissible
            @dismiss="error = null"
            @retry="change()"
          />
          <p v-if="data.recovery?.Pending && page !== 7">
            <button
              @click="
                settings = 'Conta';
                goTo(7);
              "
            >
              Proteja sua conta · Gerar códigos de recuperação
            </button>
          </p>
          <template v-if="page === 7">
            <nav
              class="mobile-settings-tabs"
              aria-label="Abas de configurações"
            >
              <button
                v-for="item in settingsNav.filter((s) => s.page === 7)"
                :key="item.label"
                type="button"
                class="mobile-settings-tab"
                :aria-current="settings === item.label ? 'page' : undefined"
                @click="selectSettingsTab(item.label)"
              >
                <component :is="item.icon" :size="16" aria-hidden="true" />
                <span>{{ item.label }}</span>
              </button>
            </nav>
            <Transition name="tab-fade" mode="out-in">
              <div :key="settings">
            <section v-if="settings === 'Aparência'" class="settings-card">
              <h2>Tema</h2>
              <p>
                O modo automático acompanha as alterações de aparência do
                dispositivo.
              </p>
              <div class="theme-choices">
                <button
                  v-for="(label, key) in {
                    auto: 'Automático',
                    light: 'Claro',
                    dark: 'Escuro',
                  }"
                  :key="key"
                  :aria-pressed="theme === key"
                  @click="
                    theme = key;
                    setTheme();
                  "
                >
                  <span aria-hidden="true" :class="['theme-sample', key]"
                    ><i></i><i></i><i></i
                  ></span>
                  {{ label }}
                </button>
              </div>
            </section>
            <SettingsAccount
              v-if="settings === 'Conta'"
              :user="user"
              :recovery-remaining="data.recovery?.Remaining ?? 0"
              :codes="codes"
              @updated="
                (u) => {
                  user = u;
                  task(load);
                }
              "
              @password-changed="
                () => {
                  clearSessionState();
                  mode = 'Entrar';
                  notice = 'Senha alterada. Entre novamente com a nova senha.';
                }
              "
              @codes-generated="
                (list) => {
                  codes = list;
                  task(load);
                }
              "
              @clear-codes="codes = []"
              @download-codes="downloadCodes"
            />
            <SettingsAccounts
              v-if="admin && settings === 'Contas'"
              :users="data.users || []"
              :current-user-id="user.ID"
              @changed="task(load)"
            />
            <SettingsProfiles
              v-if="admin && settings === 'Perfis'"
              :profiles="profiles"
              :profile="profile"
              :users="data.users || []"
              :loading="busy"
              @select-profile="selectProfile"
              @new-profile="open('Perfil')"
              @rename-profile="(p) => open('Renomear perfil', p)"
              @archive-profile="open('Arquivar perfil')"
              @changed="task(load)"
            />
            <Mail v-if="admin && settings === 'E-mail'" />
            <SettingsLogs v-if="admin && settings === 'Logs'" />
            <SettingsBackup
              v-if="admin && settings === 'Backup'"
              :runtime-mode="runtimeMode"
              @restored="onBackupRestored"
              @factory-reset="onFactoryReset"
            />
            <SettingsUpdates v-if="admin && settings === 'Atualização'" />
            <SettingsHosting v-if="admin && isServerMode && settings === 'Hospedagem'" />
              </div>
            </Transition>
          </template>
          <section v-else-if="!profile && !busy" class="onboarding-card">
            <template v-if="admin">
              <h2>Crie seu perfil financeiro</h2>
              <p>
                Para começar a usar o ALECE, dê um nome ao seu perfil
                financeiro. Se quiser, escolha um emoji para identificá-lo
                facilmente.
              </p>
              <form novalidate @submit.prevent="createFirstProfile">
                <label>
                  Nome do perfil
                  <input
                    v-model="onboardingName"
                    required
                    maxlength="90"
                    placeholder="Ex.: Pessoal, Casa ou Família"
                    autocomplete="off"
                    :aria-invalid="Boolean(onboardingErr)"
                    :aria-describedby="onboardingErr ? 'onb-name-err' : undefined"
                    @input="onboardingErr = ''"
                  />
                  <FieldError id="onb-name-err" :message="onboardingErr" />
                </label>
                <div>
                  <small>Ícone (opcional)</small>
                  <div
                    class="emoji-picker"
                    role="group"
                    aria-label="Escolher emoji do perfil"
                  >
                    <button
                      v-for="e in PROFILE_EMOJI_OPTIONS"
                      :key="e"
                      type="button"
                      class="emoji-btn"
                      :aria-pressed="onboardingEmoji === e"
                      @click="onboardingEmoji = onboardingEmoji === e ? '' : e"
                    >
                      {{ e }}
                    </button>
                  </div>
                </div>
                <div class="bar">
                  <button
                    class="primary"
                    :disabled="busy || !onboardingName.trim()"
                  >
                    Criar perfil e começar
                  </button>
                </div>
              </form>
            </template>
            <p v-else>Solicite acesso a um perfil ao administrador.</p>
          </section>
          <template v-else-if="data.summary">
            <p v-if="!data.rights.Edit" class="readonly-banner">
              Modo consulta: você pode acompanhar todos os dados, mas sem fazer alterações.
            </p>
            <div
              class="bar action-bar"
              v-if="data.rights.Edit && page === 5"
            >
              <template v-if="page === 5">
                <button class="primary" @click="open('Cartão')">
                  Novo cartão
                </button>
                <button @click="open('Compra')">Registrar compra</button>
              </template>
            </div>
            <Investments
              v-if="page === 8"
              ref="investments"
              :book="book"
              :profile="profile"
              :month="month"
              :months="data.plan.Months"
              :edit="data.rights.Edit"
              :remove="data.rights.Delete"
              :busy="busy"
              :known-institutions="
                accounts
                  .map((a) => cleanAccountLabel(a.institution || a.name || ''))
                  .filter(Boolean)
              "
              @select="selectExpenseMonth"
              @saved="
                (m: string) => {
                  month = m;
                  change();
                }
              "
            />
            <Combined
              v-if="page === 6 && profiles.length > 1"
              :profiles="profiles"
              :month="month"
            />
            <div class="metrics" v-if="page === 0">
              <article class="metric balance">
                <div><Wallet :size="18" /> Saldo atual</div>
                <strong>{{ money(totalBalanceCents) }}</strong>
                <span>{{
                  data.balances.unknown_accounts
                    ? data.balances.unknown_accounts + " conta(s) sem saldo informado"
                    : "Total somado das suas contas"
                }}</span>
              </article>
              <article class="metric">
                <div>
                  <ArrowDownLeft :size="18" /> Renda
                  <span
                    v-if="nextIncomeSchedule"
                    class="metric-badge"
                    :title="`${nextIncomeSchedule.source} · ${money(nextIncomeSchedule.amountCents)}`"
                  >
                    Próx. entrada: {{ formatBrDate(nextIncomeSchedule.dueDate) }}
                  </span>
                  <button
                    v-if="data.rights.Edit"
                    aria-label="Registrar renda"
                    title="Registrar nova renda"
                    @click="open('Renda')"
                  >
                    <Plus :size="18" />
                  </button>
                </div>
                <strong>{{
                  money(data.summary.income_by_competence_cents)
                }}</strong>
                <span>Total recebido neste mês</span>
              </article>
              <article class="metric">
                <div>
                  <ArrowUpRight :size="18" /> Despesas
                  <button
                    v-if="data.rights.Edit"
                    aria-label="Nova despesa"
                    title="Cadastrar nova despesa"
                    @click="open('Despesa')"
                  >
                    <Plus :size="18" />
                  </button>
                </div>
                <strong>{{
                  money(thisMonthTotalExpensesCents.toString())
                }}</strong>
                <span>Total previsto e registrado no mês</span>
              </article>
            </div>
            <div class="overview-grid" v-if="page === 0">
              <section
                ref="overviewGoalsCard"
                class="overview-card clickable"
                @dblclick="goTo(8, 'invest-goals')"
                title="Clique duas vezes para ver objetivos"
              >
                <div class="card-head">
                  <h2>Objetivos</h2>
                  <button
                    type="button"
                    class="card-action"
                    @click="goTo(8, 'invest-goals')"
                  >
                    Ver investimentos <ChevronRight :size="15" />
                  </button>
                </div>
                <div ref="overviewGoalsList" class="kv-list">
                  <div
                    class="kv-row"
                    v-for="g in book.goals.slice(0, overviewGoalLimit)"
                    :key="g.ID"
                  >
                    <span :class="{ 'overview-goal-name-done': g.done }"
                      >{{ g.Name
                      }}<small>{{
                        g.Kind === "reserve"
                          ? data.plan.Months +
                            " meses" +
                            (g.progress ? " · " + g.progress : "")
                          : g.progress
                      }}</small></span
                    >
                    <div class="overview-goal-progress">
                      <progress
                        :value="g.percent"
                        max="100"
                        :aria-label="g.Name"
                      />
                      <b :class="{ accent: g.ready || g.done }"
                        >{{ g.percent }}%</b
                      >
                    </div>
                  </div>
                </div>
              </section>
              <section ref="overviewPlanCard" class="overview-card">
                <div class="card-head">
                  <h2>Planejamento</h2>
                  <button v-if="data.rights.Edit" class="card-action" @click="planEditor?.edit()">Editar plano</button>
                </div>
                <DonutChart
                  :slices="overviewSlices"
                  total-label="Renda"
                  :total-cents="data.summary.income_by_competence_cents"
                  :can-edit="Boolean(data.rights.Edit)"
                  @edit-plan="planEditor?.edit()"
                />
              </section>
              <section
                class="overview-card clickable"
                @dblclick="balancesModal?.open()"
                title="Clique duas vezes para ver saldos"
              >
                <div class="card-head">
                  <h2>Saldos</h2>
                  <button
                    type="button"
                    class="card-action"
                    @click="balancesModal?.open()"
                  >
                    Ver saldos
                    <ChevronRight :size="15" aria-hidden="true" />
                  </button>
                </div>
                <div class="balance-hero">
                  <strong>{{ money(totalBalanceCents) }}</strong>
                </div>
                <div v-if="!overviewAccounts.length" class="empty-state">
                  <p class="empty-state__title">Nenhuma conta cadastrada</p>
                  <p class="empty-state__desc">
                    Cadastre suas contas ou carteira para ver o saldo total atualizado.
                  </p>
                  <button
                    v-if="data.rights.Edit"
                    type="button"
                    class="primary empty-state__cta"
                    @click.stop="balancesModal?.open()"
                  >
                    Cadastrar primeira conta
                  </button>
                </div>
                <div
                  v-for="a in overviewAccounts"
                  :key="a.id"
                  class="account-row"
                  :class="{ editable: data.rights.Edit }"
                  :title="data.rights.Edit ? 'Clique duas vezes para editar ' + a.name : undefined"
                  @dblclick.stop="data.rights.Edit && balancesModal?.openEdit(a)"
                >
                  <span class="account-avatar" aria-hidden="true">
                    <Wallet v-if="a.kind === 'cash'" :size="18" />
                    <Landmark v-else :size="18" />
                  </span>
                  <div class="account-info">
                    <div class="account-title">{{ a.name }}</div>
                    <small
                      v-if="
                        a.kind === 'cash'
                          ? 'Dinheiro em espécie'.toLowerCase() !==
                            String(a.name || '')
                              .trim()
                              .toLowerCase()
                          : a.institution &&
                            String(a.institution).trim().toLowerCase() !==
                              String(a.name || '')
                                .trim()
                                .toLowerCase()
                      "
                      >{{
                        a.kind === "cash"
                          ? "Dinheiro em espécie"
                          : a.institution
                      }}</small
                    >
                  </div>
                  <span class="account-value">{{
                    money(accountBalance(a.id))
                  }}</span>
                </div>
              </section>
              <section class="overview-card this-month-card">
                <div class="card-head">
                  <h2>Este mês</h2>
                  <button
                    v-if="data.rights.Edit"
                    type="button"
                    class="card-action icon-add"
                    aria-label="Novo lançamento"
                    title="Novo lançamento"
                    @click="open('Lançamento', { expenseTarget: '__unexpected__' })"
                  >
                    <Plus :size="16" aria-hidden="true" />
                  </button>
                </div>
                <div v-if="!overviewExpenseRows.length" class="empty-state">
                  <p class="empty-state__title">Nenhuma despesa neste mês</p>
                  <p class="empty-state__desc">
                    Adicione suas contas mensais ou gastos pontuais para controlar o que já foi pago.
                  </p>
                  <button
                    v-if="data.rights.Edit"
                    type="button"
                    class="primary empty-state__cta"
                    @click="open('Despesa')"
                  >
                    Cadastrar primeira despesa
                  </button>
                </div>
                <div v-else class="table-wrap this-month-table">
                  <table>
                    <thead>
                      <tr>
                        <SortTh label="Despesa" column="name" type="text" :sort="overviewExpenseSort" @sort="(c: string, t: SortType) => toggleSort(overviewExpenseSort, c, t)" />
                        <SortTh label="Valor" column="value" type="number" :sort="overviewExpenseSort" @sort="(c: string, t: SortType) => toggleSort(overviewExpenseSort, c, t)" />
                        <SortTh class="paid-col" label="Pago" column="status" type="number" :sort="overviewExpenseSort" @sort="(c: string, t: SortType) => toggleSort(overviewExpenseSort, c, t)" />
                      </tr>
                    </thead>
                    <tbody>
                      <tr
                        v-for="row in sortedOverviewExpenseRows"
                        :key="row.ID"
                        @dblclick="editExpense(row.entry)"
                        :class="{
                          editable:
                            row.entry &&
                            canEditExpense(row.entry) &&
                            data.rights.Edit,
                          'is-paid-row': row.isPaid,
                        }"
                      >
                        <td data-label="Despesa">
                          <button
                            v-if="row.entry && canEditExpense(row.entry) && data.rights.Edit"
                            type="button"
                            class="row-tap-name"
                            @click="editExpense(row.entry)"
                          >
                            {{ row.Name }}
                          </button>
                          <span v-else>{{ row.Name }}</span>
                        </td>
                        <td data-label="Valor" class="num-cell">
                          {{ money((row.effectiveValueCents ?? 0n).toString()) }}
                        </td>
                        <td data-label="Pago" class="paid-cell" @dblclick.stop>
                          <input
                            v-if="row.payEntry || row.isPaid"
                            type="checkbox"
                            class="paid-checkbox"
                            :checked="row.isPaid"
                            :disabled="
                              !data.rights.Edit ||
                              busy ||
                              (!row.isPaid &&
                                (!row.payEntry ||
                                  matches(row.payEntry.expense.id).some(
                                    (m) => m.Linked,
                                  )))
                            "
                            :aria-label="
                              row.isPaid
                                ? 'Desmarcar pagamento de ' + row.Name
                                : 'Marcar ' + row.Name + ' como paga'
                            "
                            :title="
                              row.isPaid
                                ? 'Clique para desmarcar como paga'
                                : 'Clique para pagar'
                            "
                            @click.prevent="toggleOverviewPaid(row)"
                          />
                          <small v-else>Na fatura</small>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
                <div
                  v-if="simulatedAfterMonthCents !== null && expenseRows.length"
                  class="month-sim-row"
                  :class="{ negative: simulatedAfterMonthCents < 0n }"
                  :title="
                    thisMonthRemainingCents === 0n
                      ? `Todas as despesas deste mês estão pagas. Saldo atual: ${money(totalBalanceCents)}`
                      : `Simulação: Saldo atual (${money(totalBalanceCents)}) − Em aberto (${money(thisMonthRemainingCents.toString())}) = ${money(simulatedAfterMonthCents.toString())}`
                  "
                >
                  <span class="month-sim-label">Saldo restante</span>
                  <span class="month-sim-calc">
                    <span class="month-sim-part">{{ money(totalBalanceCents) }}</span>
                    <span class="month-sim-op" aria-hidden="true">−</span>
                    <span class="month-sim-part is-unpaid">{{
                      money(thisMonthRemainingCents.toString())
                    }}</span>
                    <span class="month-sim-op" aria-hidden="true">=</span>
                    <span class="month-sim-value">{{
                      money(simulatedAfterMonthCents.toString())
                    }}</span>
                  </span>
                </div>
              </section>
            </div>
            <div class="grid" v-if="page === 6">
              <section class="row">
                <div>
                  <h2>Renda</h2>
                  Recebida por competência
                </div>
                <strong>{{
                  money(data.summary.income_by_competence_cents)
                }}</strong>
              </section>
              <section class="row">
                <div>
                  <h2>Saldo</h2>
                  Hoje · {{ data.balances.unknown_accounts }} sem valor
                </div>
                <strong>{{
                  money(
                    data.balances.total_cents ??
                      data.balances.known_subtotal_cents,
                  )
                }}</strong>
              </section>
              <section>
                <h2>Fluxo de caixa mensal</h2>
                <div
                  class="row"
                  v-for="(label, key) in {
                    cash_income_cents: 'Entradas',
                    cash_expense_payments_cents: 'Despesas pagas',
                    cash_invoice_payments_cents: 'Faturas pagas',
                    net_cash_flow_cents: 'Resultado',
                  }"
                >
                  {{ label }}<b>{{ money(data.summary[key]) }}</b>
                </div>
              </section>
              <section>
                <h2>Este mês</h2>
                <div
                  class="row"
                  v-for="(label, key) in {
                    direct_expenses_cents: 'Despesas diretas',
                    direct_outstanding_cents: 'Em aberto',
                    card_forecast_cents: 'Previsão no cartão',
                    card_invoice_remaining_cents: 'Faturas pendentes',
                  }"
                >
                  {{ label }}<b>{{ money(data.summary[key]) }}</b>
                </div>
              </section>
            </div>

            <template v-if="page === 3">
              <ExpenseTrend
                :items="expenseTrendChartItems"
                :month="month"
                :busy="busy"
                @select="selectExpenseMonth" />
              <section class="expense-list">
                <div class="card-head">
                  <h2>Registro de despesas</h2>
                  <button
                    type="button"
                    class="expense-view-toggle"
                    :title="expenseListView === 'table' ? 'Ver gráfico e ranking de despesas' : 'Voltar para tabela de despesas'"
                    :aria-label="expenseListView === 'table' ? 'Ver gráfico e ranking de despesas' : 'Voltar para tabela de despesas'"
                    :aria-pressed="expenseListView === 'chart'"
                    @click="expenseListView = expenseListView === 'table' ? 'chart' : 'table'"
                  >
                    <TrendingUp v-if="expenseListView === 'table'" :size="18" aria-hidden="true" />
                    <Table2 v-else :size="18" aria-hidden="true" />
                  </button>
                </div>
                <ExpenseRankingChart
                  v-if="expenseListView === 'chart'"
                  :items="expenseRankingItems"
                />
                <div v-else-if="!groupedExpenseRows.length" class="empty-state">
                  <p class="empty-state__title">Nenhuma despesa registrada neste mês</p>
                  <p class="empty-state__desc">
                    Cadastre suas despesas fixas ou gastos do mês para acompanhar o previsto contra o gasto real.
                  </p>
                  <button
                    v-if="data.rights.Edit"
                    type="button"
                    class="primary empty-state__cta"
                    @click="open('Despesa')"
                  >
                    Cadastrar primeira despesa
                  </button>
                </div>
                <div v-else class="table-wrap">
                  <table>
                  <thead>
                    <tr>
                      <SortTh label="Nome" column="name" type="text" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <SortTh label="Categoria" column="category" type="text" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <SortTh label="Periodicidade" column="frequency" type="text" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <SortTh label="Forma de pagamento" column="account" type="text" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <SortTh label="Previsto" column="planned" type="number" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <SortTh label="Gasto atual" column="spent" type="number" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <SortTh label="Situação" column="status" type="text" :sort="expenseSort" @sort="(c: string, t: SortType) => toggleSort(expenseSort, c, t)" />
                      <th v-if="data.rights.Edit || data.rights.Delete">
                        Ações
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    <template v-for="g in groupedExpenseRows" :key="g.key">
                      <tr
                        @dblclick="g.key !== UNEXPECTED_GROUP_KEY && g.editTarget.entry && editExpense(g.editTarget.entry, g)"
                        :class="{
                          editable:
                            g.key !== UNEXPECTED_GROUP_KEY &&
                            g.editTarget.entry &&
                            canEditExpense(g.editTarget.entry) &&
                            data.rights.Edit,
                        }"
                      >
                        <td>
                          <button
                            type="button"
                            class="plain expense-expand-btn"
                            @dblclick.stop
                            :aria-expanded="expandedExpense === g.key"
                            @click="expandedExpense = expandedExpense === g.key ? '' : g.key"
                          >
                            <ChevronRight :size="16" aria-hidden="true" />
                            <span>{{ g.name }}</span>
                          </button>
                        </td>
                        <td data-label="Categoria">
                          {{ categories[g.category] || "Sem categoria" }}
                        </td>
                        <td data-label="Periodicidade">
                          {{ g.installment ? `${g.frequency} (${g.installment})` : g.frequency }}
                        </td>
                        <td data-label="Forma de pagamento">
                          {{ g.account }}
                        </td>
                        <td data-label="Previsto">
                          {{ money(g.plannedCents.toString()) }}
                        </td>
                        <td
                          data-label="Gasto atual"
                          :class="{ 'over-budget': g.overBudget }"
                        >
                          {{ money(g.spentCents.toString()) }}
                        </td>
                        <td data-label="Situação">
                          <span
                            class="status-pill"
                            :class="'is-' + g.status"
                          >
                            {{ g.statusLabel }}
                          </span>
                        </td>
                        <td
                          v-if="data.rights.Edit || data.rights.Delete"
                          data-label="Ações"
                          class="actions-cell"
                          @dblclick.stop
                        >
                          <div class="actions-cell-inner">
                            <RowActions
                              v-if="g.key === UNEXPECTED_GROUP_KEY"
                              :name="g.name"
                              :pay="Boolean(data.rights.Edit)"
                              :pay-done="unpaidUnexpectedEntries(g).length === 0"
                              :pay-disabled="unpaidUnexpectedEntries(g).length === 0"
                              :pay-title="
                                unpaidUnexpectedEntries(g).length === 0
                                  ? g.items.length
                                    ? 'Pago'
                                    : 'Sem gastos'
                                  : unpaidUnexpectedEntries(g).length > 1
                                    ? `Pagar ${unpaidUnexpectedEntries(g).length} imprevisíveis`
                                    : 'Pagar ' +
                                      money(unpaidUnexpectedEntries(g)[0].position.outstanding_cents)
                              "
                              :edit="false"
                              :remove="false"
                              :remove-disabled="true"
                              @pay="payExpenseGroup(g)"
                            />
                            <RowActions
                              v-else-if="g.primary.entry"
                              :name="g.name"
                              :pay="
                                Boolean(
                                  data.rights.Edit &&
                                    !matches(g.primary.entry.expense.id).length,
                                )
                              "
                              :pay-done="g.status === 'paid'"
                              :pay-disabled="g.status === 'paid'"
                              :pay-title="
                                g.status === 'paid'
                                  ? 'Pago'
                                  : 'Pagar ' +
                                    money(g.primary.entry.position.outstanding_cents)
                              "
                              :edit="
                                Boolean(
                                  canEditExpense(g.primary.entry) &&
                                    data.rights.Edit,
                                )
                              "
                              :remove="
                                Boolean(
                                  canEditExpense(g.primary.entry) &&
                                    data.rights.Delete,
                                )
                              "
                              :remove-disabled="false"
                              @pay="payExpenseGroup(g)"
                              @edit="editExpense(g.editTarget.entry, g)"
                              @remove="removeExpense(g.editTarget.entry.expense, g.editTarget.entry.payments)"
                            />
                            <template
                              v-if="
                                g.primary.entry &&
                                matches(g.primary.entry.expense.id).length
                              "
                            >
                              <small
                                v-if="
                                  matches(g.primary.entry.expense.id).some(
                                    (m) => m.Linked,
                                  )
                                "
                              >
                                Vinculada
                              </small>
                              <template
                                v-else
                                v-for="m in matches(g.primary.entry.expense.id)"
                                :key="m.Purchase || m.Name"
                              >
                                <button
                                  v-if="m.Purchase && data.rights.Edit"
                                  type="button"
                                  @click="open('Vincular compra', m)"
                                >
                                  Vincular
                                </button>
                              </template>
                            </template>
                            <small v-else-if="!g.primary.entry">Na fatura</small>
                          </div>
                        </td>
                      </tr>
                      <tr v-if="expandedExpense === g.key">
                        <td
                          :colspan="data.rights.Edit || data.rights.Delete ? 8 : 7"
                          class="history"
                        >
                          <div v-if="g.payments.length" class="table-wrap">
                            <table>
                              <thead>
                                <tr>
                                  <SortTh label="Nome" column="name" type="text" :sort="expensePaymentSort" @sort="(c: string, t: SortType) => toggleSort(expensePaymentSort, c, t)" />
                                  <SortTh label="Data" column="date" type="date" :sort="expensePaymentSort" @sort="(c: string, t: SortType) => toggleSort(expensePaymentSort, c, t)" />
                                  <SortTh label="Forma de pagamento" column="account" type="text" :sort="expensePaymentSort" @sort="(c: string, t: SortType) => toggleSort(expensePaymentSort, c, t)" />
                                  <SortTh label="Valor" column="amount" type="number" :sort="expensePaymentSort" @sort="(c: string, t: SortType) => toggleSort(expensePaymentSort, c, t)" />
                                  <SortTh label="Observação" column="observation" type="text" :sort="expensePaymentSort" @sort="(c: string, t: SortType) => toggleSort(expensePaymentSort, c, t)" />
                                  <SortTh label="Situação" column="status" type="text" :sort="expensePaymentSort" @sort="(c: string, t: SortType) => toggleSort(expensePaymentSort, c, t)" />
                                  <th v-if="data.rights.Edit || data.rights.Delete">
                                    Ações
                                  </th>
                                </tr>
                              </thead>
                              <tbody>
                                <tr
                                  v-for="p in sortedExpensePayments(g.payments)"
                                  :key="p.id"
                                  :class="{
                                    editable: Boolean(
                                      p.parentRow.entry &&
                                        canEditExpense(p.parentRow.entry) &&
                                        data.rights.Edit,
                                    ),
                                  }"
                                  @dblclick.stop="editExpensePayment(p, g)"
                                >
                                  <td data-label="Nome">
                                    {{ p.description || 'Pagamento registrado' }}
                                  </td>
                                  <td data-label="Data">
                                    {{ p.date ? String(p.date).slice(0, 10).split('-').reverse().join('/') : '—' }}
                                  </td>
                                  <td data-label="Forma de pagamento">
                                    {{ p.account || '—' }}
                                  </td>
                                  <td data-label="Valor">
                                    {{ money(p.amountCents) }}
                                  </td>
                                  <td data-label="Observação">
                                    <span v-if="p.observation" class="obs-pill">
                                      {{ p.observation }}
                                    </span>
                                    <span v-else class="muted">—</span>
                                  </td>
                                  <td data-label="Situação">
                                    <span
                                      class="status-pill"
                                      :class="'is-' + p.status"
                                    >
                                      {{ p.statusLabel }}
                                    </span>
                                  </td>
                                  <td
                                    v-if="data.rights.Edit || data.rights.Delete"
                                    data-label="Ações"
                                    class="actions-cell"
                                    @dblclick.stop
                                  >
                                    <div class="actions-cell-inner">
                                      <RowActions
                                        v-if="p.parentRow.entry"
                                        :name="p.description || g.name"
                                        :pay="
                                          Boolean(
                                            data.rights.Edit &&
                                              !matches(p.parentRow.entry.expense.id).length,
                                          )
                                        "
                                        :pay-done="p.status === 'paid'"
                                        :pay-disabled="p.status === 'paid'"
                                        :pay-title="
                                          p.status === 'paid'
                                            ? 'Pago'
                                            : 'Pagar ' +
                                              money(p.parentRow.entry.position.outstanding_cents)
                                        "
                                        :edit="
                                          Boolean(
                                            canEditExpense(p.parentRow.entry) &&
                                              data.rights.Edit,
                                          )
                                        "
                                        :remove="
                                          Boolean(
                                            canEditExpense(p.parentRow.entry) &&
                                              data.rights.Delete,
                                          )
                                        "
                                        :remove-disabled="false"
                                        @pay="
                                          open('Pagar despesa', {
                                            ...p.parentRow.entry.expense,
                                            ...p.parentRow.entry.position,
                                          })
                                        "
                                        @edit="editExpensePayment(p, g)"
                                        @remove="removeExpensePayment(p)"
                                      />
                                      <small v-else-if="!p.parentRow.entry">Na fatura</small>
                                    </div>
                                  </td>
                                </tr>
                              </tbody>
                            </table>
                          </div>
                          <p v-else class="expense-history-empty">
                            Nenhum pagamento registrado neste mês.
                          </p>
                        </td>
                      </tr>
                    </template>
                  </tbody>
                  </table>
                </div>
                <div class="expense-tools">
                  <div
                    class="expense-totals-bar"
                    role="region"
                    aria-label="Totais de despesas do mês"
                  >
                    <span class="expense-total-cell expense-total-label"
                      >Total previsto</span
                    >
                    <span class="expense-total-cell expense-total-value">{{
                      money(String(thisMonthPlannedTotalCents))
                    }}</span>
                    <span class="expense-total-cell expense-total-label"
                      >Total gasto</span
                    >
                    <span class="expense-total-cell expense-total-value">{{
                      money(String(thisMonthSpentTotalCents))
                    }}</span>
                  </div>
                  <div class="expense-tools-actions">
                    <Group
                      v-if="data.rights.Edit"
                      ref="expenseGroupDialog"
                      :data="data"
                      :profile="profile"
                      @saved="change"
                    />
                  </div>
                </div></section
            ></template>

            <template v-if="page === 5"
              ><section>
                <h2>Meus cartões</h2>
                <div v-if="!data.cards.length" class="empty-state">
                  <p class="empty-state__title">Nenhum cartão cadastrado</p>
                  <p class="empty-state__desc">
                    Cadastre seus cartões de crédito para acompanhar fechamento, vencimento e faturas por mês.
                  </p>
                  <button
                    v-if="data.rights.Edit"
                    type="button"
                    class="primary empty-state__cta"
                    @click="open('Cartão')"
                  >
                    Cadastrar primeiro cartão
                  </button>
                </div>
                <div class="row" v-for="c in data.cards">
                  {{ c.name }} · {{ c.issuer
                  }}<span
                    >Fecha dia {{ c.closing_day }} · Vence dia
                    {{ c.due_day }}</span
                  >
                </div>
              </section>
              <section>
                <h2>Faturas · todos os períodos</h2>
                <div class="row" v-for="i in data.invoices">
                  {{ i.name }} · {{ i.cycle.due_date
                  }}<b>{{ money(i.amount_cents) }}</b
                  ><b v-if="!data.rights.Edit"
                    >Pendente {{ money(i.outstanding_cents) }}</b
                  ><button
                    v-else-if="i.outstanding_cents !== '0'"
                    @click="open('Pagar fatura', i)"
                  >
                    Pagar {{ money(i.outstanding_cents) }}</button
                  ><span v-else>Pago</span>
                </div>
              </section></template
            >
            <ImportPanel
              v-if="page === 2 && data.rights.Edit && movementsView === 'import'"
              ref="importPanel"
              :inline="true"
              :profile="profile"
              :month="month"
              :data="data"
              @applied="change"
              @close="movementsView = 'list'"
            />
            <section v-if="(page === 2 && movementsView === 'list') || page === 6" class="settings-card">
              <div class="card-head">
                <h2>Movimentações</h2>
                <div class="bar">
                  <button
                    v-if="page === 2 && data.rights.Edit"
                    type="button"
                    @click="openMovementsImport('analyses')"
                  >
                    Reanalisar
                  </button>
                  <button type="button" @click="exportCSV">Exportar CSV</button>
                  <button
                    v-if="page === 2 && data.rights.Edit"
                    type="button"
                    class="primary"
                    @click="openMovementsImport('upload')"
                  >
                    Importar
                  </button>
                </div>
              </div>
              <div v-if="!importedMovements.length" class="empty-state">
                <p class="empty-state__title">Nenhuma movimentação neste período</p>
                <p class="empty-state__desc">
                  Importe seus extratos ou faturas (PDF, OFX, CSV ou Excel), ou mude o mês no topo para ver outros períodos.
                </p>
                <button
                  v-if="page === 2 && data.rights.Edit"
                  type="button"
                  class="primary empty-state__cta"
                  @click="openMovementsImport('upload')"
                >
                  Importar extratos
                </button>
              </div>
              <div v-else class="table-wrap movements-table">
                <table>
                  <thead>
                    <tr>
                      <SortTh label="Data" column="date" type="date" :sort="movementsSort" @sort="(c: string, t: SortType) => toggleSort(movementsSort, c, t)" />
                      <SortTh label="Nome" column="name" type="text" :sort="movementsSort" @sort="(c: string, t: SortType) => toggleSort(movementsSort, c, t)" />
                      <SortTh label="Fonte" column="source" type="text" :sort="movementsSort" @sort="(c: string, t: SortType) => toggleSort(movementsSort, c, t)" />
                      <SortTh label="Tipo" column="type" type="text" :sort="movementsSort" @sort="(c: string, t: SortType) => toggleSort(movementsSort, c, t)" />
                      <SortTh label="Categoria" column="category" type="text" :sort="movementsSort" @sort="(c: string, t: SortType) => toggleSort(movementsSort, c, t)" />
                      <SortTh label="Valor" column="amount" type="number" :sort="movementsSort" @sort="(c: string, t: SortType) => toggleSort(movementsSort, c, t)" />
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="r in sortedImportedMovements" :key="r.id">
                      <td data-label="Data">{{ formatDateBR(r.date) }}</td>
                      <td data-label="Nome">{{ r.name }}</td>
                      <td data-label="Fonte">{{ movementSourceLabel(r) }}</td>
                      <td data-label="Tipo">{{ movementTypeLabel(r) }}</td>
                      <td data-label="Categoria">{{ movementCategoryLabel(r) }}</td>
                      <td
                        data-label="Valor"
                        class="movement-val"
                        :class="{ 'movement-in': isPositiveMovement(r.amount_cents) }"
                      >
                        {{ formatMovementValue(r.amount_cents) }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>
          </template>
        </div>
      </main>
      <nav
        class="mobile-bottom-nav"
        aria-label="Navegação principal móvel"
      >
        <button
          v-for="item in primaryNav"
          :key="'mob-' + item.label"
          type="button"
          class="mobile-nav-item"
          :aria-current="
            page === item.page ||
            (item.page === 0 && page === 1) ||
            (item.page === 2 && page === 5)
              ? 'page'
              : undefined
          "
          @click="goTo(item.page)"
        >
          <component :is="item.icon" :size="20" aria-hidden="true" />
          <span>{{ item.label === 'Visão geral' ? 'Início' : item.label }}</span>
        </button>
        <button
          type="button"
          class="mobile-nav-item"
          :aria-current="page === 7 ? 'page' : undefined"
          @click="
            if (page === 7) {
              goTo(0);
            } else {
              selectSettingsTab(settings || 'Aparência');
              goTo(7);
            }
          "
        >
          <Settings :size="20" aria-hidden="true" />
          <span>Ajustes</span>
        </button>
      </nav>
    </template>
    <dialog
      aria-label="Códigos de recuperação"
      ref="codeDialog"
      v-dismiss="() => null"
      @close="codes = []"
    >
      <h2>Códigos de recuperação</h2>
      <p>
        Guarde os seis códigos em local seguro. Cada código funciona uma vez e
        não será exibido de novo.
      </p>
      <code v-if="page !== 7" v-for="c in codes">{{ c }}</code>
      <div class="bar">
        <button @click="downloadCodes">Baixar códigos</button
        ><button @click="codeDialog?.close()">Já guardei</button>
      </div>
    </dialog>
    <dialog
      ref="dialog"
      v-dismiss="() => v"
      :class="[
        'editor',
        {
          'is-cost-offset':
            form === 'Editar lançamento' &&
            Array.isArray(v.costOffsets) &&
            v.costOffsets.length > 0,
        },
      ]"
      aria-labelledby="editor-title"
      @cancel.prevent="!busy && close()"
    >
      <form novalidate @submit.prevent="save" v-if="form">
        <div class="editor-head">
          <h2 id="editor-title">
            {{
              form === "Despesa" || form === "Lançamento"
                ? "Novo"
                : form === "Renda"
                  ? "Registrar renda"
                  : form === "Conta"
                    ? "Nova conta"
                    : form
            }}
          </h2>
          <div v-if="form === 'Pagar despesa'" class="external-pay-toggle">
            <span class="external-pay-label">Fonte externa</span>
            <button
              type="button"
              role="switch"
              :aria-checked="Boolean(v.external)"
              aria-label="Pago com fonte externa (sem descontar do saldo)"
              class="toggle-switch"
              :class="{ 'is-on': Boolean(v.external) }"
              @click="v.external = !v.external"
            >
              <span class="toggle-switch-track" aria-hidden="true">
                <span class="toggle-switch-thumb" />
              </span>
            </button>
          </div>
        </div>
        <div
          v-if="form === 'Despesa' || form === 'Lançamento'"
          class="new-kind"
          role="group"
          aria-label="Tipo de cadastro"
        >
          <button
            type="button"
            :aria-pressed="form === 'Despesa'"
            @click="switchExpenseCreateKind('Despesa')"
          >
            Nova despesa
          </button>
          <button
            type="button"
            :aria-pressed="form === 'Lançamento'"
            @click="switchExpenseCreateKind('Lançamento')"
          >
            Novo lançamento
          </button>
        </div>
        <p class="context" v-if="form !== 'Editar despesa' && form !== 'Editar lançamento' && page !== 7">
          {{ profiles.find((p) => p.id === profile)?.name }} ·
          {{ formatMonthLabel(month) }}
        </p>
        <p v-if="target.Name || target.name">
          {{ target.Name || target.name }}
          {{ target.Amount ? money(target.Amount) : "" }}
        </p>
        <label
          v-if="
            [
              'Perfil',
              'Renomear perfil',
              'Conta',
              'Editar conta',
              'Renda',
              'Cartão',
              'Compra',
            ].includes(form)
          "
          >{{ form === "Renda" ? "Fonte" : "Nome"
          }}<input
            v-model="v.name"
            required
            maxlength="120"
            :aria-invalid="Boolean(formErrors.name)"
            :aria-describedby="formErrors.name ? 'ed-name-err' : undefined"
            @input="clearFormField('name')"
          /><FieldError id="ed-name-err" :message="formErrors.name"
        /></label>
        <div v-if="form === 'Perfil' || form === 'Renomear perfil'">
          <small>Ícone (opcional)</small>
          <div
            class="emoji-picker"
            role="group"
            aria-label="Escolher emoji do perfil"
          >
            <button
              v-for="e in PROFILE_EMOJI_OPTIONS"
              :key="e"
              type="button"
              class="emoji-btn"
              :aria-pressed="v.emoji === e"
              @click="v.emoji = v.emoji === e ? '' : e"
            >
              {{ e }}
            </button>
          </div>
        </div>
        <label v-if="form === 'Conta'"
          >Tipo<AppSelect
            v-model="v.kind"
            aria-label="Tipo"
            :options="[
              { value: 'bank', label: 'Conta bancária' },
              { value: 'cash', label: 'Dinheiro' },
              { value: 'other', label: 'Outro' },
            ]"
        /></label>
        <template v-if="form === 'Editar conta' || form === 'Conta'"
          ><label
            >Titular<input
              required
              maxlength="90"
              v-model="v.owner"
              :aria-invalid="Boolean(formErrors.owner)"
              :aria-describedby="formErrors.owner ? 'ed-owner-err' : undefined"
              @input="clearFormField('owner')"
            /><FieldError id="ed-owner-err" :message="formErrors.owner" /></label
          ><label
            >Instituição<input
              maxlength="90"
              v-model="v.institution"
              :required="v.kind === 'bank'"
              :aria-invalid="Boolean(formErrors.institution)"
              :aria-describedby="formErrors.institution ? 'ed-inst-err' : undefined"
              @input="clearFormField('institution')"
            /><FieldError id="ed-inst-err" :message="formErrors.institution" /></label
        ></template>
        <template v-if="form === 'Despesa' || form === 'Editar despesa'">
          <label
            ><span>Nome <b aria-hidden="true">*</b></span
            ><input
              required
              maxlength="120"
              v-model="v.name"
              autocomplete="off"
              :aria-invalid="Boolean(formErrors.name)"
              :aria-describedby="formErrors.name ? 'ed-exp-name-err' : undefined"
              @input="clearFormField('name')"
            /><FieldError id="ed-exp-name-err" :message="formErrors.name"
          /></label>
          <label :class="{ 'is-invalid': Boolean(formErrors.category) }"
            ><span>Categoria <b aria-hidden="true">*</b></span
            ><AppSelect
              v-model="v.category"
              aria-label="Categoria"
              :options="
                Object.entries(categories)
                  .filter(
                    ([value]) =>
                      form === 'Editar despesa' || value !== 'Unexpected',
                  )
                  .map(([value, label]) => ({
                    value,
                    label,
                  }))
              "
              @update:model-value="clearFormField('category')"
            /><FieldError id="ed-exp-cat-err" :message="formErrors.category"
          /></label>
          <label :class="{ 'is-invalid': Boolean(formErrors.account) }"
            ><span>Forma de pagamento <b aria-hidden="true">*</b></span
            ><AppSelect
              v-model="v.account"
              aria-label="Forma de pagamento"
              :options="accounts.map((a) => ({ value: a.id, label: a.name }))"
              @update:model-value="clearFormField('account')"
            /><FieldError id="ed-exp-acc-err" :message="formErrors.account"
          /></label>
          <label v-if="v.category === 'Unexpected'"
            >Periodicidade<input readonly value="Única"
          /></label>
          <label v-else
            >Dia da cobrança (mensal)<input
              type="number"
              min="1"
              max="31"
              v-model="v.dueDay"
              placeholder="Ex. 15"
              :aria-invalid="Boolean(formErrors.dueDay)"
              :aria-describedby="formErrors.dueDay ? 'ed-due-err' : undefined"
              @input="clearFormField('dueDay')"
            /><FieldError id="ed-due-err" :message="formErrors.dueDay"
          /></label>
          <label
            >Parcela<input
              v-model="v.installment"
              maxlength="16"
              placeholder="Ex. 2/6"
              :aria-invalid="Boolean(formErrors.installment)"
              :aria-describedby="formErrors.installment ? 'ed-instl-err' : undefined"
              @input="clearFormField('installment')"
            /><FieldError id="ed-instl-err" :message="formErrors.installment"
          /></label>
          <label class="expense-value"
            ><span
              >{{
                v.category === "Unexpected"
                  ? "Valor em R$"
                  : "Valor previsto em R$"
              }}
              <b aria-hidden="true">*</b></span
            ><input
              inputmode="decimal"
              required
              v-model="v.amount"
              placeholder="0,00"
              :aria-invalid="Boolean(formErrors.amount)"
              :aria-describedby="formErrors.amount ? 'ed-exp-amt-err' : undefined"
              @input="clearFormField('amount')"
            /><FieldError id="ed-exp-amt-err" :message="formErrors.amount"
          /></label>
          <label v-if="form === 'Editar despesa'"
            ><span>Situação</span
            ><AppSelect
              v-model="v.status"
              aria-label="Situação"
              :options="EXPENSE_STATUS_OPTIONS"
          /></label>
          <div
            v-if="historicalForecastForDraft"
            class="forecast-hint"
          >
            <span>
              Média histórica ({{ historicalForecastForDraft.months }}
              {{ historicalForecastForDraft.months === 1 ? "mês" : "meses" }}):
              <strong>{{ money(historicalForecastForDraft.avgCents.toString()) }}</strong>
            </span>
            <button
              type="button"
              class="forecast-apply-btn"
              @click="applyForecastAverage"
            >
              Usar média
            </button>
          </div>
          <small
            >{{
              v.category === "Unexpected"
                ? "Esta despesa vale só para o mês selecionado."
                : "Essa conta aparece todo mês como previsão. Os pagamentos que você registrar ou importar vão somando no gasto atual."
            }}
            O dinheiro só sai da sua conta quando você confirmar o pagamento.</small
          >
        </template>
        <template v-if="form === 'Lançamento' || form === 'Editar lançamento'">
          <label
            ><span>Despesa <b aria-hidden="true">*</b></span
            ><AppSelect
              v-model="v.expenseTarget"
              aria-label="Despesa"
              :options="
                expenseEntryTargetOptions.map((o) => ({
                  value: o.value,
                  label: o.label,
                }))
              "
          /></label>
          <label
            ><span>Nome <b aria-hidden="true">*</b></span
            ><input
              required
              maxlength="120"
              v-model="v.name"
              autocomplete="off"
              placeholder="Ex. Pagamento boleto..."
              :aria-invalid="Boolean(formErrors.name)"
              :aria-describedby="formErrors.name ? 'ed-ent-name-err' : undefined"
              @input="clearFormField('name')"
            /><FieldError id="ed-ent-name-err" :message="formErrors.name"
          /></label>
          <label
            ><span>Data <b aria-hidden="true">*</b></span
            ><input
              type="date"
              required
              v-model="v.date"
              :aria-invalid="Boolean(formErrors.date)"
              :aria-describedby="formErrors.date ? 'ed-ent-date-err' : undefined"
              @input="clearFormField('date')"
            /><FieldError id="ed-ent-date-err" :message="formErrors.date"
          /></label>
          <label :class="{ 'is-invalid': Boolean(formErrors.account) }"
            ><span>Forma de pagamento <b aria-hidden="true">*</b></span
            ><AppSelect
              v-model="v.account"
              aria-label="Forma de pagamento"
              :options="accounts.map((a) => ({ value: a.id, label: a.name }))"
              @update:model-value="clearFormField('account')"
            /><FieldError id="ed-ent-acc-err" :message="formErrors.account"
          /></label>
          <label class="expense-value"
            ><span>Valor em R$ <b aria-hidden="true">*</b></span
            ><input
              inputmode="decimal"
              required
              v-model="v.amount"
              placeholder="0,00"
              :aria-invalid="Boolean(formErrors.amount)"
              :aria-describedby="formErrors.amount ? 'ed-ent-amt-err' : undefined"
              @input="clearFormField('amount')"
            /><FieldError id="ed-ent-amt-err" :message="formErrors.amount"
          /></label>
          <label v-if="form === 'Editar lançamento'"
            ><span>Situação</span
            ><AppSelect
              v-model="v.status"
              aria-label="Situação"
              :options="EXPENSE_STATUS_OPTIONS"
          /></label>
          <div
            v-if="form === 'Editar lançamento' && Array.isArray(v.costOffsets) && v.costOffsets.length > 0"
            class="cost-offset-card"
            role="region"
            aria-label="Detalhes da ajuda de custo"
          >
            <div class="cost-offset-card__head">
              <span class="obs-pill">Ajuda de custo</span>
              <strong class="cost-offset-card__total">
                {{ money(v.costOffsets.reduce((s: bigint, o: CostOffsetInfo) => s + BigInt(o.amountCents || '0'), 0n).toString()) }}
              </strong>
            </div>
            <div class="cost-offset-card__list">
              <div
                v-for="o in v.costOffsets"
                :key="o.id"
                class="cost-offset-card__item"
              >
                <div class="cost-offset-card__main">
                  <span class="cost-offset-card__origin">{{ o.origin }}</span>
                  <span class="cost-offset-card__meta">
                    {{ o.date ? String(o.date).slice(0, 10).split('-').reverse().join('/') : '—' }}
                    <template v-if="o.source"> · {{ o.source }}</template>
                  </span>
                </div>
                <strong class="cost-offset-card__amount">
                  {{ money(o.amountCents) }}
                </strong>
              </div>
            </div>
          </div>
          <small v-if="form === 'Editar lançamento'"
            >Você pode mover este lançamento para qualquer despesa cadastrada ou
            para Imprevisíveis e ajustar data, conta, valor ou situação.</small
          >
          <small v-else
            >Fica em aberto em Este mês e dentro da despesa escolhida. O saldo
            só diminui depois que você marcar como pago.</small
          >
        </template>
        <template v-if="form === 'Cartão'"
          ><label
            >Emissor<input
              required
              maxlength="90"
              v-model="v.issuer"
              :aria-invalid="Boolean(formErrors.issuer)"
              :aria-describedby="formErrors.issuer ? 'ed-issuer-err' : undefined"
              @input="clearFormField('issuer')"
            /><FieldError id="ed-issuer-err" :message="formErrors.issuer" /></label
          ><label
            >Dia de fechamento<input
              type="number"
              min="1"
              max="31"
              required
              v-model="v.closing"
              :aria-invalid="Boolean(formErrors.closing)"
              :aria-describedby="formErrors.closing ? 'ed-close-err' : undefined"
              @input="clearFormField('closing')"
            /><FieldError id="ed-close-err" :message="formErrors.closing" /></label
          ><label
            >Dia de vencimento<input
              type="number"
              min="1"
              max="31"
              required
              v-model="v.due"
              :aria-invalid="Boolean(formErrors.due)"
              :aria-describedby="formErrors.due ? 'ed-cdue-err' : undefined"
              @input="clearFormField('due')"
            /><FieldError id="ed-cdue-err" :message="formErrors.due" /></label
        ></template>
        <label v-if="form === 'Compra'" :class="{ 'is-invalid': Boolean(formErrors.card) }"
          >Cartão<AppSelect
            v-model="v.card"
            aria-label="Cartão"
            :options="(data.cards || []).map((c: Row) => ({ value: c.id, label: c.name }))"
            @update:model-value="clearFormField('card')"
          /><FieldError id="ed-card-err" :message="formErrors.card"
        /></label>
        <label v-if="form === 'Compra'"
          >Parcelas<input
            type="number"
            min="1"
            max="120"
            required
            v-model="v.count"
            :aria-invalid="Boolean(formErrors.count)"
            :aria-describedby="formErrors.count ? 'ed-cnt-err' : undefined"
            @input="clearFormField('count')"
          /><FieldError id="ed-cnt-err" :message="formErrors.count"
        /></label>
        <small
          v-if="form === 'Pagar despesa' && v.external"
          class="external-pay-hint"
        >
          Marca como pago sem descontar de nenhuma conta sua (útil quando outra
          pessoa pagou ou o valor veio de fora).
        </small>
        <label
          v-if="
            [
              'Renda',
              'Transferência',
              'Pagar despesa',
              'Pagar fatura',
              'Cartão',
            ].includes(form)
          "
          :class="{
            'field-disabled': form === 'Pagar despesa' && Boolean(v.external),
            'is-invalid': Boolean(formErrors.account),
          }"
          >Conta{{ accounts.length ? "" : " · cadastre em Saldos"
          }}<AppSelect
            v-model="v.account"
            aria-label="Conta"
            :disabled="form === 'Pagar despesa' && Boolean(v.external)"
            :options="accounts.map((a) => ({ value: a.id, label: a.name }))"
            @update:model-value="clearFormField('account')"
          /><FieldError id="ed-acc-err" :message="formErrors.account"
        /></label>
        <label v-if="form === 'Transferência'" :class="{ 'is-invalid': Boolean(formErrors.to) }"
          >Destino<AppSelect
            v-model="v.to"
            aria-label="Destino"
            :options="
              accounts
                .filter((a) => a.id !== v.account)
                .map((a) => ({ value: a.id, label: a.name }))
            "
            @update:model-value="clearFormField('to')"
          /><FieldError id="ed-to-err" :message="formErrors.to"
        /></label>
        <label
          v-if="
            [
              'Renda',
              'Transferência',
              'Pagar despesa',
              'Pagar fatura',
              'Conta',
              'Compra',
            ].includes(form)
          "
          :class="{ 'field-disabled': form === 'Pagar despesa' && Boolean(v.external) }"
          >{{ form === "Conta" ? "Saldo inicial (opcional)" : "Valor" }} em
          R$<input
            inputmode="decimal"
            :disabled="form === 'Pagar despesa' && Boolean(v.external)"
            :required="form !== 'Conta' && !(form === 'Pagar despesa' && v.external)"
            v-model="v.amount"
            :aria-invalid="Boolean(formErrors.amount)"
            :aria-describedby="formErrors.amount ? 'ed-amt-err' : undefined"
            @input="clearFormField('amount')"
          /><FieldError id="ed-amt-err" :message="formErrors.amount"
        /></label>
        <template v-if="form.startsWith('Pagar')"
          ><label
            :class="{
              'field-disabled': form === 'Pagar despesa' && Boolean(v.external),
              'is-invalid': Boolean(formErrors.second),
            }"
            >Segunda conta<AppSelect
              v-model="v.second"
              aria-label="Segunda conta"
              :disabled="form === 'Pagar despesa' && Boolean(v.external)"
              :options="[
                { value: '', label: 'Nenhuma' },
                ...accounts
                  .filter((a) => a.id !== v.account)
                  .map((a) => ({ value: a.id, label: a.name })),
              ]"
              @update:model-value="clearFormField('second'); clearFormField('extra')"
            /><FieldError id="ed-sec-err" :message="formErrors.second" /></label
          ><label v-if="v.second && !(form === 'Pagar despesa' && v.external)"
            >Valor adicional em R$<input
              required
              v-model="v.extra"
              inputmode="decimal"
              :aria-invalid="Boolean(formErrors.extra)"
              :aria-describedby="formErrors.extra ? 'ed-ext-err' : undefined"
              @input="clearFormField('extra')"
            /><FieldError id="ed-ext-err" :message="formErrors.extra" /></label
        ></template>
        <label
          v-if="
            [
              'Conta',
              'Renda',
              'Transferência',
              'Compra',
              'Pagar despesa',
              'Pagar fatura',
              'Estornar',
            ].includes(form)
          "
          >Data<input
            required
            type="date"
            v-model="v.date"
            :aria-invalid="Boolean(formErrors.date)"
            :aria-describedby="formErrors.date ? 'ed-date-err' : undefined"
            @input="clearFormField('date')"
          /><FieldError id="ed-date-err" :message="formErrors.date"
        /></label>
        <template v-if="form === 'Renda'">
          <label
            >Regra de recebimento<AppSelect
              v-model="v.incomeRule"
              aria-label="Regra de recebimento"
              :options="[
                { value: 'once', label: 'Única' },
                { value: 'fixed_day', label: 'Mensal (dia fixo)' },
                { value: 'fifth_business_day', label: 'Mensal (5º dia útil)' },
              ]"
          /></label>
          <small v-if="v.date > today()">
            Como o dia {{ v.date.split("-").reverse().join("/") }} ainda não
            chegou, este valor não entra no saldo hoje. Na data prevista, o
            ALECE pede sua confirmação.
          </small>
          <small v-else-if="v.incomeRule && v.incomeRule !== 'once'">
            Registra o valor recebido hoje e deixa essa renda agendada para os
            próximos meses.
          </small>
        </template>
        <template v-if="form === 'Usuário' || form === 'Meus dados'"
          ><label
            >Nome de exibição<input
              required
              maxlength="90"
              v-model="v.display"
              :aria-invalid="Boolean(formErrors.display)"
              :aria-describedby="formErrors.display ? 'ed-disp-err' : undefined"
              @input="clearFormField('display')"
            /><FieldError id="ed-disp-err" :message="formErrors.display" /></label
          ><label
            >Nome de usuário<input
              required
              maxlength="64"
              v-model="v.login"
              :aria-invalid="Boolean(formErrors.login)"
              :aria-describedby="formErrors.login ? 'ed-login-err' : undefined"
              @input="clearFormField('login')"
            /><FieldError id="ed-login-err" :message="formErrors.login" /></label
          ><label
            >E-mail<input
              required
              type="email"
              maxlength="254"
              v-model="v.email"
              :aria-invalid="Boolean(formErrors.email)"
              :aria-describedby="formErrors.email ? 'ed-email-err' : undefined"
              @input="clearFormField('email')"
            /><FieldError id="ed-email-err" :message="formErrors.email" /></label
        ></template>
        <template v-if="form === 'Meus dados'"
          ><label
            >Senha atual<input
              type="password"
              required
              v-model="v.password"
              :aria-invalid="Boolean(formErrors.password)"
              :aria-describedby="formErrors.password ? 'ed-pass-err' : undefined"
              @input="clearFormField('password')"
            /><FieldError id="ed-pass-err" :message="formErrors.password" /></label
          ><label
            >Nova senha (opcional)<input
              type="password"
              v-model="v.newPassword"
              :aria-invalid="Boolean(formErrors.newPassword)"
              :aria-describedby="formErrors.newPassword ? 'ed-npass-err' : undefined"
              @input="clearFormField('newPassword')"
            /><FieldError id="ed-npass-err" :message="formErrors.newPassword" /></label
          ><label
            >Confirmar nova senha<input
              type="password"
              v-model="v.confirm"
              :aria-invalid="Boolean(formErrors.confirm)"
              :aria-describedby="formErrors.confirm ? 'ed-cpass-err' : undefined"
              @input="clearFormField('confirm')"
            /><FieldError id="ed-cpass-err" :message="formErrors.confirm"
          /></label>
          <p>
            Salvar encerra as sessões. Se mudar a senha, gere novos códigos.
          </p></template
        >
        <p v-if="form === 'Códigos de recuperação'">
          Os códigos anteriores serão invalidados.
        </p>
        <label v-if="['Usuário', 'Códigos de recuperação'].includes(form)"
          >Senha<input
            type="password"
            required
            v-model="v.password"
            :aria-invalid="Boolean(formErrors.password)"
            :aria-describedby="formErrors.password ? 'ed-upass-err' : undefined"
            @input="clearFormField('password')"
          /><FieldError id="ed-upass-err" :message="formErrors.password"
        /></label>
        <label v-if="form === 'Usuário'"
          ><input type="checkbox" v-model="v.admin" /> Administrador</label
        >
        <label v-if="form === 'Permissões'"
          >Acesso de {{ target.DisplayName
          }}<AppSelect
            v-model="v.access"
            :aria-label="'Acesso de ' + target.DisplayName"
            :options="[
              { value: 'none', label: 'Sem acesso' },
              { value: 'view', label: 'Somente visualização' },
              { value: 'edit', label: 'Editor' },
            ]"
          /><small
            >O editor pode criar, alterar e excluir registros.</small
          ></label
        >
        <ErrorCard v-if="error" :error="error" variant="inline" />
        <div class="bar">
          <label
            v-if="form === 'Despesa' || form === 'Lançamento'"
            class="keep-adding"
          >
            <input type="checkbox" v-model="keepAddingExpense" />
            <span>Continuar salvando</span>
          </label>
          <button
            v-if="(form === 'Editar despesa' || form === 'Editar lançamento') && data.rights.Delete"
            type="button"
            class="remove"
            :disabled="busy"
            @click="removeExpense(target)"
          >
            Excluir
          </button>
          <button
            :disabled="busy"
            type="button"
            @click="dialog?.requestClose()"
          >
            Cancelar</button
          ><button class="primary" :disabled="busy">
            <Loader2 v-if="busy" :size="15" class="spin" aria-hidden="true" />
            {{
              form === "Despesa" ||
              form === "Lançamento" ||
              form === "Editar despesa" ||
              form === "Editar lançamento"
                ? "Salvar"
                : "Confirmar"
            }}
          </button>
        </div>
      </form>
    </dialog>
    <DeleteDialog ref="deletion" />
    <dialog
      id="discard-dialog"
      aria-labelledby="discard-title"
      v-dismiss="() => null"
    >
      <form method="dialog">
        <h2 id="discard-title">Quer mesmo cancelar?</h2>
        <p>As alterações feitas neste formulário serão perdidas.</p>
        <div class="bar">
          <button value="keep" autofocus>Continuar editando</button
          ><button class="discard" value="discard">Descartar alterações</button>
        </div>
      </form>
    </dialog>
    <dialog
      v-dismiss="() => null"
      aria-labelledby="help-title"
      ref="helpDialog"
      class="help-dialog"
    >
      <HelpPanel @close="helpDialog?.close()" />
    </dialog>
    <Plan v-if="page === 0 && data.summary && data.rights.Edit" ref="planEditor"
      :data="data" :profile="profile" :month="month" editor-only @saved="change" />
    <BalancesModal
      v-if="data.summary"
      ref="balancesModal"
      :profile="profile"
      :accounts="accounts"
      :balances="data.balances?.accounts || []"
      :owner-name="user?.DisplayName || ''"
      :edit="Boolean(data.rights?.Edit)"
      :remove="Boolean(data.rights?.Delete)"
      @changed="change"
    />
    <dialog
      ref="noBalanceDialog"
      class="editor"
      aria-labelledby="no-balance-title"
    >
      <h2 id="no-balance-title">Sem forma de pagamento</h2>
      <p>
        Você não tem nenhuma forma de pagamento registrada. Vá em Visão geral →
        Saldos para registrar um saldo antes de cadastrar despesas.
      </p>
      <div class="bar">
        <button type="button" @click="noBalanceDialog?.close()">Fechar</button>
        <button
          type="button"
          class="primary"
          @click="
            noBalanceDialog?.close();
            balancesModal?.open();
          "
        >
          Ir para Saldos
        </button>
      </div>
    </dialog>
    <dialog
      ref="pendingIncomeDialog"
      class="editor"
      aria-labelledby="pending-income-title"
    >
      <form v-if="pendingIncomeItem" novalidate @submit.prevent="confirmPendingIncome">
        <h2 id="pending-income-title">Confirmar renda recebida</h2>
        <p class="context">
          {{ pendingIncomeItem.source }} ·
          {{ formatMonthLabel(pendingIncomeItem.competence) }}
        </p>
        <label :class="{ 'is-invalid': Boolean(pendingErrors.account) }"
          >Conta<AppSelect
            v-model="pendingIncomeForm.account"
            aria-label="Conta"
            :options="accounts.map((a) => ({ value: a.id, label: a.name }))"
            @update:model-value="delete pendingErrors.account"
          /><FieldError id="pend-acc-err" :message="pendingErrors.account"
        /></label>
        <label
          >Valor recebido em R$<input
            inputmode="decimal"
            required
            v-model="pendingIncomeForm.amount"
            :aria-invalid="Boolean(pendingErrors.amount)"
            :aria-describedby="pendingErrors.amount ? 'pend-amt-err' : undefined"
            @input="delete pendingErrors.amount"
          /><FieldError id="pend-amt-err" :message="pendingErrors.amount"
        /></label>
        <label
          >Data do recebimento<input
            required
            type="date"
            v-model="pendingIncomeForm.date"
            :aria-invalid="Boolean(pendingErrors.date)"
            :aria-describedby="pendingErrors.date ? 'pend-date-err' : undefined"
            @input="delete pendingErrors.date"
          /><FieldError id="pend-date-err" :message="pendingErrors.date"
        /></label>
        <ErrorCard v-if="error" :error="error" variant="inline" />
        <div class="bar">
          <button
            type="button"
            :disabled="busy"
            @click="
              pendingIncomeDialog?.close();
              if (pendingIncomeItem)
                shownPendingIncomes.add(
                  `${pendingIncomeItem.schedule_id}:${pendingIncomeItem.competence}`,
                );
            "
          >
            Depois
          </button>
          <button type="button" :disabled="busy" @click="skipPendingIncome">
            Pular este mês
          </button>
          <button type="submit" class="primary" :disabled="busy">
            <Loader2 v-if="busy" :size="15" class="spin" aria-hidden="true" />
            Confirmar recebimento
          </button>
        </div>
      </form>
    </dialog>
    <dialog
      ref="invoiceReminderDialog"
      class="editor"
      aria-labelledby="invoice-reminder-title"
    >
      <form v-if="invoiceReminder" novalidate @submit.prevent="payInvoiceReminder(false)">
        <h2 id="invoice-reminder-title">
          Você já pagou a fatura de {{ invoiceReminder.monthLabel }}?
        </h2>
        <p class="context">
          {{ invoiceReminder.cards.join(', ') }} ·
          {{ invoiceReminder.items.length }}
          {{ invoiceReminder.items.length === 1 ? 'lançamento em aberto' : 'lançamentos em aberto' }}
          · Total {{ money(invoiceReminder.totalCents.toString()) }}
        </p>
        <label v-if="accounts.length" :class="{ 'is-invalid': Boolean(invoiceErrors.account) }">
          Conta para débito
          <AppSelect
            v-model="invoiceReminderAccount"
            aria-label="Conta para débito"
            :options="accounts.map((a) => ({ value: a.id, label: a.name }))"
            @update:model-value="delete invoiceErrors.account"
          />
          <FieldError id="invrem-acc-err" :message="invoiceErrors.account" />
        </label>
        <label>
          Data do pagamento
          <input
            type="date"
            required
            v-model="invoiceReminderDate"
            :aria-invalid="Boolean(invoiceErrors.date)"
            :aria-describedby="invoiceErrors.date ? 'invrem-date-err' : undefined"
            @input="delete invoiceErrors.date"
          />
          <FieldError id="invrem-date-err" :message="invoiceErrors.date" />
        </label>
        <ErrorCard v-if="error" :error="error" variant="inline" />
        <div class="bar">
          <button
            type="button"
            :disabled="busy"
            @click="dismissInvoiceReminder"
          >
            Agora não
          </button>
          <button
            type="button"
            :disabled="busy"
            @click="payInvoiceReminder(true)"
          >
            Já paguei (fonte externa)
          </button>
          <button
            type="submit"
            class="primary"
            :disabled="busy || !accounts.length"
          >
            <Loader2 v-if="busy" :size="15" class="spin" aria-hidden="true" />
            Pagar agora
          </button>
        </div>
      </form>
    </dialog>
    <dialog
      ref="unpayDialog"
      class="editor"
      aria-labelledby="unpay-title"
    >
      <form v-if="unpayTarget" @submit.prevent="confirmUnpayExpense">
        <h2 id="unpay-title">Desmarcar pagamento?</h2>
        <p class="context">
          {{ unpayTarget.name }} · {{ unpayTarget.eventIds.length }}
          {{ unpayTarget.eventIds.length === 1 ? 'pagamento registrado' : 'pagamentos registrados' }}
          ({{ money(unpayTarget.totalCents.toString()) }})
        </p>
        <p>
          Você tem registro de que esta despesa foi paga. Tem certeza que deseja
          desmarcar e considerar que não foi paga?
        </p>
        <small class="external-pay-hint">
          Os pagamentos registrados serão estornados e eventual valor debitado
          voltará ao saldo da conta.
        </small>
        <div class="bar">
          <button
            type="button"
            :disabled="busy"
            @click="
              unpayDialog?.close();
              unpayTarget = null;
            "
          >
            Cancelar
          </button>
          <button type="submit" class="primary" :disabled="busy">
            <Loader2 v-if="busy" :size="15" class="spin" aria-hidden="true" />
            Desmarcar como paga
          </button>
        </div>
      </form>
    </dialog>
  </div>
</template>

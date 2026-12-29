import { clearNasSessionToken } from "./lib/connection";
import { AppError } from "./lib/errors";
import { normalizeBRLInput } from "./lib/validation";

export const today = () => new Date().toLocaleDateString("sv-SE");
export function cents(input: string) {
  const value = normalizeBRLInput(input);
  if (!/^-?\d+(\.\d{1,2})?$/.test(value))
    throw Error("Use um valor em reais, como 1250,50.");
  const [units, part = ""] = value.split(".");
  return BigInt(units + part.padEnd(2, "0")).toString();
}
export function project(known: string, direct: string, invoices: string) {
  return BigInt(known) - BigInt(direct) - BigInt(invoices);
}
export function money(value?: string | null) {
  if (value == null) return "Não informado";
  const n = BigInt(value),
    abs = n < 0n ? -n : n;
  return (
    (n < 0n ? "−" : "") +
    "R$ " +
    (abs / 100n).toLocaleString("pt-BR") +
    "," +
    String(abs % 100n).padStart(2, "0")
  );
}
export function signedMoney(value?: string | null) {
  if (value == null) return "Não informado";
  const n = BigInt(value),
    abs = n < 0n ? -n : n;
  const sign = n > 0n ? "+" : n < 0n ? "−" : "";
  return (
    sign +
    "R$ " +
    (abs / 100n).toLocaleString("pt-BR") +
    "," +
    String(abs % 100n).padStart(2, "0")
  );
}

const AUTH_EXEMPT_ACTIONS = new Set([
  "login",
  "recover",
  "self",
  "selfPassword",
  "codes",
  "mailConfigure",
]);

export async function apiFetch(
  input: RequestInfo | URL,
  init?: RequestInit,
  options?: { allowUnauthorized?: boolean },
): Promise<Response> {
  const endpoint =
    typeof input === "string"
      ? input
      : input instanceof URL
        ? input.pathname
        : input.url;
  let res: Response;
  try {
    res = await fetch(input, init);
  } catch (err) {
    if ((err as Error)?.name === "AbortError") throw err;
    throw new AppError(
      "Não foi possível conectar ao servidor. Verifique a rede e tente novamente.",
      {
        endpoint,
        rawMessage: err instanceof Error ? err.message : String(err),
        isNetwork: true,
      },
    );
  }
  if (res.status === 401 && !options?.allowUnauthorized) {
    clearNasSessionToken();
    window.location.reload();
    throw new AppError("Sua sessão expirou. Entre novamente.", {
      status: 401,
      endpoint,
      rawMessage: "HTTP 401 Unauthorized",
    });
  }
  return res;
}

export async function api(
  action: string,
  data: object = {},
  signal?: AbortSignal,
) {
  const endpoint = "/api/" + action;
  const res = await apiFetch(
    endpoint,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
      signal,
    },
    { allowUnauthorized: AUTH_EXEMPT_ACTIONS.has(action) },
  );
  if (!res.ok) {
    const rawText = (await res.text().catch(() => "")).trim();
    throw new AppError(rawText || `Falha na operação (HTTP ${res.status}).`, {
      status: res.status,
      endpoint,
      rawMessage: rawText || `HTTP ${res.status}`,
    });
  }
  try {
    return await res.json();
  } catch (err) {
    throw new AppError("O servidor retornou uma resposta inesperada.", {
      status: res.status,
      endpoint,
      rawMessage: err instanceof Error ? err.message : "Invalid JSON response",
    });
  }
}

export async function copyText(text: string): Promise<boolean> {
  if (!text) return false;
  try {
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall through to legacy execCommand fallback (e.g. HTTP LAN without Secure Context).
  }
  if (typeof document === "undefined") return false;
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.top = "-9999px";
    ta.style.left = "-9999px";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

// Também funciona na rede local quando o navegador não expõe randomUUID.
export function requestId() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 15) | 64;
  bytes[8] = (bytes[8] & 63) | 128;
  return Array.from(bytes, (b, i) =>
    ([4, 6, 8, 10].includes(i) ? "-" : "") + b.toString(16).padStart(2, "0"),
  ).join("");
}

// Retorna a data (YYYY-MM-DD) do 5º dia útil (seg–sex) da competência YYYY-MM.
export function fifthBusinessDay(yearMonth: string): string {
  const mMatch = /^(\d{4})-(\d{2})$/.exec(String(yearMonth || "").trim());
  if (!mMatch) return "";
  const y = Number(mMatch[1]);
  const m = Number(mMatch[2]);
  if (m < 1 || m > 12) return "";
  let count = 0;
  for (let d = 1; d <= 31; d++) {
    const dt = new Date(y, m - 1, d);
    if (dt.getMonth() !== m - 1) break;
    const dow = dt.getDay();
    if (dow >= 1 && dow <= 5) {
      count++;
      if (count === 5) {
        return `${y}-${String(m).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
      }
    }
  }
  return "";
}

// Retorna a competência anterior (YYYY-MM) de YYYY-MM.
export function prevYearMonth(yearMonth: string): string {
  const mMatch = /^(\d{4})-(\d{2})$/.exec(String(yearMonth || "").trim());
  if (!mMatch) return "";
  const y = Number(mMatch[1]);
  const m = Number(mMatch[2]);
  if (m < 1 || m > 12) return "";
  const dt = new Date(y, m - 2, 1);
  return `${dt.getFullYear()}-${String(dt.getMonth() + 1).padStart(2, "0")}`;
}

export type ExpenseTrendRow = {
  Month: string;
  Name?: string;
  Category: string;
  Frequency?: string;
  Amount: string;
};

export type ActiveMonthExpenseGroup = {
  category: string;
  spentCents: bigint;
  plannedCents: bigint;
};

function normTrendExpenseName(name: string): string {
  return String(name || "")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/\s+/g, " ")
    .trim();
}

// Consolida a série mensal de despesas evitando dupla contagem entre previsão recorrente
// e lançamentos efetivos no mesmo mês: usa o gasto atual quando houver registro (> 0)
// e recorre ao previsto apenas quando ainda não há gasto atual registrado.
export function coalesceExpenseTrend(
  rawTrend: ExpenseTrendRow[],
  activeMonth: string,
  activeGroups?: ActiveMonthExpenseGroup[],
): Array<{ Month: string; Category: string; Amount: string }> {
  const byMonth = new Map<string, Array<{ Month: string; Category: string; Amount: string }>>();
  const otherBuckets = new Map<
    string,
    { month: string; category: string; planned: bigint; actual: bigint }
  >();

  for (const row of rawTrend || []) {
    const m = String(row.Month || "").trim();
    if (!m) continue;
    if (activeGroups && m === activeMonth) continue;
    const cat = String(row.Category || "");
    const amt = BigInt(row.Amount || "0");
    if (amt <= 0n) continue;
    const isUnexpected = cat === "Unexpected";
    const isRecurring =
      Boolean(row.Frequency) &&
      row.Frequency !== "Única" &&
      !isUnexpected;
    const bKey = isUnexpected
      ? `${m}::__unexpected__::${cat}`
      : `${m}::${normTrendExpenseName(row.Name || "")}::${cat}`;
    let bucket = otherBuckets.get(bKey);
    if (!bucket) {
      bucket = { month: m, category: cat, planned: 0n, actual: 0n };
      otherBuckets.set(bKey, bucket);
    }
    if (isRecurring) bucket.planned += amt;
    else bucket.actual += amt;
  }

  for (const b of otherBuckets.values()) {
    const effective = b.actual > 0n ? b.actual : b.planned;
    if (effective <= 0n) continue;
    const list = byMonth.get(b.month) || [];
    list.push({ Month: b.month, Category: b.category, Amount: effective.toString() });
    byMonth.set(b.month, list);
  }

  if (activeGroups && activeMonth) {
    const activeItems: Array<{ Month: string; Category: string; Amount: string }> = [];
    for (const g of activeGroups) {
      const effective = g.spentCents > 0n ? g.spentCents : g.plannedCents;
      if (effective <= 0n) continue;
      activeItems.push({
        Month: activeMonth,
        Category: g.category || "",
        Amount: effective.toString(),
      });
    }
    if (activeItems.length) {
      byMonth.set(activeMonth, activeItems);
    }
  }

  const out: Array<{ Month: string; Category: string; Amount: string }> = [];
  for (const m of [...byMonth.keys()].sort()) {
    out.push(...(byMonth.get(m) || []));
  }
  return out;
}

export type ExpenseTargetOption = {
  value: string;
  label: string;
  category: string;
};

// Monta a lista de despesas válidas para dropdowns de lançamento a partir
// exclusivamente das despesas ativas na competência atual (nunca puxa
// despesas excluídas ou renomeadas de meses anteriores via histórico).
export function buildExpenseTargetOptions(
  activeGroups: Array<{ key?: string; name: string; category?: string }>,
  unexpectedGroupKey = "__unexpected_group__",
): ExpenseTargetOption[] {
  const seen = new Set<string>();
  const opts: ExpenseTargetOption[] = [];
  for (const g of activeGroups || []) {
    if (g.key === unexpectedGroupKey || g.category === "Unexpected") continue;
    const label = String(g.name || "").trim();
    const key = normTrendExpenseName(label);
    if (!key || seen.has(key)) continue;
    seen.add(key);
    opts.push({ value: label, label, category: g.category || "Essential" });
  }
  opts.push({ value: "__unexpected__", label: "Imprevisíveis", category: "Unexpected" });
  return opts;
}

export type ExpenseStatus = "paid" | "pending" | "overdue";

export type ComputeExpenseStatusInput = {
  allPaid: boolean;
  plannedCents: bigint;
  spentCents: bigint;
  frequency: string;
  compMonth: string;
  todayStr: string;
  hasSettledPayment?: boolean;
  hasUnpaidInvoice?: boolean;
  hasUnpaidManualOneOff?: boolean;
};

// Calcula a situação consolidada de uma despesa ou lançamento:
// - Qualquer item de fatura em aberto mantém Para pagar (ou Atrasado após o 5º dia útil do mês seguinte).
// - Qualquer lançamento manual em aberto impede a marcação como Pago, mesmo que Gasto atual >= Previsto.
export function computeExpenseStatus(
  input: ComputeExpenseStatusInput,
): { status: ExpenseStatus; statusLabel: string } {
  const {
    allPaid,
    plannedCents,
    spentCents,
    frequency,
    compMonth,
    todayStr,
    hasSettledPayment = false,
    hasUnpaidInvoice = false,
    hasUnpaidManualOneOff = false,
  } = input;

  if (hasUnpaidInvoice) {
    const curMonth = todayStr.slice(0, 7);
    if (/^\d{4}-\d{2}$/.test(compMonth) && compMonth < curMonth) {
      const fifth = fifthBusinessDay(curMonth);
      if (compMonth < prevYearMonth(curMonth) || (fifth && todayStr >= fifth)) {
        return { status: "overdue", statusLabel: "Atrasado" };
      }
    }
    return { status: "pending", statusLabel: "Para pagar" };
  }

  if (
    !hasUnpaidManualOneOff &&
    (allPaid ||
      (plannedCents > 0n && spentCents >= plannedCents) ||
      hasSettledPayment)
  ) {
    return { status: "paid", statusLabel: "Pago" };
  }

  const dayMatch = /^(\d{1,2})\s*\/\s*m[eê]s$/i.exec(String(frequency || "").trim());
  if (dayMatch && /^\d{4}-\d{2}$/.test(compMonth)) {
    const [y, m] = compMonth.split("-").map(Number);
    const lastDay = new Date(y, m, 0).getDate();
    const dueDay = Math.min(Math.max(1, Number(dayMatch[1])), lastDay);
    const dueDate = `${compMonth}-${String(dueDay).padStart(2, "0")}`;
    if (todayStr > dueDate) {
      return { status: "overdue", statusLabel: "Atrasado" };
    }
    return { status: "pending", statusLabel: "Para pagar" };
  }

  if (/^\d{4}-\d{2}$/.test(compMonth) && compMonth < todayStr.slice(0, 7)) {
    return { status: "overdue", statusLabel: "Atrasado" };
  }

  return { status: "pending", statusLabel: "Para pagar" };
}

// Calcula o desembolso efetivo do bolso (descontando parcelas cobertas por Ajuda de custo).
export function computeExpenseOutOfPocketCents(
  settledCents: bigint,
  payments: Array<{ account?: string; description?: string; amount_cents?: string }>,
): bigint {
  if (settledCents <= 0n) return 0n;
  let costOffsetSettled = 0n;
  for (const p of payments || []) {
    const pAcc = normTrendExpenseName(String(p.account || ""));
    const pDesc = String(p.description || "").trim();
    if (pAcc === "ajuda de custo" || /^coberto por ajuda de custo\b/i.test(pDesc)) {
      const amt = BigInt(p.amount_cents || "0");
      if (amt > 0n) costOffsetSettled += amt;
    }
  }
  return settledCents > costOffsetSettled ? settledCents - costOffsetSettled : 0n;
}

// Valor em aberto exibido em "Este mês" para uma despesa recorrente/agrupada.
export function computeGroupRemainingCents(input: {
  isPaid: boolean;
  unpaidActualCents: bigint;
  unpaidForecastCents: bigint;
  plannedCents: bigint;
}): bigint {
  if (input.isPaid) return 0n;
  if (input.unpaidActualCents > 0n) return input.unpaidActualCents;
  if (input.unpaidForecastCents > 0n) return input.unpaidForecastCents;
  return input.plannedCents;
}

// Invariante do rodapé "Saldo restante" em "Este mês":
// Saldo restante = [soma de todos os saldos] - [soma dos itens não pagos da lista].
export function computeRemainingBalanceAfterMonth(
  totalBalanceCents: bigint | null,
  rows: Array<{ isPaid: boolean; remainingCents: bigint }>,
): { unpaidTotalCents: bigint; remainingBalanceCents: bigint | null } {
  const unpaidTotalCents = (rows || []).reduce(
    (sum, row) => sum + (row.isPaid ? 0n : row.remainingCents),
    0n,
  );
  return {
    unpaidTotalCents,
    remainingBalanceCents:
      totalBalanceCents === null ? null : totalBalanceCents - unpaidTotalCents,
  };
}

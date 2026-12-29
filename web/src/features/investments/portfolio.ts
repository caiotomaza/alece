import { money } from "../../finance";
export const labels: Record<string, string> = {
  Assets: "Aquisição patrimonial",
  Consumption: "Consumo planejado",
  Development: "Desenvolvimento pessoal e profissional",
  Reserve: "Reserva de emergência",
};
export const goalLabels: Record<string, string> = {
  Assets: "Aquisição patrimonial",
  Consumption: "Consumo planejado",
  Development: "Desenvolvimento pessoal e profissional",
};
export type Entry = {
  ID: string;
  Kind: string;
  Name: string;
  Institution: string;
  Category: string;
  Amount: string;
  Date: string;
  Priority: number;
  Completed?: boolean;
  Focused?: boolean;
};
type Holding = {
  key: string;
  name: string;
  institution: string;
  category: string;
  applied: bigint;
  amount: bigint;
  history: Entry[];
  quoted: boolean;
};
const normalize = (s: string) =>
  s
    .trim()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/\s+/g, " ")
    .toLocaleLowerCase("pt-BR");
const hasDiacritics = (s: string) => /[\u0300-\u036f]/.test(s.normalize("NFD"));
const normInstitution = (s: string) =>
  normalize(s).replace(/\bbanco\b/g, "").replace(/\s+/g, " ").trim();
const cleanInstitution = (s: string) => {
  const trimmed = s.trim();
  if (!trimmed) return "";
  if (normInstitution(trimmed) === "inter") return "Inter";
  return trimmed;
};
// Base mensal da Reserva emergencial:
// soma todas as despesas previsíveis do mês selecionado (Essenciais, Estratégicas e Discricionárias)
// + média mensal das despesas Imprevisíveis considerando apenas os meses que possuem registros imprevisíveis.
export function reserveBase(
  month: string,
  _plan: { Revision: number; Essential: string } | null | undefined,
  expenses: { Month: string; Category: string; Amount: string }[],
) {
  let predictable = 0n;
  const unexpectedByMonth = new Map<string, bigint>();
  for (const item of expenses) {
    const amount = BigInt(item.Amount || "0");
    if (item.Category === "Unexpected") {
      if (amount > 0n && item.Month) {
        unexpectedByMonth.set(
          item.Month,
          (unexpectedByMonth.get(item.Month) ?? 0n) + amount,
        );
      }
      continue;
    }
    if (item.Month === month) {
      predictable += amount;
    }
  }
  let avgUnexpected = 0n;
  if (unexpectedByMonth.size > 0) {
    let totalUnexpected = 0n;
    for (const v of unexpectedByMonth.values()) {
      totalUnexpected += v;
    }
    const monthsWithUnexpected = BigInt(unexpectedByMonth.size);
    avgUnexpected =
      (totalUnexpected + monthsWithUnexpected / 2n) / monthsWithUnexpected;
  }
  return (predictable + avgUnexpected).toString();
}

export function portfolio(
  entries: Entry[],
  month: string,
  now: string,
  months: number,
  essential: string,
) {
  const events = entries
    .filter((e) => e.Kind !== "goal" && e.Date <= now)
    .sort((a, b) => a.Date.localeCompare(b.Date));
  const selected = new Map<string, Holding>();
  const positions = new Map<string, Holding>();
  const trend: { Month: string; Category: string; Amount: string }[] = [];
  const totals: Record<string, bigint> = {};
  let cursor = 0;
  const year = month.slice(0, 4);
  for (let n = 1; n <= 12; n++) {
    const m = year + "-" + String(n).padStart(2, "0");
    if (m > now.slice(0, 7)) break;
    while (cursor < events.length && events[cursor].Date.slice(0, 7) <= m) {
      const e = events[cursor++];
      const instClean = cleanInstitution(e.Institution);
      const key = JSON.stringify([
        normalize(e.Name),
        normInstitution(instClean),
        e.Category,
      ]);
      const item = positions.get(key) ?? {
        key,
        name: e.Name.trim(),
        institution: instClean,
        category: e.Category,
        applied: 0n,
        amount: 0n,
        history: [] as Entry[],
        quoted: false,
      };
      if (!hasDiacritics(item.name) && hasDiacritics(e.Name)) {
        item.name = e.Name.trim();
      }
      if (!hasDiacritics(item.institution) && hasDiacritics(instClean)) {
        item.institution = instClean;
      }
      if (e.Kind === "net") {
        item.amount = BigInt(e.Amount);
        item.quoted = true;
      } else if (e.Kind === "withdraw") {
        item.applied -= BigInt(e.Amount);
        item.amount -= BigInt(e.Amount);
      } else {
        item.applied += BigInt(e.Amount);
        item.amount += BigInt(e.Amount);
      }
      item.history.push(e);
      positions.set(key, item);
    }
    for (const h of positions.values())
      trend.push({ Month: m, Category: h.category, Amount: String(h.amount) });
    if (m === month)
      for (const [key, h] of positions)
        selected.set(key, { ...h, history: [...h.history] });
  }
  for (const h of selected.values()) {
    const k = h.category;
    totals[k] = (totals[k] ?? 0n) + h.amount;
  }
  const reserve: Entry = {
    ID: "reserve",
    Kind: "reserve",
    Name: "Reserva emergencial",
    Category: "Reserve",
    Priority: 1,
    Amount: String(BigInt(essential || 0) * BigInt(months)),
    Institution: "",
    Date: "",
  };
  const rawGoals = entries.filter((e) => e.Kind === "goal");
  const registrationIndex = new Map<string, number>();
  rawGoals.forEach((g, idx) => registrationIndex.set(g.ID, idx));

  // Define o foco ativo de cada categoria (exceto Reserva emergencial):
  // 1) objetivo não concluído marcado manualmente como Focused;
  // 2) caso contrário, o primeiro cadastrado com maior prioridade (menor número).
  const focusedByCategory = new Map<string, string>();
  const goalsByCategory = new Map<string, Entry[]>();
  for (const g of rawGoals) {
    if (g.Completed) continue;
    const list = goalsByCategory.get(g.Category) ?? [];
    list.push(g);
    goalsByCategory.set(g.Category, list);
  }
  for (const [cat, list] of goalsByCategory) {
    const explicit = list.find((g) => Boolean(g.Focused));
    if (explicit) {
      focusedByCategory.set(cat, explicit.ID);
      continue;
    }
    const auto = [...list].sort((a, b) => {
      if (a.Priority !== b.Priority) return a.Priority - b.Priority;
      return (registrationIndex.get(a.ID) ?? 0) - (registrationIndex.get(b.ID) ?? 0);
    })[0];
    if (auto) focusedByCategory.set(cat, auto.ID);
  }

  // Aloca o saldo acumulado de cada categoria priorizando primeiro o objetivo em foco,
  // depois os demais ativos por prioridade e ordem de cadastro.
  const allocated = new Map<string, bigint>();
  const reserveTarget = BigInt(reserve.Amount);
  const reserveAvail = totals["Reserve"] ?? 0n;
  allocated.set(
    reserve.ID,
    reserveAvail > reserveTarget ? reserveTarget : reserveAvail,
  );
  for (const [cat, list] of goalsByCategory) {
    const focusedId = focusedByCategory.get(cat);
    const ordered = [...list].sort((a, b) => {
      const af = a.ID === focusedId ? 0 : 1;
      const bf = b.ID === focusedId ? 0 : 1;
      if (af !== bf) return af - bf;
      if (a.Priority !== b.Priority) return a.Priority - b.Priority;
      return (registrationIndex.get(a.ID) ?? 0) - (registrationIndex.get(b.ID) ?? 0);
    });
    let remaining = totals[cat] ?? 0n;
    for (const g of ordered) {
      const target = BigInt(g.Amount);
      const covered = remaining > target ? target : remaining > 0n ? remaining : 0n;
      allocated.set(g.ID, covered);
      remaining = remaining > covered ? remaining - covered : 0n;
    }
  }

  const goals = [
    reserve,
    ...[...rawGoals].sort((a, b) => {
      if (a.Priority !== b.Priority) return a.Priority - b.Priority;
      return (registrationIndex.get(a.ID) ?? 0) - (registrationIndex.get(b.ID) ?? 0);
    }),
  ].map((e) => {
    const target = BigInt(e.Amount);
    const covered = e.Completed ? target : (allocated.get(e.ID) ?? 0n);
    const ready = target > 0n && covered === target;
    const focused =
      e.Kind !== "reserve" &&
      !e.Completed &&
      focusedByCategory.get(e.Category) === e.ID;
    const done = e.Kind !== "reserve" && (Boolean(e.Completed) || ready);
    const status = e.Completed
      ? "Concluído"
      : !target
        ? "Cadastre despesas para calcular a reserva"
        : ready
          ? "Meta atingida"
          : focused
            ? "Foco neste momento"
            : "";
    return {
      ...e,
      focused,
      ready,
      done,
      status,
      target: String(target),
      available: String(covered),
      percent: e.Completed ? 100 : target ? Number((covered * 100n) / target) : 0,
      progress: target
        ? money(String(covered)) + " de " + money(String(target))
        : "",
    };
  });
  return {
    goals,
    rawGoals,
    trend,
    holdings: [...selected.values()]
      .map((h) => ({
        ...h,
        history: [...h.history].sort((a, b) => b.Date.localeCompare(a.Date)),
      }))
      .sort((a, b) =>
        (b.history[0]?.Date || "").localeCompare(a.history[0]?.Date || ""),
      ),
  };
}

export interface NamedAccount {
  id?: string;
  name?: string;
}

export interface ExpenseSample {
  Category?: string;
  Account?: string;
  Frequency?: string;
  funding_id?: string;
  CreatedAt?: string;
  Date?: string;
}

export interface IncomeScheduleSample {
  account_id?: string;
  rule?: string;
}

export interface InvestmentHoldingSample {
  institution?: string;
  category?: string;
  history?: Array<{
    Institution?: string;
    Category?: string;
    Kind?: string;
    Date?: string;
  }>;
}

export interface GoalSample {
  Kind?: string;
  Category?: string;
  Priority?: number;
}

// mostFrequent returns the most frequent non-empty value.
// Expects values ordered oldest -> newest so ties favor the most recently registered item.
export function mostFrequent<T extends string>(
  values: Array<T | null | undefined>,
  fallback: T,
): T {
  const counts = new Map<T, number>();
  let best = fallback;
  let bestCount = 0;
  for (const raw of values) {
    if (!raw) continue;
    const next = (counts.get(raw) || 0) + 1;
    counts.set(raw, next);
    if (next >= bestCount) {
      best = raw;
      bestCount = next;
    }
  }
  return best;
}

export function smartExpenseDefaults(
  samples: ExpenseSample[],
  accounts: NamedAccount[],
): { category: string; account: string; dueDay: string } {
  // Sort oldest -> newest by CreatedAt (fallback Date) so ties always favor the most recently registered expense.
  const ordered = [...samples].sort((a, b) => {
    const ka = a.CreatedAt || a.Date || "";
    const kb = b.CreatedAt || b.Date || "";
    return ka.localeCompare(kb);
  });
  const validCategories = new Set([
    "Essential",
    "Strategic",
    "Optional",
  ]);
  const category = mostFrequent(
    ordered
      .map((s) => s.Category)
      .filter((c): c is string => Boolean(c && validCategories.has(c))),
    "Essential",
  );

  const validAccounts = accounts.filter(
    (a): a is { id: string; name?: string } => Boolean(a.id),
  );
  const accountById = new Set(validAccounts.map((a) => a.id));
  const accountByName = new Map(
    validAccounts.map((a) => [String(a.name || "").trim().toLowerCase(), a.id]),
  );
  const accountIds: string[] = [];
  for (const s of ordered) {
    if (s.funding_id && accountById.has(s.funding_id)) {
      accountIds.push(s.funding_id);
      continue;
    }
    const nameKey = String(s.Account || "")
      .trim()
      .toLowerCase();
    if (nameKey && accountByName.has(nameKey)) {
      accountIds.push(accountByName.get(nameKey)!);
    }
  }
  const account = mostFrequent(accountIds, validAccounts[0]?.id || "");

  const dueDays: string[] = [];
  for (const s of ordered) {
    const match = /^(\d{1,2})\/mês$/i.exec(String(s.Frequency || "").trim());
    if (match) {
      const dayNum = Number(match[1]);
      if (dayNum >= 1 && dayNum <= 31) {
        dueDays.push(String(dayNum));
      }
    }
  }
  const dueDay =
    category === "Unexpected" ? "" : mostFrequent(dueDays, "");

  return { category, account, dueDay };
}

export function smartIncomeDefaults(
  schedules: IncomeScheduleSample[],
  accounts: NamedAccount[],
): { account: string; incomeRule: string } {
  const validAccounts = accounts.filter(
    (a): a is { id: string; name?: string } => Boolean(a.id),
  );
  const accountById = new Set(validAccounts.map((a) => a.id));
  const account = mostFrequent(
    schedules
      .map((s) => s.account_id)
      .filter((id): id is string => Boolean(id && accountById.has(id))),
    validAccounts[0]?.id || "",
  );

  const validRules = new Set(["once", "fixed_day", "fifth_business_day"]);
  const incomeRule = mostFrequent(
    schedules
      .map((s) => s.rule)
      .filter((r): r is string => Boolean(r && validRules.has(r))),
    "once",
  );

  return { account, incomeRule };
}

export function smartInvestmentDefaults(
  holdings: InvestmentHoldingSample[],
  goals: GoalSample[],
): {
  depositInstitution: string;
  depositCategory: string;
  goalCategory: string;
  goalPriority: number;
} {
  type DepositRow = { institution: string; category: string; date: string };
  const depositRows: DepositRow[] = [];
  for (const h of holdings) {
    if (h.history && h.history.length) {
      for (const e of h.history) {
        if (e.Kind === "deposit") {
          depositRows.push({
            institution: e.Institution?.trim() || "",
            category: e.Category || "",
            date: e.Date || "",
          });
        }
      }
    } else {
      depositRows.push({
        institution: h.institution?.trim() || "",
        category: h.category || "",
        date: "",
      });
    }
  }
  // Order oldest -> newest so ties favor the most recently registered deposit.
  depositRows.sort((a, b) => a.date.localeCompare(b.date));
  const institutions = depositRows.map((d) => d.institution);
  const depositCategories = depositRows.map((d) => d.category);

  const customGoals = goals.filter((g) => g.Kind !== "reserve");
  const goalCategories = customGoals
    .map((g) => g.Category)
    .filter((c): c is string => Boolean(c && c !== "Reserve"));

  const validPriorities = customGoals
    .map((g) => Number(g.Priority))
    .filter((p) => p === 1 || p === 2 || p === 3)
    .map(String);

  const bestPriority = Number(mostFrequent(validPriorities, "1"));

  return {
    depositInstitution: mostFrequent(institutions, ""),
    depositCategory: mostFrequent(depositCategories, "Assets"),
    goalCategory: mostFrequent(goalCategories, "Assets"),
    goalPriority:
      bestPriority === 1 || bestPriority === 2 || bestPriority === 3
        ? bestPriority
        : 1,
  };
}

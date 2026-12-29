import { describe, expect, it } from "vitest";
import {
  mostFrequent,
  smartExpenseDefaults,
  smartIncomeDefaults,
  smartInvestmentDefaults,
} from "./smartDefaults";

describe("smartDefaults", () => {
  it("picks the most frequent value and breaks ties by most recent", () => {
    expect(mostFrequent(["Essential", "Optional", "Essential"], "Strategic")).toBe(
      "Essential",
    );
    expect(mostFrequent(["2", "3", "2", "3"], "1")).toBe("3");
    expect(mostFrequent(["3", "2", "3", "2"], "1")).toBe("2");
    expect(mostFrequent([], "Strategic")).toBe("Strategic");
  });

  it("infers expense category, payment account, and recurring due day breaking ties by most recent CreatedAt", () => {
    const accounts = [
      { id: "acc-1", name: "Nubank" },
      { id: "acc-2", name: "Itaú" },
    ];
    // Simulate SQLite Trend order (newest first) with a tie between 7/mês (2x) and 30/mês (2x),
    // where 30/mês was registered most recently.
    const samples = [
      { Category: "Essential", Account: "Itaú", Frequency: "30/mês", CreatedAt: "2026-12-26T10:05:00Z" },
      { Category: "Essential", Account: "Itaú", Frequency: "15/mês", CreatedAt: "2026-12-26T10:04:00Z" },
      { Category: "Essential", Account: "Itaú", Frequency: "7/mês", CreatedAt: "2026-12-26T10:03:00Z" },
      { Category: "Strategic", Account: "Itaú", Frequency: "30/mês", CreatedAt: "2026-12-26T10:02:00Z" },
      { Category: "Essential", Account: "Itaú", Frequency: "7/mês", CreatedAt: "2026-12-26T10:01:00Z" },
      { Category: "Unexpected", Account: "Nubank", Frequency: "Única", CreatedAt: "2026-12-26T10:00:00Z" },
    ];
    expect(smartExpenseDefaults(samples, accounts)).toEqual({
      category: "Essential",
      account: "acc-2",
      dueDay: "30",
    });
  });

  it("ignores Unexpected when picking default predictable expense category", () => {
    const accounts = [{ id: "acc-1", name: "Itaú" }];
    const samples = [
      { Category: "Unexpected", Account: "Itaú", Frequency: "Única" },
      { Category: "Unexpected", Account: "Itaú", Frequency: "Única" },
      { Category: "Essential", Account: "Itaú", Frequency: "10/mês" },
    ];
    expect(smartExpenseDefaults(samples, accounts)).toEqual({
      category: "Essential",
      account: "acc-1",
      dueDay: "10",
    });
  });

  it("infers income account and schedule rule", () => {
    const accounts = [
      { id: "acc-1", name: "Carteira" },
      { id: "acc-2", name: "Itaú" },
    ];
    const schedules = [
      { account_id: "acc-2", rule: "fifth_business_day" },
      { account_id: "acc-2", rule: "fifth_business_day" },
      { account_id: "acc-1", rule: "fixed_day" },
    ];
    expect(smartIncomeDefaults(schedules, accounts)).toEqual({
      account: "acc-2",
      incomeRule: "fifth_business_day",
    });
  });

  it("infers investment institution, category, and valid priority (1-3) breaking ties by most recent", () => {
    const holdings = [
      {
        institution: "Itaú",
        category: "Reserve",
        history: [
          { Kind: "deposit", Institution: "Itaú", Category: "Reserve", Date: "2026-12-01" },
          { Kind: "deposit", Institution: "Itaú", Category: "Reserve", Date: "2026-12-10" },
        ],
      },
      {
        institution: "XP",
        category: "Assets",
        history: [{ Kind: "deposit", Institution: "XP", Category: "Assets", Date: "2026-12-05" }],
      },
    ];
    const goals = [
      { Kind: "reserve", Category: "Reserve", Priority: 1 },
      { Kind: "goal", Category: "Consumption", Priority: 2 },
      { Kind: "goal", Category: "Consumption", Priority: 3 },
      { Kind: "goal", Category: "Consumption", Priority: 2 },
      { Kind: "goal", Category: "Consumption", Priority: 3 },
    ];
    expect(smartInvestmentDefaults(holdings, goals)).toEqual({
      depositInstitution: "Itaú",
      depositCategory: "Reserve",
      goalCategory: "Consumption",
      goalPriority: 3,
    });
  });

  it("never produces out-of-range priority even when all goals are priority 3", () => {
    const goals = [
      { Kind: "goal", Category: "Assets", Priority: 3 },
      { Kind: "goal", Category: "Assets", Priority: 3 },
    ];
    expect(smartInvestmentDefaults([], goals).goalPriority).toBe(3);
  });
});

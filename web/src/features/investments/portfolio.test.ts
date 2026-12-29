import { expect, test } from "vitest";
import { portfolio, reserveBase, type Entry } from "./portfolio";
const deposit: Entry = {
  Name: "CDB",
  Institution: "Banco A",
  Date: "2025-12-12",
  Category: "Assets",
  Amount: "100000",
  Kind: "deposit",
  Priority: 1,
  ID: "a",
};
const goal: Entry = { ...deposit, Kind: "goal", Amount: "150000" };
const book = (events: Entry[], month = "2026-02") =>
  portfolio(events, month, "2026-02-03", 9, "20000");
test("agrupa investimentos de mesmo nome e mesma instituição ignorando acentos e separa instituições diferentes", () => {
  const events = [
    deposit,
    { ...deposit, ID: "b", Institution: "Banco B" },
    { ...deposit, ID: "c", Name: " cdb ", Date: "2026-02-01" },
    { ...deposit, ID: "p1", Name: "Poupança", Institution: "Caixa", Category: "Reserve", Amount: "50000" },
    { ...deposit, ID: "p2", Name: "Poupanca", Institution: "Caixa", Category: "Reserve", Amount: "25000", Date: "2026-02-01" },
    { ...deposit, ID: "p3", Name: "Poupança", Institution: "Inter", Category: "Reserve", Amount: "15000", Date: "2026-02-01" },
  ];
  const res = book(events);
  const cdbA = res.holdings.find((h) => h.name === "CDB" && h.institution === "Banco A")!;
  const cdbB = res.holdings.find((h) => h.name === "CDB" && h.institution === "Banco B")!;
  const poupCaixa = res.holdings.find((h) => h.name === "Poupança" && h.institution === "Caixa")!;
  const poupInter = res.holdings.find((h) => h.name === "Poupança" && h.institution === "Inter")!;
  expect(cdbA.amount).toBe(200000n);
  expect(cdbB.amount).toBe(100000n);
  expect(poupCaixa.amount).toBe(75000n);
  expect(poupInter.amount).toBe(15000n);
  expect(book(events, "2026-01").holdings.find((h) => h.name === "CDB" && h.institution === "Banco A")!.amount).toBe(100000n);
  expect(res.goals[0].Amount).toBe("180000");
});
test("saldo informado substitui a posição, sem duplicar aportes", () => {
  expect(
    book([
      deposit,
      { ...deposit, Date: "2026-01-01", Kind: "net", Amount: "105000" },
      { ...deposit, Date: "2026-02-01" },
    ]).holdings[0].amount,
  ).toBe(205000n);
});
test("define foco automático por prioridade/ordem de cadastro e permite transferir foco manualmente", () => {
  const goal1: Entry = { ...goal, ID: "g1", Name: "Objetivo A", Priority: 1, Amount: "150000" };
  const goal2: Entry = { ...goal, ID: "g2", Name: "Objetivo B", Priority: 1, Amount: "150000" };
  const goal3: Entry = { ...goal, ID: "g3", Name: "Objetivo C", Priority: 3, Amount: "150000" };

  // Sem foco manual: o primeiro cadastrado da prioridade 1 assume o foco e recebe o saldo primeiro.
  const autoGoals = book([deposit, goal3, goal1, goal2]).goals;
  expect(autoGoals[0].focused).toBe(false); // Reserva emergencial nunca entra em foco
  expect(autoGoals[0].status).toBe("");
  expect(autoGoals[1].ID).toBe("g1");
  expect(autoGoals[1].focused).toBe(true);
  expect(autoGoals[1].status).toBe("Foco neste momento");
  expect(autoGoals[1].available).toBe("100000");
  expect(autoGoals[2].ID).toBe("g2");
  expect(autoGoals[2].focused).toBe(false);
  expect(autoGoals[2].status).toBe("");
  expect(autoGoals[2].available).toBe("0");

  // Com foco manual em Objetivo C (prioridade 3): todo o saldo disponível da categoria vai para ele primeiro.
  const manualGoals = book([
    deposit,
    { ...goal3, Focused: true },
    goal1,
    goal2,
  ]).goals;
  const g1 = manualGoals.find((g) => g.ID === "g1")!;
  const g3 = manualGoals.find((g) => g.ID === "g3")!;
  expect(g3.focused).toBe(true);
  expect(g3.status).toBe("Foco neste momento");
  expect(g3.available).toBe("100000");
  expect(g1.focused).toBe(false);
  expect(g1.available).toBe("0");
  expect(g1.status).toBe("");

  // Sem mensagem de histórico insuficiente mesmo sem aportes.
  expect(book([goal1]).goals[1].status).toBe("Foco neste momento");
  expect(book([goal1, goal2]).goals[2].status).toBe("");
});

test("calcula reserva emergencial com previsíveis do mês + média mensal de imprevisíveis", () => {
  const month = "2026-12";
  // 1 mês com imprevisíveis: previsíveis (409,00 + 444,28 + 250,00 = 1.103,28) + imprevisíveis (202,46 + 385,03 = 587,49) = 1.690,77
  const singleMonth = [
    { Month: month, Category: "Essential", Amount: "40900" },
    { Month: month, Category: "Strategic", Amount: "44428" },
    { Month: month, Category: "Optional", Amount: "25000" },
    { Month: month, Category: "Unexpected", Amount: "20246" },
    { Month: month, Category: "Unexpected", Amount: "38503" },
  ];
  const baseSingle = reserveBase(month, { Revision: 0, Essential: "0" }, singleMonth);
  expect(baseSingle).toBe("169077");
  expect(portfolio([], month, "2026-12-25", 9, baseSingle).goals[0].target).toBe("1521693");

  // 2 meses com imprevisíveis (587,49 e 412,51 -> média 500,00): 1.103,28 + 500,00 = 1.603,28
  const twoMonths = [
    ...singleMonth,
    { Month: "2026-11", Category: "Unexpected", Amount: "41251" },
  ];
  const baseTwo = reserveBase(month, { Revision: 1, Essential: "0" }, twoMonths);
  expect(baseTwo).toBe("160328");
  expect(portfolio([], month, "2026-12-25", 9, baseTwo).goals[0].target).toBe("1442952");
});

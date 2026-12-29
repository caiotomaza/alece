import { test, expect, vi } from "vitest";
import {
  api,
  requestId,
  cents,
  money,
  signedMoney,
  project,
  fifthBusinessDay,
  prevYearMonth,
  coalesceExpenseTrend,
  buildExpenseTargetOptions,
  computeExpenseStatus,
  computeExpenseOutOfPocketCents,
  computeGroupRemainingCents,
  computeRemainingBalanceAfterMonth,
} from "./finance";
test("pagamento reduz saldo e obrigação juntos", () => {
  expect(project("500000", "300000", "20000")).toBe(180000n);
  expect(project("350000", "150000", "20000")).toBe(180000n);
  expect(project("0", "0", "20000")).toBe(-20000n);
});
test("preserva centavos inclusive acima do limite de Number", () => {
  expect(BigInt(cents("0,10")) + BigInt(cents("0,20"))).toBe(30n);
  expect(cents("-0,01")).toBe("-1");
  expect(money(cents("90071992547409,93"))).toBe("R$ 90.071.992.547.409,93");
  expect(money(null)).toBe("Não informado");
  expect(() => cents("10,001")).toThrow();
});
test("signedMoney exibe sinal explícito para positivos e negativos", () => {
  expect(signedMoney("12500")).toBe("+R$ 125,00");
  expect(signedMoney("-4590")).toBe("−R$ 45,90");
  expect(signedMoney("0")).toBe("R$ 0,00");
});

test("chave de operação preserva o formato UUID nos três destinos", () => {
  const key = requestId();
  expect(key).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/);
  expect(requestId()).not.toBe(key);
});

test("calcula 5º dia útil e mês anterior corretamente", () => {
  // 2027-01: 1=sex(1), 4=seg(2), 5=ter(3), 6=qua(4), 7=qui(5)
  expect(fifthBusinessDay("2027-01")).toBe("2027-01-07");
  // 2026-12: 1=ter(1), 2=qua(2), 3=qui(3), 4=sex(4), 7=seg(5)
  expect(fifthBusinessDay("2026-12")).toBe("2026-12-07");
  // 2026-11: 1=dom, 2=seg(1), 3=ter(2), 4=qua(3), 5=qui(4), 6=sex(5)
  expect(fifthBusinessDay("2026-11")).toBe("2026-11-06");
  expect(prevYearMonth("2027-01")).toBe("2026-12");
  expect(prevYearMonth("2026-12")).toBe("2026-11");
});

test("selfPassword com HTTP 401 exibe erro sem recarregar a página", async () => {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response("Confira suas credenciais ou entre novamente.", { status: 401 }),
  );
  const origFetch = globalThis.fetch;
  globalThis.fetch = fetchMock as unknown as typeof fetch;
  try {
    await expect(api("selfPassword", { Password: "wrong" })).rejects.toThrow(
      "Confira suas credenciais",
    );
  } finally {
    globalThis.fetch = origFetch;
  }
});

test("coalesceExpenseTrend usa gasto atual quando existe e recorre ao previsto apenas quando zerado", () => {
  const raw = [
    // Mês anterior com previsão recorrente + lançamento efetivo no mesmo mês: não duplica
    { Month: "2026-11", Name: "Combustível", Category: "Essential", Frequency: "Mensal", Amount: "24000" },
    { Month: "2026-11", Name: "Combustível", Category: "Essential", Frequency: "Única", Amount: "15434" },
    { Month: "2026-11", Name: "Internet", Category: "Essential", Frequency: "Mensal", Amount: "9990" },
    // Mês atual bruto (será substituído pelos grupos consolidados)
    { Month: "2026-12", Name: "Combustível", Category: "Essential", Frequency: "Mensal", Amount: "24074" },
    { Month: "2026-12", Name: "Combustível", Category: "Essential", Frequency: "Única", Amount: "11646" },
  ];
  const activeGroups = [
    { category: "Essential", spentCents: 11646n, plannedCents: 24074n },
    { category: "Essential", spentCents: 0n, plannedCents: 6000n },
    { category: "Strategic", spentCents: 39217n, plannedCents: 39217n },
    { category: "Optional", spentCents: 18044n, plannedCents: 22964n },
    { category: "Unexpected", spentCents: 26997n, plannedCents: 0n },
  ];
  const out = coalesceExpenseTrend(raw, "2026-12", activeGroups);
  const sumMonth = (m: string) =>
    out.filter((x) => x.Month === m).reduce((acc, x) => acc + BigInt(x.Amount), 0n);
  const sumCat = (m: string, c: string) =>
    out.filter((x) => x.Month === m && x.Category === c).reduce((acc, x) => acc + BigInt(x.Amount), 0n);

  // 11/2026: Combustível usa efetivo (15434) + Internet usa previsto (9990) = 25424
  expect(sumMonth("2026-11")).toBe(25424n);
  // 12/2026: Essenciais = 11646 + 6000 = 17646; Total = 17646 + 39217 + 18044 + 26997 = 101904
  expect(sumCat("2026-12", "Essential")).toBe(17646n);
  expect(sumCat("2026-12", "Strategic")).toBe(39217n);
  expect(sumCat("2026-12", "Optional")).toBe(18044n);
  expect(sumCat("2026-12", "Unexpected")).toBe(26997n);
  expect(sumMonth("2026-12")).toBe(101904n);
});

test("buildExpenseTargetOptions inclui apenas despesas ativas da competência atual sem fantasmas excluídos", () => {
  const activeGroups = [
    { key: '["combustivel","Essential"]', name: "Combustível", category: "Essential" },
    { key: '["internet movel","Essential"]', name: "Internet Movel", category: "Essential" },
    { key: "__unexpected_group__", name: "Imprevisíveis", category: "Unexpected" },
  ];
  const opts = buildExpenseTargetOptions(activeGroups);
  expect(opts.map((o) => o.label)).toEqual([
    "Combustível",
    "Internet Movel",
    "Imprevisíveis",
  ]);
  expect(opts.some((o) => o.label === "TIM")).toBe(false);
});

test("computeExpenseStatus nunca marca Pago quando há lançamento manual ou fatura em aberto", () => {
  // Caso real Lazer: previsto R$ 229,64, gasto atual R$ 323,46 (R$ 202,46 manual + R$ 121,00 cartão), ambos em aberto
  const lazerMixed = computeExpenseStatus({
    allPaid: false,
    plannedCents: 22964n,
    spentCents: 32346n,
    frequency: "30/mês",
    compMonth: "2026-12",
    todayStr: "2026-12-29",
    hasSettledPayment: false,
    hasUnpaidInvoice: true,
    hasUnpaidManualOneOff: true,
  });
  expect(lazerMixed).toEqual({ status: "pending", statusLabel: "Para pagar" });

  // Apenas lançamento manual não pago cujo valor já supera o previsto: ainda Para pagar
  const manualOnly = computeExpenseStatus({
    allPaid: false,
    plannedCents: 22964n,
    spentCents: 25000n,
    frequency: "30/mês",
    compMonth: "2026-12",
    todayStr: "2026-12-29",
    hasSettledPayment: false,
    hasUnpaidInvoice: false,
    hasUnpaidManualOneOff: true,
  });
  expect(manualOnly).toEqual({ status: "pending", statusLabel: "Para pagar" });

  // Lançamento manual não pago com vencimento já passado no mês: Atrasado
  const manualOverdue = computeExpenseStatus({
    allPaid: false,
    plannedCents: 6000n,
    spentCents: 6000n,
    frequency: "27/mês",
    compMonth: "2026-12",
    todayStr: "2026-12-29",
    hasSettledPayment: false,
    hasUnpaidInvoice: false,
    hasUnpaidManualOneOff: true,
  });
  expect(manualOverdue).toEqual({ status: "overdue", statusLabel: "Atrasado" });

  // Quando tudo está liquidado sem pendências: Pago
  const paid = computeExpenseStatus({
    allPaid: true,
    plannedCents: 2500n,
    spentCents: 2500n,
    frequency: "15/mês",
    compMonth: "2026-12",
    todayStr: "2026-12-29",
    hasSettledPayment: true,
    hasUnpaidInvoice: false,
    hasUnpaidManualOneOff: false,
  });
  expect(paid).toEqual({ status: "paid", statusLabel: "Pago" });

  // Fatura de competência anterior após o 5º dia útil do mês atual: Atrasado
  const invoiceOverdue = computeExpenseStatus({
    allPaid: false,
    plannedCents: 10000n,
    spentCents: 10000n,
    frequency: "Única",
    compMonth: "2026-11",
    todayStr: "2026-12-08",
    hasUnpaidInvoice: true,
  });
  expect(invoiceOverdue).toEqual({ status: "overdue", statusLabel: "Atrasado" });
});

test("computeExpenseOutOfPocketCents desconta ajuda de custo sem ficar negativo", () => {
  expect(
    computeExpenseOutOfPocketCents(12100n, [
      { account: "Ajuda de custo", description: "Coberto por ajuda de custo — Almoço", amount_cents: "5000" },
      { account: "Itaú", description: "Restante", amount_cents: "7100" },
    ]),
  ).toBe(7100n);

  expect(
    computeExpenseOutOfPocketCents(5000n, [
      { account: "Ajuda de custo", description: "Coberto por ajuda de custo", amount_cents: "6000" },
    ]),
  ).toBe(0n);

  expect(
    computeExpenseOutOfPocketCents(20246n, [
      { account: "Itaú", description: "ALIEXPRESS", amount_cents: "20246" },
    ]),
  ).toBe(20246n);
});

test("computeGroupRemainingCents e computeRemainingBalanceAfterMonth mantêm a equação de Saldo restante exata", () => {
  const lazerRem = computeGroupRemainingCents({
    isPaid: false,
    unpaidActualCents: 32346n, // 202,46 + 121,00
    unpaidForecastCents: 22964n,
    plannedCents: 22964n,
  });
  expect(lazerRem).toBe(32346n);

  const internetRem = computeGroupRemainingCents({
    isPaid: false,
    unpaidActualCents: 0n,
    unpaidForecastCents: 6000n,
    plannedCents: 6000n,
  });
  expect(internetRem).toBe(6000n);

  const paidRem = computeGroupRemainingCents({
    isPaid: true,
    unpaidActualCents: 0n,
    unpaidForecastCents: 2500n,
    plannedCents: 2500n,
  });
  expect(paidRem).toBe(0n);

  // Equação: [total de saldos] - [soma dos não pagos] = [saldo restante]
  const summary = computeRemainingBalanceAfterMonth(307694n, [
    { isPaid: true, remainingCents: 39217n },
    { isPaid: false, remainingCents: lazerRem },
    { isPaid: false, remainingCents: internetRem },
    { isPaid: false, remainingCents: 2156n },
  ]);
  expect(summary.unpaidTotalCents).toBe(40502n);
  expect(summary.remainingBalanceCents).toBe(267192n);

  expect(computeRemainingBalanceAfterMonth(null, [{ isPaid: false, remainingCents: 100n }])).toEqual({
    unpaidTotalCents: 100n,
    remainingBalanceCents: null,
  });
});

// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach } from "vitest";
import { mount, flushPromises } from "@vue/test-utils";
import Import from "./Import.vue";

describe("Import.vue", () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (this: HTMLDialogElement) {
      this.setAttribute("open", "");
    });
    HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
      this.removeAttribute("open");
    });
  });

  it("renders review step with AppSelect for target, keeps statement name available, filters by type, and supports revert", async () => {
    const analyzePayload = {
      files: [
        {
          file_name: "Extrato.csv",
          file_sha256: "abc",
          status: "ok",
          bank: "",
          record_count: 2,
        },
        {
          file_name: "Fatura.pdf",
          file_sha256: "def",
          status: "password_required",
          bank: "Inter",
          record_count: 0,
          error: "PDF protegido por senha.",
        },
      ],
      items: [
        {
          id: "item-1",
          file_name: "Extrato.csv",
          file_sha256: "abc",
          record_number: 1,
          bank: "",
          effective_date: "2026-10-05",
          month: "2026-10",
          description: "Salario empresa",
          amount_cents: "500000",
          merchant_key: "salario empresa",
          target_type: "income",
          target_name: "Salário",
          category: "",
          account_id: "",
          confidence: "high",
          reason: "Entrada identificada",
          already_imported: false,
          selected: true,
        },
        {
          id: "item-2",
          file_name: "Extrato.csv",
          file_sha256: "abc",
          record_number: 2,
          bank: "",
          effective_date: "2026-10-10",
          month: "2026-10",
          description: "PAGAMENTO DE PIX QR CODE PAY2ALL INSTITUICAO DE PAGAMENTO LTDA.",
          amount_cents: "-2490",
          merchant_key: "pay2all",
          target_type: "expense",
          target_name: "Barbeiro",
          category: "Essential",
          account_id: "",
          confidence: "medium",
          reason: "Valor próximo à despesa cadastrada (Barbeiro) — confirme",
          already_imported: false,
          selected: true,
        },
      ],
    };

    const fetchMock = vi.fn(async (url: string) => {
      if (url === "/api/import/analyze") {
        return {
          ok: true,
          status: 200,
          json: async () => analyzePayload,
        };
      }
      if (url === "/api/import/apply") {
        return {
          ok: true,
          status: 200,
          json: async () => ({
            applied: 2,
            skipped: 0,
            learned: 2,
            expenses: 1,
            incomes: 1,
            investments: 0,
          }),
        };
      }
      throw new Error(`Unexpected fetch URL: ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);

    const wrapper = mount(Import, {
      props: {
        profile: "prof-1",
        month: "2026-12",
        data: {
          accounts: [
            { id: "acc-inter", name: "Inter" },
            { id: "acc-itau", name: "Itaú" },
          ],
          balances: {
            accounts: [
              { account_id: "acc-inter", amount_cents: "71709" },
              { account_id: "acc-itau", amount_cents: "237563" },
            ],
          },
          expenses: {
            entries: [
              { expense: { id: "e1", name: "Barbeiro" }, position: { outstanding_cents: "0" } },
            ],
          },
          expenseTrend: [
            { ID: "e1", Name: "Barbeiro", Month: "2026-12", Account: "Itaú" },
            { ID: "e2", Name: "Google IA Pro", Month: "2026-12", Account: "Itaú" },
          ],
          incomeSchedules: [{ id: "inc-1", name: "Salário" }],
          portfolio: [{ ID: "p1", Kind: "deposit", Name: "CDB DE LIQUIDEZ DIARIA" }],
        },
      },
    });

    (wrapper.vm as any).open();
    await flushPromises();

    const file = new File(["data"], "Extrato.csv", { type: "text/csv" });
    const input = wrapper.find('input[type="file"]');
    Object.defineProperty(input.element, "files", {
      value: [file],
      configurable: true,
    });
    await input.trigger("change");

    await wrapper.find("button.primary").trigger("click");
    await flushPromises();

    expect(wrapper.find("#import-dialog-title").text()).toBe(
      "Conferir e confirmar lançamentos",
    );
    expect(wrapper.text()).not.toContain("Selecione…");

    // Open native AppSelect for "Nome de destino" on row 2 (expense guessed as Barbeiro)
    const destTriggers = wrapper.findAll('button[aria-label="Nome de destino"]');
    expect(destTriggers.length).toBe(2);
    await destTriggers[1].trigger("click");
    await flushPromises();

    const optionTexts = wrapper
      .findAll(".app-select-option-label")
      .map((el) => el.text());
    // Original statement merchant MUST be selectable alongside registered expenses
    expect(optionTexts).toContain("Barbeiro");
    expect(optionTexts).toContain("PAY2ALL INSTITUICAO DE PAGAMENTO LTDA.");
    expect(optionTexts).toContain("Google IA Pro");
    // Investments (CDB) MUST NOT pollute Expense target options
    expect(optionTexts).not.toContain("CDB DE LIQUIDEZ DIARIA");

    // Pick the original statement merchant -> should mark modified and switch category to Imprevisíveis
    const pay2allBtn = wrapper
      .findAll(".app-select-option")
      .find((b) => b.text().includes("PAY2ALL INSTITUICAO DE PAGAMENTO LTDA."));
    await pay2allBtn!.trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("Reverter alterações (1)");

    // Revert single row back to initial suggestion ("Barbeiro")
    const revertBtns = wrapper.findAll(".revert-btn");
    expect(revertBtns[1].attributes("disabled")).toBeUndefined();
    await revertBtns[1].trigger("click");
    expect(wrapper.text()).not.toContain("Reverter alterações");

    // Apply
    const applyBtn = wrapper.find("button.primary");
    expect(applyBtn.text()).toContain("Confirmar e aplicar (2)");
    await applyBtn.trigger("click");
    await flushPromises();

    expect(wrapper.text()).toContain("2 lançamentos aplicados");
    expect(wrapper.emitted("applied")).toBeTruthy();

    vi.unstubAllGlobals();
  });

  it("groups repeated items across months, expands details, and unlinks an individual item immediately", async () => {
    const analyzePayload = {
      files: [
        {
          file_name: "Fatura_Itau.xlsx",
          file_sha256: "xyz",
          status: "ok",
          bank: "Itaú",
          record_count: 2,
        },
      ],
      items: [
        {
          id: "g-1",
          file_name: "Fatura_Itau.xlsx",
          file_sha256: "xyz",
          record_number: 1,
          bank: "Itaú",
          effective_date: "2026-11-20",
          month: "2026-11",
          description: "DL*GOOGLE GoogleSAO PAULOBR",
          amount_cents: "-2399",
          merchant_key: "dl google googlesao paulobr",
          target_type: "expense",
          target_name: "Google IA Pro",
          category: "Essential",
          account_id: "acc-itau",
          confidence: "high",
          reason: "Nome compatível com despesa cadastrada (Google IA Pro)",
          already_imported: false,
          selected: true,
        },
        {
          id: "g-2",
          file_name: "Fatura_Itau.xlsx",
          file_sha256: "xyz",
          record_number: 2,
          bank: "Itaú",
          effective_date: "2026-12-20",
          month: "2026-12",
          description: "GOOGLE PLAY APPS",
          amount_cents: "-3599",
          merchant_key: "google play apps",
          target_type: "expense",
          target_name: "Google IA Pro",
          category: "Essential",
          account_id: "acc-itau",
          confidence: "high",
          reason: "Nome compatível com despesa cadastrada (Google IA Pro)",
          already_imported: false,
          selected: true,
        },
      ],
    };

    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: true,
        status: 200,
        json: async () => analyzePayload,
      })),
    );

    const wrapper = mount(Import, {
      props: {
        profile: "prof-1",
        month: "2026-12",
        data: {
          accounts: [{ id: "acc-itau", name: "Itaú" }],
          expenses: {
            entries: [
              { expense: { id: "e1", name: "Google IA Pro" }, position: { outstanding_cents: "0" } },
            ],
          },
        },
      },
    });

    (wrapper.vm as any).open();
    await flushPromises();

    const file = new File(["data"], "Fatura_Itau.xlsx");
    const input = wrapper.find('input[type="file"]');
    Object.defineProperty(input.element, "files", { value: [file], configurable: true });
    await input.trigger("change");
    await wrapper.find("button.primary").trigger("click");
    await flushPromises();

    // Both Google charges collapse into 1 grouped row
    expect(wrapper.findAll('button[aria-label="Nome de destino"]').length).toBe(1);
    const groupToggle = wrapper.find(".group-toggle");
    expect(groupToggle.text()).toContain("2 lançamentos");

    // Expand group details and unlink GOOGLE PLAY APPS
    await groupToggle.trigger("click");
    const unlinkBtns = wrapper.findAll(".unlink-btn");
    expect(unlinkBtns.length).toBe(2);
    await unlinkBtns[0].trigger("click");
    await flushPromises();

    // Immediately splits into 2 standalone rows in the table
    expect(wrapper.findAll('button[aria-label="Nome de destino"]').length).toBe(2);
    expect(wrapper.text()).toContain("GOOGLE PLAY APPS");

    vi.unstubAllGlobals();
  });

  it("shows origin badges, highlights low-confidence review rows, and renders partial apply errors without hiding failed items", async () => {
    const analyzePayload = {
      files: [
        {
          file_name: "Extrato_Ficticio.csv",
          file_sha256: "f1",
          status: "ok",
          bank: "Inter",
          record_count: 2,
        },
        {
          file_name: "Planilha_Antiga.xls",
          file_sha256: "f2",
          status: "error",
          bank: "",
          record_count: 0,
          error: "Formato antigo do Excel (.xls) não suportado.",
        },
      ],
      items: [
        {
          id: "ok-1",
          file_name: "Extrato_Ficticio.csv",
          file_sha256: "f1",
          record_number: 1,
          bank: "Inter",
          payment_method: "Cartão - 4321",
          effective_date: "2026-12-10",
          month: "2026-12",
          description: "SUPERMERCADO ALFA",
          amount_cents: "-12000",
          merchant_key: "supermercado alfa",
          target_type: "expense",
          target_name: "Supermercado",
          category: "Essential",
          account_id: "acc-inter",
          confidence: "high",
          reason: "Aprendido de importação anterior",
          already_imported: false,
          selected: true,
        },
        {
          id: "fail-2",
          file_name: "Extrato_Ficticio.csv",
          file_sha256: "f1",
          record_number: 2,
          bank: "Inter",
          effective_date: "2026-12-11",
          month: "2026-12",
          description: "LOJA DESCONHECIDA BETA",
          amount_cents: "-4500",
          merchant_key: "loja desconhecida beta",
          target_type: "expense",
          target_name: "Loja Desconhecida Beta",
          category: "Unexpected",
          account_id: "acc-inter",
          confidence: "low",
          reason: "Despesa não reconhecida — confirme o destino",
          already_imported: false,
          selected: true,
        },
      ],
    };

    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/import/analyze") {
          return { ok: true, status: 200, json: async () => analyzePayload };
        }
        if (url === "/api/import/apply") {
          return {
            ok: true,
            status: 200,
            json: async () => ({
              applied: 1,
              skipped: 0,
              learned: 1,
              expenses: 1,
              applied_ids: ["ok-1"],
              errors: ["2026-12-11 Loja Desconhecida Beta: Saldo insuficiente na conta selecionada."],
            }),
          };
        }
        return { ok: true, status: 200, json: async () => ({}) };
      }),
    );

    const wrapper = mount(Import, {
      props: {
        profile: "prof-1",
        month: "2026-12",
        data: {
          accounts: [{ id: "acc-inter", name: "Inter" }],
          expenses: { entries: [] },
        },
      },
    });

    (wrapper.vm as any).open();
    await flushPromises();

    const file = new File(["data"], "Extrato_Ficticio.csv", { type: "text/csv" });
    const input = wrapper.find('input[type="file"]');
    Object.defineProperty(input.element, "files", { value: [file], configurable: true });
    await input.trigger("change");
    await wrapper.find("button.primary").trigger("click");
    await flushPromises();

    // Structured file failure alert, origin badges, card chip, and single review-highlighted row
    expect(wrapper.text()).toContain("Planilha_Antiga.xls");
    expect(wrapper.text()).toContain("Regra aprendida");
    expect(wrapper.text()).toContain("Revisar");
    expect(wrapper.text()).toContain("Cartão - 4321");
    expect(wrapper.findAll("tr.row-needs-review").length).toBe(1);

    // Apply partial success: only ok-1 becomes already_imported; fail-2 error is explicitly displayed
    await wrapper.find("button.primary").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("1 lançamento não pôde ser aplicado");
    expect(wrapper.text()).toContain("Saldo insuficiente na conta selecionada.");

    vi.unstubAllGlobals();
  });

  it("keeps positive cost_offset inflows out of Despesas tab and exposes source dropdown on upload and review", async () => {
    const analyzePayload = {
      files: [
        {
          file_name: "Extrato_Exemplo.csv",
          file_sha256: "s1",
          status: "ok",
          bank: "Itaú",
          record_count: 2,
        },
        {
          file_name: "Fatura_Exemplo.csv",
          file_sha256: "s2",
          status: "ok",
          bank: "Itaú",
          record_count: 1,
        },
      ],
      items: [
        {
          id: "exp-1",
          file_name: "Extrato_Exemplo.csv",
          file_sha256: "s1",
          record_number: 1,
          bank: "Itaú",
          effective_date: "2026-12-05",
          month: "2026-12",
          description: "PAGAMENTO DE PIX LOJA EXEMPLO",
          amount_cents: "-4300",
          merchant_key: "loja exemplo",
          target_type: "expense",
          target_name: "Loja Exemplo",
          category: "Unexpected",
          account_id: "acc-itau",
          confidence: "low",
          reason: "Despesa não reconhecida",
          already_imported: false,
          selected: true,
        },
        {
          id: "offset-1",
          file_name: "Extrato_Exemplo.csv",
          file_sha256: "s1",
          record_number: 2,
          bank: "Itaú",
          effective_date: "2026-12-03",
          month: "2026-12",
          description: "PIX RECEBIDO CONTATO EXEMPLO",
          amount_cents: "50000",
          merchant_key: "contato exemplo",
          target_type: "cost_offset",
          target_name: "Consórcio",
          category: "",
          account_id: "acc-itau",
          confidence: "high",
          reason: "Ajustado manualmente",
          already_imported: false,
          selected: true,
        },
        {
          id: "card-1",
          file_name: "Fatura_Exemplo.csv",
          file_sha256: "s2",
          record_number: 1,
          bank: "Itaú",
          payment_method: "Cartão - 3928",
          effective_date: "2026-12-06",
          month: "2026-12",
          description: "MERCADO CARTAO EXEMPLO",
          amount_cents: "-1500",
          merchant_key: "mercado cartao exemplo",
          target_type: "expense",
          target_name: "Mercado Cartão",
          category: "Unexpected",
          account_id: "acc-itau",
          confidence: "low",
          reason: "Despesa não reconhecida",
          already_imported: false,
          selected: true,
        },
      ],
    };

    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/import/analyze") {
          return { ok: true, status: 200, json: async () => analyzePayload };
        }
        return { ok: true, status: 200, json: async () => ({}) };
      }),
    );

    const wrapper = mount(Import, {
      props: {
        profile: "prof-1",
        month: "2026-12",
        data: {
          accounts: [{ id: "acc-itau", name: "Itaú" }],
          expenses: { entries: [] },
        },
      },
    });

    (wrapper.vm as any).open();
    await flushPromises();

    // Global source dropdown is immediately visible on Nova análise
    expect(wrapper.find('button[aria-label="Tipo de fonte padrão dos arquivos"]').exists()).toBe(true);

    const file = new File(["data"], "Extrato_Exemplo.csv", { type: "text/csv" });
    const input = wrapper.find('input[type="file"]');
    Object.defineProperty(input.element, "files", { value: [file], configurable: true });
    await input.trigger("change");
    await wrapper.find("button.primary").trigger("click");
    await flushPromises();

    // Review source filter dropdown is visible
    expect(
      wrapper.find('button[aria-label="Filtrar por tipo de fonte (extrato ou fatura)"]').exists(),
    ).toBe(true);

    // Click Despesas tab: positive cost_offset inflow MUST NOT appear here
    const despesasBtn = wrapper
      .findAll(".filter-pills button")
      .find((b) => b.text().trim() === "Despesas")!;
    await despesasBtn.trigger("click");
    await flushPromises();

    expect(wrapper.text()).toContain("PAGAMENTO DE PIX LOJA EXEMPLO");
    expect(wrapper.text()).toContain("MERCADO CARTAO EXEMPLO");
    expect(wrapper.text()).not.toContain("PIX RECEBIDO CONTATO EXEMPLO");

    // Click Rendas tab: positive cost_offset inflow appears here
    const rendasBtn = wrapper
      .findAll(".filter-pills button")
      .find((b) => b.text().trim() === "Rendas")!;
    await rendasBtn.trigger("click");
    await flushPromises();

    expect(wrapper.text()).toContain("PIX RECEBIDO CONTATO EXEMPLO");
    expect(wrapper.text()).not.toContain("PAGAMENTO DE PIX LOJA EXEMPLO");

    vi.unstubAllGlobals();
  });
});

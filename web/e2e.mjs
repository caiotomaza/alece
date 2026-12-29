import { chromium } from "playwright";
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(join(tmpdir(), "alece-test-"));
const url = "http://127.0.0.1:19762";
const server = spawn(
  process.env.ALECE_TEST_BINARY || "../build/alece-local.exe",
  ["-addr", "127.0.0.1:19762", "-data-dir", dir],
  { windowsHide: true, stdio: "inherit" },
);
let browser, p;
try {
  browser = await chromium.launch({ channel: "msedge" });
  p = await browser.newPage();
  p.setDefaultTimeout(4000);
  p.on("pageerror", (e) => console.error(e));
  p.on("response", (r) => {
    if (r.status() >= 400) console.error(r.status(), r.url());
  });
  if (server.exitCode !== null) throw Error("servidor indisponível");
  await p.goto(url);
  const click = (name) => p.getByRole("button", { name, exact: true }).click();
  const fill = (name, value) =>
    p
      .getByRole("textbox", { name, exact: true })
      .or(p.getByLabel(name, { exact: true }))
      .fill(value);
  const ready = async () => {
    await p.locator("dialog[open]").waitFor({ state: "hidden" });
    await p
      .getByRole("status")
      .filter({ hasText: "Carregando" })
      .waitFor({ state: "hidden" });
  };
  const ok = async () => {
    await click("Confirmar");
    await ready();
  };
  // Theme regression: default, system changes and persistence.
  const themeRoot = p.locator(".app");
  const themeBackground = () =>
    themeRoot.evaluate((element) =>
      getComputedStyle(element).backgroundColor
    );

  await p.emulateMedia({ colorScheme: "light" });
  assert.equal(await themeRoot.getAttribute("data-theme"), "auto");
  const lightBackground = await themeBackground();

  await p.emulateMedia({ colorScheme: "dark" });
  const darkBackground = await themeBackground();
  assert.notEqual(lightBackground, darkBackground);

  await p.emulateMedia({ colorScheme: "light" });
  assert.equal(await themeBackground(), lightBackground);

  await p.evaluate(() => localStorage.setItem("theme", "dark"));
  await p.reload();
  await themeRoot.waitFor();
  assert.equal(await themeRoot.getAttribute("data-theme"), "dark");
  assert.equal(await themeBackground(), darkBackground);

  await p.evaluate(() => localStorage.setItem("theme", "light"));
  await p.reload();
  await themeRoot.waitFor();
  await p.emulateMedia({ colorScheme: "dark" });
  assert.equal(await themeRoot.getAttribute("data-theme"), "light");
  assert.equal(await themeBackground(), lightBackground);

  await p.evaluate(() => localStorage.setItem("theme", "invalid"));
  await p.reload();
  await themeRoot.waitFor();
  assert.equal(await themeRoot.getAttribute("data-theme"), "auto");
  assert.equal(await themeBackground(), darkBackground);

  await p.evaluate(() => localStorage.removeItem("theme"));
  await p.emulateMedia({ colorScheme: "light" });
  await p.reload();
  await themeRoot.waitFor();
  assert.equal(await themeRoot.getAttribute("data-theme"), "auto");

  console.log("Tema automatico, manual e persistencia OK");

  const checkAuthLinks = async () => {
    const links = p.locator("main.access .access-links a");
    await links.first().waitFor();
    assert.equal(await links.count(), 2);

    const expectedLinks = [
      "https://caiotomaza.github.io/projetos/alece/",
      "https://github.com/caiotomaza/alece",
    ];

    for (let i = 0; i < expectedLinks.length; i++) {
      const link = links.nth(i);
      assert.equal(await link.getAttribute("href"), expectedLinks[i]);
      assert.equal(await link.getAttribute("target"), "_blank");

      const rel = (await link.getAttribute("rel") || "").split(/\s+/);
      assert.ok(rel.includes("noopener"));
      assert.ok(rel.includes("noreferrer"));
      assert.ok(await link.getAttribute("aria-label"));
      assert.equal(await link.locator("svg").count(), 1);
      assert.ok(await link.isVisible());

      await link.focus();
      assert.ok(await link.evaluate(el => document.activeElement === el));
    }
  };

  const checkAuthPassword = async (expected) => {
    const password = p.locator(
      'main.access input[type="password"]'
    ).first();

    await password.waitFor();
    assert.equal(await password.getAttribute("autocomplete"), expected);
  };

  await checkAuthLinks();
  await checkAuthPassword("new-password");

  await fill("Nome de exibição", "Teste");
  await fill("Nome de usuário", "teste");
  await fill("E-mail", "teste@example.test");
  await fill("Senha", "teste-alece-123");
  await click("Criar administrador");
  await p.locator("dialog[open] code").first().waitFor();
  assert.equal(await p.locator("code").count(), 6);
  await click("Já guardei");
  await fill("Nome do perfil", "Casa");
  await click("Criar perfil e começar");
  await ready();
  await click("Visão geral");
  const choose = async (name, option) => {
    await p.getByRole("combobox", {name, exact:true}).click();
    await p.getByRole("option", {name:option, exact:true}).click();
  };
  const checkBalance = async value => {
    await click("Ver saldos");
    await p.locator(".balances-dialog").getByText(value, {exact:true}).waitFor();
    await click("Fechar");
  };
  await click("Ver saldos");
  await p.locator(".balances-dialog").getByRole("button",{name:"Novo"}).click();
  await p.getByPlaceholder(/Banco Inter/).fill("Corrente");
  await p.getByPlaceholder("0,00",{exact:true}).fill("1000");
  await click("Salvar");
  await p.locator(".balances-dialog").getByText("Corrente").waitFor();
  await click("Fechar");
  await ready();
  await click("Registrar renda");
  await fill("Fonte", "Salário");
  await fill("Valor em R$", "50,10");
  await ok();
  await click("Editar plano");
  await fill("Essenciais (R$)", "100");
  await fill("Meses de cobertura", "3");
  await click("Adicionar fonte");
  await fill("Nome da fonte", "Empresa");
  await click("Salvar plano");
  await ready();
  await p.locator(".overview-grid").getByText(/100,00/).first().waitFor();
  await click("Editar plano");
  assert.equal(await p.getByLabel("Meses de cobertura").inputValue(), "3");
  assert.equal(await p.getByLabel("Nome da fonte").inputValue(), "Empresa");
  await click("Cancelar");
  await ready();
  await click("Movimentações");
  await click("Importar");
  const date = await p.evaluate(() => new Date().toLocaleDateString("pt-BR"));
  await p.locator("input[type=file]").setInputFiles({
    name: "teste.csv",
    mimeType: "text/csv",
    buffer: Buffer.from("Data;Descrição;Valor\n" + date + ";Pagamento;50,10\n"),
  });
  await click("Continuar");
  await click("Vincular a Salário");
  await p.getByText("Conciliado").waitFor();
  await click("Desvincular");
  await p.getByText("Conciliado").waitFor({ state: "hidden" });
  await click("Concluir");
  await click("Visão geral");
  await click("Nova despesa");
  await fill("Nome", "Luz");
  await fill("Valor em R$", "30");
  await ok();
  await click("Despesas");
  await click("Pagar R$ 30,00");
  await fill("Valor em R$", "12,34");
  await ok();
  await click("Visão geral");
  await checkBalance("R$ 1.037,76");
  await click("Movimentações");
  await p
    .locator("tbody tr")
    .filter({ hasText: "Luz" })
    .getByRole("button")
    .click();
  await ok();
  await click("Visão geral");
  await checkBalance("R$ 1.050,10");
  await click("Despesas");
  await click("Faturas");
  await click("Novo cartão");
  await fill("Nome", "Crédito");
  await fill("Emissor", "Banco");
  await ok();
  await click("Registrar compra");
  await fill("Nome", "Loja");
  await fill("Valor em R$", "60");
  await fill("Parcelas", "2");
  await ok();
  assert.equal(await p.getByText("Pagar R$ 30,00").count(), 2);
  await p.getByText("Pagar R$ 30,00").first().click();
  await ok();
  await click("Despesas");
  await click("Novo");
  await fill("Nome", "Internet");
  await choose("Categoria","Estratégicas");
  await fill("Valor em R$", "99");
  await ok();
  await p.getByText("Internet", { exact: true }).dblclick();
  await p.getByText("Editar despesa", { exact: true }).waitFor();
  await fill("Valor em R$", "98");
  await click("Salvar");
  await ready();
  await p
    .locator(".expense-list")
    .getByText("R$ 98,00", { exact: true })
    .waitFor();
  await p.reload();
  await click("Visão geral");
  await p.locator(".overview-grid").getByText(/100,00/).first().waitFor();
  await click("Despesas");
  await p.getByText("Internet").waitFor();
  await click("Visão geral");
  await click("Nova despesa");
  await fill("Nome", "Água");
  await fill("Valor em R$", "20");
  await ok();
  await click("Despesas");
  const profile = (
    await (await p.request.post(url + "/api/profiles", { data: {} })).json()
  )[0].id;
  const month = await p.evaluate(() =>
    new Date().toLocaleDateString("sv-SE").slice(0, 7),
  );
  const post = (name, extra = {}) =>
    p.request.post(url + "/api/" + name, {
      data: { profile, month, ...extra },
    });
  const before = await (await post("expenses")).json();
  const bank = (await (await post("accounts")).json())[0];
  const group = before.entries.slice(0, 2).map(({ expense }, i) => ({
    ID: expense.id,
    Payment: {
      mode: "full",
      idempotency_key: "rollback-" + i,
      date: expense.date,
      sources: [
        {
          account_id: i === 0 ? bank.id : "invalid",
          amount_cents: expense.amount_cents,
        },
      ],
    },
  }));
  assert.equal((await post("group", { group })).status(), 422);
  assert.deepEqual(await (await post("expenses")).json(), before);
  await click("Conferir Essenciais (2)");
  await choose("Conta de origem","Corrente");
  await click("Pagar grupo R$ 50,00");
  await ready();
  await click("Visão geral");
  await checkBalance("R$ 970,10");
  await click("Movimentações");
  await p
    .locator("tbody")
    .getByText(/Salário/)
    .waitFor();
  await click("Mês anterior");
  await ready();
  await click("Mês atual");
  await ready();
  await click("Visão geral");
  for (const width of [320, 768, 1280, 1920]) {
    await p.setViewportSize({ width, height: 800 });
    assert.equal(
      await p.evaluate(() => document.documentElement.scrollWidth),
      width,
    );
  }
  await click("Menu do usuário");
  await click("Configurações");
  await click("Conta");
  await p.getByLabel(/Confirme sua senha atual/).fill("teste-alece-123");
  await click("Gerar códigos");
  await p.locator(".codes-box").waitFor();
  assert.equal(await p.locator("code").count(), 6);
  const recoveryCode = await p.locator("code").first().innerText();
  await click("Já guardei");
  await click("Contas");
  await click("Novo");
  await fill("Nome de exibição", "Consulta");
  await fill("Nome de usuário", "consulta");
  await fill("E-mail", "consulta@example.test");
  await fill("Senha", "senha-consulta");
  await click("Salvar");
  await ready();
  const other = await browser.newContext();
  const request = async (name, data = {}) =>
    other.request.post(url + "/api/" + name, { data });
  assert.ok(
    (
      await request("login", {
        identifier: "consulta",
        password: "senha-consulta",
      })
    ).ok(),
  );
  assert.equal(((await (await request("profiles")).json()) || []).length, 0);
  await click("Novo");
  await fill("Nome de exibição", "Admin adicional");
  await fill("Nome de usuário", "admin2");
  await fill("E-mail", "admin2@example.test");
  await fill("Senha", "teste-admin-2026");
  await choose("Papel","Administrador");
  await click("Salvar");
  await ready();
  await click("Perfis");
  await p.getByText("Admin adicional").waitFor();
  await click("Adicionar usuário");
  await choose("Nível de acesso","Edição (visualizar, editar e excluir)");
  await click("Adicionar");
  await ready();
  assert.equal(
    (await (await request("rights", { profile })).json()).Edit,
    true,
  );
  await click("Editar Consulta");
  await choose("Nível no perfil","Visualização (somente leitura)");
  await click("Salvar");
  await ready();
  await click("Menu do usuário");
  await click("Sair");
  await fill("E-mail ou nome de usuário", "consulta");
  await fill("Senha", "senha-consulta");
  await click("Entrar");
  await click("Já guardei");
  await click("Despesas");
  await p.getByText("Internet").waitFor();
  await click("Visão geral");
  await other.close();
  assert.equal(
    (await post("deleteExpense", { id: "unavailable" })).status(),
    403,
  );
  const denied = await p.request.post(url + "/api/profile", {
    data: { profileData: { name: "Negado", timezone: "UTC" } },
  });
  assert.equal(denied.status(), 403);
  assert.equal(
    (await p.request.post(url + "/api/mailStatus", { data: {} })).status(),
    403,
  );
  await click("Menu do usuário");
  await click("Sair");
  await p
    .getByRole("button", { name: "Esqueci minha senha", exact: true })
    .waitFor();
  await checkAuthLinks();
  await checkAuthPassword("current-password");

  await click("Esqueci minha senha");
  await checkAuthLinks();
  await checkAuthPassword("new-password");

  assert.equal(
    await p.locator('main.access input[type="password"]').count(),
    2
  );

  assert.equal(
    await p.locator('main.access input[type="password"]').last()
      .getAttribute("autocomplete"),
    "new-password"
  );

  await click("Voltar");
  await checkAuthLinks();
  await checkAuthPassword("current-password");

  await click("Esqueci minha senha");
  await checkAuthLinks();
  await checkAuthPassword("new-password");

  console.log("Autenticacao e links institucionais OK");
  await fill("E-mail", "teste@example.test");
  await fill("Código de recuperação", recoveryCode);
  await fill("Senha", "nova-senha-teste");
  await fill("Confirmar senha", "nova-senha-teste");
  await click("Recuperar senha");
  await fill("E-mail ou nome de usuário", "teste");
  await fill("Senha", "nova-senha-teste");
  await click("Entrar");
  await click("Despesas");
  await p.getByText("Internet").waitFor();
  await click("Visão geral");
  await click("Menu do usuário");
  await click("Configurações");
  await click("Conta");
  await fill("Nome de exibição", "Nome atualizado");
  await click("Salvar dados");
  await p.getByText("Dados pessoais salvos com sucesso.").waitFor();
  await fill("Senha atual", "nova-senha-teste");
  await fill("Nova senha", "nova-senha-atualizada");
  await fill("Confirmar nova senha", "nova-senha-atualizada");
  await click("Alterar senha");
  await p
    .getByRole("button", { name: "Esqueci minha senha", exact: true })
    .waitFor();
  console.log("Fluxo financeiro OK");
} catch (e) {
  console.error("Falha no fluxo do Edge, sem registrar o conteúdo da página.");
  throw e;
} finally {
  await browser?.close();
  if (server.exitCode === null && server.pid) {
    await new Promise(resolve => { server.once("exit", resolve); server.kill(); });
  }
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 });
}

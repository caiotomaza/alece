import { chromium } from "playwright";
import { spawn } from "node:child_process";
import { mkdtempSync, mkdirSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import assert from "node:assert/strict";
const out = "../build/visual";
mkdirSync(out, { recursive: true });
const dir = mkdtempSync(join(tmpdir(), "alece-visual-"));
const server = spawn(
  process.env.ALECE_TEST_BINARY || "../build/alece-preview.exe",
  ["-addr", "127.0.0.1:19877", "-data-dir", dir],
  { windowsHide: true, stdio: "inherit" },
);
const url = "http://127.0.0.1:19877";
let browser, p;
try {
  browser = await chromium.launch({ channel: "msedge" });
  p = await browser.newPage({
    viewport: { width: 1366, height: 860 },
    colorScheme: "light",
  });
  p.setDefaultTimeout(4000);
  const errors = [];
  p.on("pageerror", (e) => errors.push(e.message));
  assert.equal(server.exitCode, null);
  const date = await p.evaluate(() => new Date().toLocaleDateString("sv-SE"));
  const month = date.slice(0, 7);
  let profile = "";
  async function api(op, body) {
    const r = await p.request.post(url + "/api/" + op, {
      data: { profile, month, ...body },
    });
    assert.ok(r.ok(), op + ": " + r.status());
    return r.json();
  }
  await api("bootstrap", {
    registration: {
      DisplayName: "Marina Alves",
      Username: "marina",
      Email: "demo@example.test",
      Password: "exemplo-local",
    },
  });
  await api("login", { identifier: "marina", password: "exemplo-local" });
  await api("codes", {});
  profile = (
    await api("profile", {
      profileData: { name: "Casa", timezone: "America/Fortaleza" },
    })
  ).id;
  let funding = "";
  for (const [name, kind, opening] of [
    ["Conta principal", "bank", "230000"],
    ["Carteira", "cash", "19500"],
  ]) {
    const bank = await api("account", {
      account: {
        name,
        kind,
        owner: "Marina",
        institution: kind === "bank" ? "Banco Exemplo" : "",
        currency: "BRL",
        opening_balance_cents: opening,
        reference_date: date,
      },
    });
    if (kind === "bank") funding = bank.id;
    if (kind === "bank")
      await api("income", {
        income: {
          source: "Salário",
          account_id: bank.id,
          amount_cents: "480000",
          effective_date: date,
          competence: month,
          idempotency_key: "demo-1",
        },
      });
  }
  for (const [name, amount, day] of [
    ["Aluguel", "140000", "05"],
    ["Internet", "9900", "10"],
    ["Energia", "18540", "15"],
  ])
    await api("expense", {
      expense: {
        name,
        funding_id: funding,
        frequency: "Mensal",
        category: name === "Internet" ? "Strategic" : "Essential",
        kind: "predictable",
        amount_cents: amount,
        date: month + "-" + day,
        competence: month,
        currency: "BRL",
      },
    });
  const button = (name) => p.getByRole("button", { name, exact: true });
  const click = async (name) => {
    if (
      ["Visão geral", "Despesas", "Investimentos", "Movimentações"].includes(
        name,
      )
    ) {
      if (
        (await button("Menu principal").isVisible()) &&
        !(await p.locator("#main-nav").isVisible())
      )
        await button("Menu principal").click();
      await p
        .locator("#main-nav")
        .getByRole("button", { name, exact: true })
        .click();
    } else await button(name).click();
  };
  const snap = async (name) => {
    await p.waitForTimeout(350);
    await p.screenshot({ path: out + "/" + name + ".png" });
  };
  for (let m = 1; m < Number(month.slice(5)); m++) {
    const competence = month.slice(0, 5) + String(m).padStart(2, "0");
    await api("expense", {
      expense: {
        name: "Serviços",
        category: "",
        kind: "unexpected",
        amount_cents: String(
          [
            62000, 98000, 73000, 160000, 124000, 65000, 48000, 93000, 153000,
            129000, 118000,
          ][m - 1],
        ),
        date: competence + "-01",
        competence,
        currency: "BRL",
      },
    });
  }
  await p.goto(url);
  await button("Editar plano").waitFor();
  assert.equal(await p.locator("#main-nav button").count(), 4);
  await snap("painel");
  await click("Nova despesa");
  await snap("despesa");
  const outside = () => p.mouse.click(3, 3);
  const discard = p.locator("#discard-dialog");
  await outside();
  assert.equal(await p.locator("dialog[open]").count(), 0);
  await click("Nova despesa");
  const nameField = p
    .locator("dialog.editor[open]")
    .getByRole("textbox", { name: "Nome" });
  await nameField.fill("Teste de cancelamento");
  await outside();
  await discard.waitFor();
  await click("Continuar editando");
  assert.equal(await nameField.inputValue(), "Teste de cancelamento");
  await p.keyboard.press("Escape");
  await discard.waitFor();
  await click("Descartar alterações");
  await p.locator("dialog.editor[open]").waitFor({ state: "hidden" });
  await click("Nova despesa");
  await p.keyboard.press("Escape");
  for (const width of [320, 390, 768, 1024, 1440, 1920]) {
    await p.setViewportSize({ width, height: 800 });
    await p.emulateMedia({
      colorScheme: width === 390 || width === 1440 ? "dark" : "light",
      reducedMotion: width === 320 ? "reduce" : "no-preference",
    });
    await click("Visão geral");
    for (const label of ["Perfis financeiros", "Menu do usuário"]) {
      await click(label);
      const box = await p.locator(".sidebar-menu-panel:visible").boundingBox();
      if (!box || box.x < 0 || box.x + box.width > width)
        errors.push({ label, width, box });
      await p.keyboard.press("Escape");
    }
    await p.locator("h1").focus();
    if ([320, 390, 1440].includes(width)) await snap("painel-" + width);
    for (const name of [
      "Visão geral",
      "Despesas",
      "Investimentos",
      "Movimentações",
    ]) {
      await click(name);
      const overflow = await p.evaluate(() =>
        [
          document.documentElement,
          ...document.querySelectorAll(".content,.workspace"),
        ]
          .filter((e) => e.scrollWidth > e.clientWidth + 1)
          .map((e) => [e.className, e.scrollWidth, e.clientWidth]),
      );
      if (overflow.length) errors.push({ name, width, overflow });
    }
    await click("Despesas");
    if (width === 1440 || width === 390) await snap("despesas-" + width);
    const slots = p.locator(".plot button");
    const selected = p.locator(".plot [aria-pressed=true]");
    await selected.waitFor();
    assert.ok(
      await selected.evaluate((e) => {
        const r = e.getBoundingClientRect();
        return r.left >= 0 && r.right <= innerWidth;
      }),
    );
    if (width === 1440 && (await slots.count()) > 1) {
      await slots.first().click();
      await p.locator(".expense-list").getByText("Serviços").waitFor();
      await slots.last().click();
      await p.locator(".expense-list").getByText("Aluguel").waitFor();
    }
    await p.getByRole("status").filter({hasText:"Carregando"}).waitFor({state:"hidden"});
    await click("Novo");
    if (width === 390) await snap("form-mobile");
    const dlg = p.locator("dialog[open]");
    assert.equal(await dlg.locator(".bar:last-child button").count(), 2);
    assert.ok(await dlg.evaluate((e) => e.scrollWidth <= e.clientWidth + 1));
    if (width === 320) {
      await p.setViewportSize({ width, height: 440 });
      const footer = await dlg.locator(".bar:last-child").boundingBox();
      assert.ok(footer && footer.y + footer.height <= 440);
      await p.setViewportSize({ width, height: 800 });
    }
    await p.keyboard.press("Escape");
    await dlg.waitFor({state:"hidden"});
    assert.ok(
      await button("Novo").evaluate((e) => e === document.activeElement),
    );
  }
  await click("Visão geral");
  await click("Despesas");
  await click("Novo");
  const editor = p.locator("dialog[open]");
  const select = async (name, label) => {
    await editor.getByRole("combobox", { name, exact: true }).click();
    await p.getByRole("option", { name: label, exact: true }).click();
  };
  for (const name of ["Nome","Valor em R$"])
    assert.equal(await editor.getByRole("textbox", {name}).evaluate(e=>e.required),true);
  await editor.getByRole("textbox", { name: "Nome" }).fill("Conserto");
  await select("Categoria","Imprevisíveis");
  await select("Forma de pagamento","Conta principal");
  await editor.getByRole("textbox", { name: "Valor em R$" }).fill("15,60");
  await click("Confirmar");
  await p.locator(".trend strong").getByText("R$ 1.700,00").waitFor();
  await p.locator(".breakdown").getByText("R$ 15,60").waitFor();
  await click("Pagar R$ 15,60");
  assert.match(await editor.getByRole("combobox").first().innerText(), /Conta principal/);
  await p.keyboard.press("Escape");
  await click("Visão geral");
  await click("Investimentos");
  const dlgInvest = p.locator("dialog[open]");
  const confirm = async () => {
    await click((await button("Salvar").isVisible()) ? "Salvar" : "Confirmar");
    await dlgInvest.waitFor({ state: "hidden" });
    await p.locator(".investments").first().waitFor();
    await p.getByRole("status").filter({hasText:"Carregando"}).waitFor({state:"hidden"});
  };
  await p.getByText("Cobertura de 9 meses").waitFor();
  await click("Novo");
  await dlgInvest
    .getByRole("textbox", { name: "Nome" })
    .fill("CDB liquidez diária");
  await dlgInvest
    .getByRole("textbox", { name: "Instituição" })
    .fill("Banco Exemplo");
  await dlgInvest.getByRole("textbox", { name: "Valor aplicado em R$" }).fill("1000");
  await dlgInvest
    .locator("input[type=date]")
    .fill(month.slice(0, 4) + "-01-01");
  await confirm();
  await click("Aplicar em CDB liquidez diária");
  await dlgInvest.getByRole("textbox", { name: "Valor aplicado em R$" }).fill("1000");
  await confirm();
  await click("CDB liquidez diária");
  await p.locator(".history tbody tr").nth(1).waitFor();
  assert.equal(await p.locator(".history tbody tr").count(), 2);
  await p.locator(".trend strong").getByText("R$ 2.000,00").waitFor();
  await click("Atualizar valor líquido de CDB liquidez diária");
  await dlgInvest
    .getByRole("textbox", { name: "Valor líquido em R$" })
    .fill("2125,44");
  await confirm();
  await p.locator(".trend strong").getByText("R$ 2.125,44").waitFor();
  await click("Novo");
  assert.equal(
    await button("Novo investimento").getAttribute("aria-pressed"),
    "true",
  );
  await click("Novo objetivo");
  await nameField.fill("Viagem");
  await click("Cancelar");
  await discard.waitFor();
  await click("Descartar alterações");
  await click("Editar Reserva emergencial");
  await dlgInvest.getByLabel("Meses de cobertura").fill("6");
  await confirm();
  await p.getByText("Cobertura de 6 meses").waitFor();
  for (const [Name, value, priority] of [
    ["Entrada do imóvel", "5000", "2"],
    ["Mobília", "1500", "1"],
  ]) {
    await click("Novo");
    await click("Novo objetivo");
    await dlgInvest.getByRole("textbox", { name: "Nome" }).fill(Name);
    await select("Prioridade", priority === "1" ? "1 · Máxima" : "2 · Média");
    await dlgInvest.getByRole("textbox", { name: "Valor necessário em R$" }).fill(value);
    await confirm();
  }
  await p.getByText("Saldo suficiente para Mobília.").waitFor();
  const goal = p.locator("#invest-goals tbody tr").filter({hasText:"Entrada do imóvel"});
  await goal.getByText("R$ 625,44").waitFor();
  await goal.getByText("R$ 5.000,00").waitFor();
  await click("Visão geral");
  await button("Editar plano").click();
  await p.keyboard.press("Escape");
  await click("Menu do usuário");
  await click("Ajuda e feedback");
  await click("Fechar");
  for (const [name, Category, value, m] of [
    ["Tesouro Selic", "Reserve", "130000", 2],
    ["Fundo de viagem", "Consumption", "35000", 4],
    ["Tesouro Selic", "Reserve", "95000", 8],
    ["Fundo de viagem", "Consumption", "55000", 10],
  ]) {
    if (m > Number(month.slice(5))) continue;
    await api("savePortfolio", {
      entry: {
        ID: crypto.randomUUID(),
        Kind: "deposit",
        Name: name,
        Institution: "Banco Exemplo",
        Category,
        Amount: value,
        Date: month.slice(0, 5) + String(m).padStart(2, "0") + "-01",
      },
    });
  }
  await api("savePortfolio", { entry: { Kind: "reserve", Months: 9 } });
  await p.reload();
  await button("Editar plano").waitFor();
  await p.emulateMedia({ colorScheme: "dark" });
  for (const width of [1440, 390, 320]) {
    await p.setViewportSize({ width, height: width === 1440 ? 1550 : 1000 });
    await click("Investimentos");
    await p.getByText("Cobertura de 9 meses").waitFor();
    assert.ok(
      await p.evaluate(
        () =>
          document.documentElement.scrollWidth <= innerWidth &&
          document.querySelector(".content").scrollWidth <=
            document.querySelector(".content").clientWidth + 1,
      ),
    );
    await p.waitForTimeout(350);
    assert.ok(
      await p.locator(".plot [aria-pressed=true]").evaluate((e) => {
        const r = e.getBoundingClientRect();
        return r.left >= 0 && r.right <= innerWidth;
      }),
    );
    if (width !== 1440) {
      await click("Novo");
      assert.ok(
        await dlgInvest.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
      );
      await click("Novo objetivo");
      await outside();
      assert.equal(await p.locator("dialog[open]").count(), 0);
    }
    if (width === 1440) {
      await click("Novo");
      await snap("novo-investimento");
      await nameField.fill("CDB liquidez diária");
      await outside();
      await discard.waitFor();
      await snap("confirmar-descarte");
      await click("Descartar alterações");
    }
    await p.screenshot({
      path: out + "/investimentos-" + width + ".png",
      fullPage: true,
    });
  }
  await p.setViewportSize({ width: 1440, height: 900 });
  assert.equal(await button("Excluir Reserva emergencial").count(), 0);
  await click("Editar Mobília");
  await nameField.fill("Móveis");
  await click("Salvar");
  await click("Excluir Móveis");
  await click("Cancelar");
  await click("Excluir Móveis");
  await click("Confirmar");
  await button("Excluir Móveis").waitFor({ state: "detached" });
  await click("Excluir Fundo de viagem");
  await click("Confirmar");
  await button("Excluir Fundo de viagem").waitFor({ state: "detached" });
  await click("Despesas");
  await p
    .locator(".expense-list")
    .getByText("Conserto", { exact: true })
    .dblclick();
  await snap("editar-despesa");
  await click("Excluir");
  await p
    .locator(".delete-dialog[open]")
    .getByRole("button", { name: "Cancelar" })
    .click();
  await click("Excluir");
  await p
    .locator(".delete-dialog[open]")
    .getByRole("button", { name: "Confirmar" })
    .click();
  await p.locator(".trend strong").getByText("R$ 1.684,40").waitFor();
  await click("Menu do usuário");
  await click("Configurações");
  await click("Aparência");
  const scheme = async () =>
    p.locator(".app").evaluate((e) => getComputedStyle(e).backgroundColor);
  const dark = await scheme();
  await p.emulateMedia({ colorScheme: "light" });
  await p.waitForTimeout(350);
  assert.notEqual(await scheme(), dark);
  await p.emulateMedia({ colorScheme: "dark" });
  await snap("aparencia");
  await click("Perfis");
  await snap("perfis");
  await click("Voltar");
  await button("Editar plano").waitFor();
  await click("Menu do usuário");
  await click("Sair");
  await button("Entrar").waitFor();
  await snap("entrar");
  assert.equal(await p.locator(".access-links a").count(), 2);
  assert.deepEqual(errors, []);
  console.log("Visual OK");
} catch (e) {
  console.error("Falha no ensaio visual");
  throw e;
} finally {
  await browser?.close();
  if (server.exitCode === null && server.pid) {
    await new Promise(resolve => { server.once("exit", resolve); server.kill(); });
  }
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 });

}

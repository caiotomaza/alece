import { chromium } from "@playwright/test";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import assert from "node:assert/strict";

const __dirname = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(__dirname, "..");

const tempDir = mkdtempSync(join(tmpdir(), "alece-responsive-e2e-"));
const dataDir = join(tempDir, "data");
const port = Number(process.env.ALECE_E2E_PORT || 19765);
const baseUrl = `http://127.0.0.1:${port}`;
const binName = process.platform === "win32" ? "alece-e2e.exe" : "alece-e2e";
const binaryPath = process.env.ALECE_TEST_BINARY || join(tempDir, binName);

async function waitForHealth(url, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(`${url}/healthz`);
      if (res.ok) return;
    } catch {
      // retry until server boots
    }
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error(`Servidor ALECE não respondeu em ${url}/healthz`);
}

async function launchBrowser() {
  for (const opts of [
    { channel: "msedge", headless: true },
    { channel: "chrome", headless: true },
    { headless: true },
  ]) {
    try {
      return await chromium.launch(opts);
    } catch {
      // try next available browser channel
    }
  }
  throw new Error("Nenhum navegador Chromium/Edge disponível para Playwright.");
}

async function seedSyntheticData(page) {
  const month = new Date().toISOString().slice(0, 7);
  const todayIso = new Date().toISOString().slice(0, 10);

  const post = async (action, body) => {
    const res = await page.request.post(`${baseUrl}/api/${action}`, {
      data: body,
    });
    assert.ok(
      res.ok(),
      `Falha ao semear ${action}: HTTP ${res.status()} ${await res.text()}`,
    );
    return res.json();
  };

  await post("bootstrap", {
    registration: {
      DisplayName: "Usuário Exemplo",
      Username: "usuario.teste",
      Email: "usuario@exemplo.test",
      Password: "SenhaTeste!1234",
    },
  });
  await post("login", {
    identifier: "usuario.teste",
    password: "SenhaTeste!1234",
    remember: true,
  });
  const prof = await post("profile", {
    profileData: {
      name: "Família Exemplo",
      timezone: "America/Sao_Paulo",
    },
  });
  const acc = await post("account", {
    profile: prof.id,
    account: {
      name: "Banco Aurora",
      kind: "bank",
      owner: "Família Exemplo",
      institution: "Banco Aurora",
      currency: "BRL",
      opening_balance_cents: "500000",
      reference_date: `${month}-01`,
    },
  });
  await post("income", {
    profile: prof.id,
    income: {
      source: "Salário Mensal",
      account_id: acc.id,
      amount_cents: "420000",
      effective_date: todayIso,
      competence: month,
      idempotency_key: "e2e-inc-1",
    },
  });
  await post("expense", {
    profile: prof.id,
    expense: {
      name: "Aluguel Residencial",
      category: "Essential",
      funding_id: acc.id,
      frequency: "10/mês",
      kind: "predictable",
      currency: "BRL",
      amount_cents: "150000",
      date: todayIso,
      competence: month,
    },
  });
  await post("expense", {
    profile: prof.id,
    expense: {
      name: "Supermercado Horizonte",
      category: "Essential",
      funding_id: acc.id,
      frequency: "Mensal",
      kind: "predictable",
      currency: "BRL",
      amount_cents: "85000",
      date: todayIso,
      competence: month,
    },
  });
  await post("savePortfolio", {
    profile: prof.id,
    month,
    entry: {
      ID: "00000000-0000-0000-0000-000000000001",
      Kind: "deposit",
      Name: "CDB Liquidez Diária",
      Institution: "Banco Aurora",
      Category: "Reserve",
      Date: todayIso,
      Amount: "200000",
    },
  });
  await post("savePortfolio", {
    profile: prof.id,
    month,
    entry: {
      ID: "00000000-0000-0000-0000-000000000002",
      Kind: "goal",
      Name: "Viagem em Família",
      Category: "Assets",
      Date: todayIso,
      Amount: "350000",
      Priority: 1,
    },
  });
}

const VIEWPORTS = [
  { name: "Mobile 360x800", width: 360, height: 800, mobile: true, tablet: false },
  { name: "Mobile 390x844", width: 390, height: 844, mobile: true, tablet: false },
  { name: "Tablet vertical 768x1024", width: 768, height: 1024, mobile: false, tablet: true },
  { name: "Tablet horizontal 1024x768", width: 1024, height: 768, mobile: false, tablet: true },
  { name: "Desktop 1280x800", width: 1280, height: 800, mobile: false, tablet: false },
  { name: "Desktop 1920x1080", width: 1920, height: 1080, mobile: false, tablet: false },
];

const PAGES = [
  { label: "Visão geral", mobileLabel: "Início" },
  { label: "Despesas", mobileLabel: "Despesas" },
  { label: "Investimentos", mobileLabel: "Investimentos" },
  { label: "Movimentações", mobileLabel: "Movimentações" },
  { label: "Configurações", mobileLabel: "Ajustes" },
];

let server;
let browser;
try {
  if (!process.env.ALECE_TEST_BINARY) {
    execFileSync("go", ["build", "-o", binaryPath, "./cmd/server"], {
      cwd: repoRoot,
      stdio: "inherit",
    });
  }

  server = spawn(
    binaryPath,
    ["-addr", `127.0.0.1:${port}`, "-data-dir", dataDir],
    { cwd: repoRoot, windowsHide: true, stdio: "pipe" },
  );
  await waitForHealth(baseUrl);

  browser = await launchBrowser();
  const context = await browser.newContext();
  const page = await context.newPage();
  page.setDefaultTimeout(6000);

  const pageErrors = [];
  const serverErrors = [];
  page.on("pageerror", (err) => {
    console.error("[pageerror]", err);
    pageErrors.push(String(err));
  });
  page.on("console", (msg) => {
    if (msg.type() === "error") console.error("[console.error]", msg.text());
  });
  page.on("response", (res) => {
    if (res.status() >= 500) serverErrors.push(`${res.status()} ${res.url()}`);
  });

  // 1. Validar manifesto PWA e tela de acesso em mobile (360x800) e desktop (1280x800)
  const manifestRes = await page.request.get(`${baseUrl}/manifest.webmanifest`);
  assert.equal(manifestRes.status(), 200, "manifest.webmanifest deve retornar 200");
  assert.match(
    manifestRes.headers()["content-type"] || "",
    /application\/manifest\+json/i,
  );
  const swRes = await page.request.get(`${baseUrl}/sw.js`);
  assert.equal(swRes.status(), 200, "sw.js deve retornar 200");

  for (const vp of [VIEWPORTS[0], VIEWPORTS[4]]) {
    await page.setViewportSize({ width: vp.width, height: vp.height });
    await page.goto(baseUrl, { waitUntil: "domcontentloaded" });
    await page.locator("main.access").waitFor();
    const overflow = await page.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      innerWidth: window.innerWidth,
    }));
    assert.ok(
      overflow.scrollWidth <= overflow.innerWidth,
      `Overflow horizontal na tela de acesso em ${vp.name}: scrollWidth=${overflow.scrollWidth} > innerWidth=${overflow.innerWidth}`,
    );
  }

  // 2. Semear dados sintéticos e carregar o workspace autenticado
  await seedSyntheticData(page);
  await page.goto(baseUrl, { waitUntil: "domcontentloaded" });
  // Fechar diálogo de códigos de recuperação se exibido após bootstrap
  const guardei = page.getByRole("button", { name: "Já guardei" });
  if (await guardei.isVisible().catch(() => false)) {
    await guardei.click();
  }
  await page.locator(".sidebar-shell").waitFor();

  // 3. Verificar todos os 6 viewports e 5 telas principais
  let checksPassed = 0;
  for (const vp of VIEWPORTS) {
    await page.setViewportSize({ width: vp.width, height: vp.height });
    await page.waitForTimeout(150);

    // Garantir visibilidade correta da bottom nav (< 768px apenas)
    const bottomNavVisible = await page.locator(".mobile-bottom-nav").isVisible();
    assert.equal(
      bottomNavVisible,
      vp.mobile,
      `Barra inferior mobile em ${vp.name}: esperado=${vp.mobile}, obtido=${bottomNavVisible}`,
    );

    // Garantir rail lateral compacto automático em tablet (768-1180px)
    if (vp.tablet) {
      const isRail = await page.locator(".sidebar-shell.is-rail").count();
      assert.equal(
        isRail,
        1,
        `Rail lateral compacto esperado automaticamente em ${vp.name}`,
      );
    }

    for (const target of PAGES) {
      if (vp.mobile) {
        const btn = page
          .locator(".mobile-bottom-nav button")
          .filter({ hasText: target.mobileLabel })
          .first();
        await btn.click();
      } else if (target.label === "Configurações") {
        // Abre menu do usuário e entra em Configurações
        await page.locator(".sidebar-footer .sidebar-menu").last().locator("button.menu-trigger").click();
        await page.locator("#user-popover").getByRole("button", { name: "Configurações" }).click();
      } else {
        // Se estiver em Configurações, volta para o menu principal primeiro
        const backBtn = page.locator("#main-nav button[aria-label='Voltar']");
        if (await backBtn.isVisible().catch(() => false)) {
          await backBtn.click();
        }
        await page.locator(`#main-nav button[aria-label='${target.label}']`).click();
      }

      await page.waitForTimeout(140);

      const layout = await page.evaluate(() => {
        const scrollWidth = document.documentElement.scrollWidth;
        const innerWidth = window.innerWidth;
        const overflowingTables = [];
        for (const wrap of document.querySelectorAll(".table-wrap")) {
          const rect = wrap.getBoundingClientRect();
          if (rect.width > 0 && rect.right > innerWidth + 1.5) {
            overflowingTables.push({
              right: Math.round(rect.right),
              innerWidth,
              cls: wrap.className,
            });
          }
        }
        return { scrollWidth, innerWidth, overflowingTables };
      });

      assert.ok(
        layout.scrollWidth <= layout.innerWidth,
        `Overflow horizontal em ${vp.name} › ${target.label}: scrollWidth=${layout.scrollWidth} > innerWidth=${layout.innerWidth}`,
      );
      if (vp.mobile) {
        assert.equal(
          layout.overflowingTables.length,
          0,
          `Tabela cortada/excedendo viewport em ${vp.name} › ${target.label}: ${JSON.stringify(layout.overflowingTables)}`,
        );
      }
      checksPassed++;
    }

    // Voltar para Visão geral antes de trocar de viewport (para não ficar em Configurações)
    if (vp.mobile) {
      await page.locator(".mobile-bottom-nav button").first().click();
    } else {
      const backBtn = page.locator("#main-nav button[aria-label='Voltar']");
      if (await backBtn.isVisible().catch(() => false)) {
        await backBtn.click();
      }
    }
  }

  // 4. Validar atualização dinâmica de <meta name="theme-color"> nos modos Claro e Escuro
  await page.setViewportSize({ width: 390, height: 844 });
  await page.locator(".mobile-bottom-nav button").filter({ hasText: "Ajustes" }).click();
  await page.getByRole("button", { name: "Escuro" }).click();
  assert.equal(
    await page.locator('meta[name="theme-color"]').getAttribute("content"),
    "#111214",
    "theme-color deve mudar para #111214 no tema Escuro",
  );
  await page.getByRole("button", { name: "Claro" }).click();
  assert.equal(
    await page.locator('meta[name="theme-color"]').getAttribute("content"),
    "#f8faf9",
    "theme-color deve mudar para #f8faf9 no tema Claro",
  );

  assert.equal(pageErrors.length, 0, `Erros de página detectados: ${pageErrors.join("; ")}`);
  assert.equal(serverErrors.length, 0, `Respostas 5xx detectadas: ${serverErrors.join("; ")}`);

  console.log(
    `E2E responsivo OK: ${VIEWPORTS.length} viewports × ${PAGES.length} telas (${checksPassed} verificações sem overflow horizontal), bottom nav, rail tablet, PWA manifest/sw e theme-color dinâmico validados.`,
  );
} finally {
  await browser?.close().catch(() => {});
  if (server && server.exitCode === null) {
    const exited = new Promise((r) => server.once("exit", r));
    server.kill();
    await Promise.race([exited, new Promise((r) => setTimeout(r, 2500))]);
  }
  try {
    rmSync(tempDir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
  } catch {
    // ignore locked temp file handle on Windows shutdown
  }
}

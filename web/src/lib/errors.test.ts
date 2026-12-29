import { describe, expect, it } from "vitest";
import { AppError, describeError } from "./errors";

describe("describeError", () => {
  it("traduz erro cru de rede (Failed to fetch) para PT-BR amigável sem expor texto cru no título", () => {
    const res = describeError(new TypeError("Failed to fetch"));
    expect(res.category).toBe("network");
    expect(res.title).toBe("Não foi possível conectar ao servidor");
    expect(res.title).not.toMatch(/failed to fetch/i);
    expect(res.retryable).toBe(true);
    expect(res.isDenial).toBe(false);
    expect(res.technical).toMatch(/Failed to fetch/);
  });

  it("traduz HTTP 500 cru com causa clara, ação e diagnóstico recolhível", () => {
    const err = new AppError("Internal Server Error", {
      status: 500,
      endpoint: "/api/pay",
    });
    const res = describeError(err);
    expect(res.category).toBe("server");
    expect(res.title).toBe("O servidor não conseguiu concluir a operação");
    expect(res.cause).not.toBe("Internal Server Error");
    expect(res.retryable).toBe(true);
    expect(res.technical).toContain("Rota: /api/pay");
    expect(res.technical).toContain("HTTP: 500");
  });

  it("classifica negações de regra de negócio com isDenial=true", () => {
    const lastAdmin = describeError(
      new AppError("Não é possível remover ou rebaixar o último administrador ativo.", {
        status: 409,
        endpoint: "/api/updateUser",
      }),
    );
    expect(lastAdmin.category).toBe("blocked");
    expect(lastAdmin.isDenial).toBe(true);
    expect(lastAdmin.retryable).toBe(false);

    const blockedNas = describeError(
      new AppError("Conexão bloqueada pelo administrador.", {
        status: 401,
        endpoint: "/api/status",
      }),
    );
    expect(blockedNas.category).toBe("blocked");
    expect(blockedNas.isDenial).toBe(true);

    const perm = describeError(
      new AppError("Sem permissão para esta operação", {
        status: 403,
        endpoint: "/api/expense",
      }),
    );
    expect(perm.category).toBe("permission");
    expect(perm.isDenial).toBe(true);

    const reserve = describeError(
      new Error("A Reserva de emergência não pode ser criada como objetivo manual."),
    );
    expect(reserve.category).toBe("blocked");
    expect(reserve.isDenial).toBe(true);

    const multiInst = describeError(
      new Error("Informe apenas uma instituição por investimento."),
    );
    expect(multiInst.category).toBe("blocked");
    expect(multiInst.isDenial).toBe(true);
  });

  it("oculta tokens Bearer e caminhos locais do detalhe técnico", () => {
    const res = describeError(
      new AppError("Falha com Bearer segredo123 em C:\\Users\\alguem\\dados.db", {
        status: 500,
      }),
    );
    expect(res.technical).not.toContain("segredo123");
    expect(res.technical).not.toContain("C:\\Users\\alguem");
    expect(res.technical).toContain("[oculto]");
    expect(res.technical).toContain("[caminho local]");
  });

  it("mapeia corretamente códigos HTTP 400, 401, 409, 413, 415, 429 e 503", () => {
    const cases = [
      { status: 400, cat: "validation", retry: false },
      { status: 401, cat: "auth", retry: true },
      { status: 409, cat: "conflict", retry: false },
      { status: 413, cat: "file", retry: true },
      { status: 415, cat: "file", retry: true },
      { status: 429, cat: "rate_limit", retry: false },
      { status: 503, cat: "server", retry: true },
    ] as const;
    for (const c of cases) {
      const d = describeError(new AppError("Erro teste", { status: c.status, endpoint: "/api/test" }));
      expect(d.category).toBe(c.cat);
      expect(d.retryable).toBe(c.retry);
      expect(d.title.length).toBeGreaterThan(5);
      expect(d.action.length).toBeGreaterThan(5);
    }
  });
});

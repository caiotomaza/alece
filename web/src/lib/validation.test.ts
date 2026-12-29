import { describe, expect, it } from "vitest";
import {
  MAX_MONEY_CENTS,
  normalizeBRLInput,
  parseMoneyInput,
  validateDateISO,
  validateEmail,
  validateInstallment,
  validateNasUrlInput,
  validatePassword,
  validatePositiveInt,
  validateRequiredText,
  validateSingleInstitution,
  validateUsername,
} from "./validation";

describe("normalizeBRLInput & parseMoneyInput", () => {
  it("aceita formatos BRL comuns e converte para centavos inteiros", () => {
    expect(normalizeBRLInput("R$ 1.250,50")).toBe("1250.50");
    expect(normalizeBRLInput("1.000.000,00")).toBe("1000000.00");
    expect(normalizeBRLInput("−45,90")).toBe("-45.90");

    const ok = parseMoneyInput("R$ 1.250,50");
    expect(ok).toEqual({ ok: true, cents: "125050", value: 125050n });

    const dot = parseMoneyInput("320.5");
    expect(dot).toEqual({ ok: true, cents: "32050", value: 32050n });
  });

  it("rejeita zero, negativos indevidos, mais de 2 casas e overflow", () => {
    expect(parseMoneyInput("0,00").ok).toBe(false);
    expect(parseMoneyInput("0,00", { allowZero: true })).toEqual({
      ok: true,
      cents: "0",
      value: 0n,
    });
    expect(parseMoneyInput("-10,00").ok).toBe(false);
    expect(parseMoneyInput("-10,00", { allowNegative: true })).toEqual({
      ok: true,
      cents: "-1000",
      value: -1000n,
    });
    expect(parseMoneyInput("10,123").ok).toBe(false);
    expect(parseMoneyInput("abc").ok).toBe(false);

    const aboveMax = `${(MAX_MONEY_CENTS / 100n + 1n).toString()},00`;
    expect(parseMoneyInput(aboveMax).ok).toBe(false);
  });
});

describe("validateDateISO", () => {
  it("valida anos bissextos, fevereiro e virada de ano", () => {
    expect(validateDateISO("2028-02-29")).toBe("");
    expect(validateDateISO("2026-02-29")).toMatch(/não existe no calendário/i);
    expect(validateDateISO("2026-04-31")).toMatch(/não existe no calendário/i);
    expect(validateDateISO("2026-12-31")).toBe("");
    expect(validateDateISO("2027-01-01")).toBe("");
    expect(validateDateISO("1899-12-31")).toMatch(/entre 1900 e 2100/i);
    expect(validateDateISO("2026-05-10", { maxDate: "2026-05-09" })).toMatch(
      /posterior/i,
    );
    expect(validateDateISO("2026-05-01", { minDate: "2026-05-02" })).toMatch(
      /anterior/i,
    );
  });
});

describe("demais validadores de campo", () => {
  it("valida texto obrigatório, e-mail, usuário e senha", () => {
    expect(validateRequiredText("   ", "o nome")).toMatch(/Informe o nome/i);
    expect(validateRequiredText("a".repeat(91), "o nome", { max: 90 })).toMatch(
      /máximo 90/i,
    );
    expect(validateEmail("pessoa@exemplo.com")).toBe("");
    expect(validateEmail("invalido")).toMatch(/e-mail válido/i);
    expect(validateUsername("joao.silva")).toBe("");
    expect(validateUsername("joao@silva")).toMatch(/não pode conter @/i);
    expect(validateUsername("joao silva")).toMatch(/espaços/i);
    expect(validatePassword("1234567")).toMatch(/pelo menos 8/i);
    expect(validatePassword("12345678")).toBe("");
  });

  it("valida inteiros positivos, parcelas, instituição única e URL de NAS", () => {
    expect(validatePositiveInt("15", "o dia", 1, 31)).toBe("");
    expect(validatePositiveInt("32", "o dia", 1, 31)).toMatch(/entre 1 e 31/i);
    expect(validatePositiveInt("3.5", "o dia", 1, 31)).toMatch(/inteiro/i);

    expect(validateInstallment("2/6")).toBe("");
    expect(validateInstallment("7/6")).toMatch(/não pode ser maior/i);
    expect(validateInstallment("0/6")).toMatch(/formato 2\/6/i);

    expect(validateSingleInstitution("Nubank")).toBe("");
    expect(validateSingleInstitution("Nubank, Inter")).toMatch(
      /apenas uma instituição/i,
    );
    expect(validateSingleInstitution("Nubank; XP")).toMatch(
      /apenas uma instituição/i,
    );

    expect(validateNasUrlInput("192.168.1.10:19761")).toBe("");
    expect(validateNasUrlInput("https://nas.local")).toBe("");
    expect(validateNasUrlInput("")).toMatch(/servidor NAS/i);
  });

  it("cobre casos de borda extras de moedas, datas bissextas e URLs inválidas", () => {
    // 1900 não é bissexto; 2000 é bissexto
    expect(validateDateISO("1900-02-29")).toMatch(/não existe no calendário/i);
    expect(validateDateISO("2000-02-29")).toBe("");
    // Espaços NBSP e sinais
    expect(parseMoneyInput("R$\u00a09.876,54")).toEqual({
      ok: true,
      cents: "987654",
      value: 987654n,
    });
    expect(parseMoneyInput("−12,30", { allowNegative: true })).toEqual({
      ok: true,
      cents: "-1230",
      value: -1230n,
    });
    // Parcelas limítrofes
    expect(validateInstallment("1/1")).toBe("");
    expect(validateInstallment("12/12")).toBe("");
    expect(validateInstallment("a/b")).toMatch(/formato 2\/6/i);
    // Esquema perigoso na URL NAS
    expect(validateNasUrlInput("javascript:alert(1)")).not.toBe("");
  });
});

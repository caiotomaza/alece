/**
 * Validação centralizada de formulários e entradas do ALECE.
 * Mantém valores monetários em centavos inteiros (BigInt) e datas civis reais (ISO YYYY-MM-DD).
 */

export const MAX_MONEY_CENTS = 999_999_999_999n; // R$ 9.999.999.999,99
export const MIN_VALID_YEAR = 1900;
export const MAX_VALID_YEAR = 2100;

export type FieldErrors = Record<string, string>;

export type MoneyParseOptions = {
  allowZero?: boolean;
  allowNegative?: boolean;
  required?: boolean;
  maxCents?: bigint;
  label?: string;
};

export type MoneyParseResult =
  | { ok: true; cents: string; value: bigint }
  | { ok: false; error: string };

/**
 * Normaliza entradas BRL comuns:
 * - "1250,50" -> "1250.50"
 * - "1.250,50" -> "1250.50"
 * - "R$ 1.250,50" -> "1250.50"
 * - "1250.50" -> "1250.50"
 * - "−50,00" ou "-50,00" -> "-50.00"
 */
export function normalizeBRLInput(raw: string): string {
  let cleaned = String(raw ?? "")
    .trim()
    .replace(/^[R$r$\s]+/, "")
    .replace(/\u2212/g, "-")
    .replace(/\s+/g, "");

  if (!cleaned) return "";

  const hasComma = cleaned.includes(",");
  const hasDot = cleaned.includes(".");

  if (hasComma && hasDot) {
    // Formato brasileiro com separador de milhar (ex.: 1.250,50)
    const lastComma = cleaned.lastIndexOf(",");
    const lastDot = cleaned.lastIndexOf(".");
    if (lastComma > lastDot) {
      cleaned = cleaned.replaceAll(".", "").replace(",", ".");
    } else {
      // Formato US (ex.: 1,250.50)
      cleaned = cleaned.replaceAll(",", "");
    }
  } else if (hasComma) {
    cleaned = cleaned.replace(",", ".");
  } else if (hasDot) {
    // Se houver múltiplos pontos (ex.: 1.250.000), trata como milhar.
    const dots = cleaned.split(".");
    if (dots.length > 2) {
      const allThousandGroups = dots.slice(1).every((part) => part.length === 3);
      if (allThousandGroups) {
        cleaned = dots.join("");
      }
    }
  }

  return cleaned;
}

export function parseMoneyInput(
  raw: string,
  opts: MoneyParseOptions = {},
): MoneyParseResult {
  const {
    allowZero = false,
    allowNegative = false,
    required = true,
    maxCents = MAX_MONEY_CENTS,
    label = "valor",
  } = opts;

  const trimmed = String(raw ?? "").trim();
  if (!trimmed) {
    if (!required) return { ok: true, cents: "0", value: 0n };
    return { ok: false, error: `Informe um ${label} em reais.` };
  }

  const normalized = normalizeBRLInput(trimmed);
  if (!/^-?\d+(\.\d{1,2})?$/.test(normalized)) {
    return {
      ok: false,
      error: "Use um valor válido em reais, como 1250,50 (no máximo duas casas decimais).",
    };
  }

  const negative = normalized.startsWith("-");
  const unsigned = negative ? normalized.slice(1) : normalized;
  const [units, part = ""] = unsigned.split(".");
  let amount: bigint;
  try {
    const abs = BigInt(units + part.padEnd(2, "0"));
    amount = negative ? -abs : abs;
  } catch {
    return { ok: false, error: "O valor informado não pôde ser interpretado." };
  }

  if (!allowNegative && amount < 0n) {
    return { ok: false, error: `O ${label} não pode ser negativo.` };
  }
  if (!allowZero && amount === 0n) {
    return { ok: false, error: `O ${label} precisa ser maior que zero.` };
  }
  const absVal = amount < 0n ? -amount : amount;
  if (absVal > maxCents) {
    return {
      ok: false,
      error: "O valor informado excede o limite máximo suportado pelo sistema.",
    };
  }

  return { ok: true, cents: amount.toString(), value: amount };
}

export type DateValidateOptions = {
  required?: boolean;
  label?: string;
  minDate?: string;
  maxDate?: string;
};

export function validateDateISO(
  raw: string,
  opts: DateValidateOptions = {},
): string {
  const { required = true, label = "data", minDate, maxDate } = opts;
  const value = String(raw ?? "").trim();
  if (!value) {
    return required ? `Informe a ${label}.` : "";
  }
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  if (!match) {
    return `Informe uma ${label} válida no formato AAAA-MM-DD.`;
  }
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  if (year < MIN_VALID_YEAR || year > MAX_VALID_YEAR) {
    return `O ano da ${label} precisa estar entre ${MIN_VALID_YEAR} e ${MAX_VALID_YEAR}.`;
  }
  if (month < 1 || month > 12) {
    return `O mês informado na ${label} não existe.`;
  }
  const check = new Date(Date.UTC(year, month - 1, day));
  if (
    check.getUTCFullYear() !== year ||
    check.getUTCMonth() !== month - 1 ||
    check.getUTCDate() !== day
  ) {
    return `A ${label} informada não existe no calendário (verifique o dia do mês).`;
  }
  if (minDate && value < minDate) {
    return `A ${label} não pode ser anterior a ${formatBrDateSafe(minDate)}.`;
  }
  if (maxDate && value > maxDate) {
    return `A ${label} não pode ser posterior a ${formatBrDateSafe(maxDate)}.`;
  }
  return "";
}

function formatBrDateSafe(iso: string): string {
  return /^\d{4}-\d{2}-\d{2}$/.test(iso)
    ? `${iso.slice(8, 10)}/${iso.slice(5, 7)}/${iso.slice(0, 4)}`
    : iso;
}

export function validateRequiredText(
  raw: string,
  label: string,
  opts: { min?: number; max?: number } = {},
): string {
  const { min = 1, max = 120 } = opts;
  const trimmed = String(raw ?? "").trim();
  if (!trimmed) return `Informe ${label}.`;
  if (trimmed.length < min) {
    return `${capitalize(label)} precisa ter pelo menos ${min} caracteres.`;
  }
  if (trimmed.length > max) {
    return `${capitalize(label)} pode ter no máximo ${max} caracteres.`;
  }
  return "";
}

export function validateEmail(raw: string, required = true): string {
  const trimmed = String(raw ?? "").trim();
  if (!trimmed) return required ? "Informe o e-mail." : "";
  if (trimmed.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(trimmed)) {
    return "Informe um endereço de e-mail válido (ex.: nome@dominio.com).";
  }
  return "";
}

export function validateUsername(raw: string): string {
  const trimmed = String(raw ?? "").trim();
  if (!trimmed) return "Informe o nome de usuário.";
  if (trimmed.includes("@")) {
    return "O nome de usuário não pode conter @ (esse símbolo é reservado para e-mail).";
  }
  if (/\s/.test(trimmed)) {
    return "O nome de usuário não pode conter espaços.";
  }
  if (trimmed.length < 2 || trimmed.length > 64) {
    return "O nome de usuário precisa ter entre 2 e 64 caracteres.";
  }
  return "";
}

export function validatePassword(raw: string, opts: { required?: boolean; minLength?: number } = {}): string {
  const { required = true, minLength = 8 } = opts;
  const val = String(raw ?? "");
  if (!val) return required ? "Informe a senha." : "";
  if (val.length < minLength) {
    return `A senha precisa ter pelo menos ${minLength} caracteres.`;
  }
  if (val.length > 256) {
    return "A senha excede o limite de 256 caracteres.";
  }
  return "";
}

export function validatePositiveInt(
  raw: unknown,
  label: string,
  min: number,
  max: number,
  required = true,
): string {
  const str = String(raw ?? "").trim();
  if (!str) return required ? `Informe ${label}.` : "";
  if (!/^\d+$/.test(str)) {
    return `${capitalize(label)} deve ser um número inteiro.`;
  }
  const n = Number(str);
  if (!Number.isSafeInteger(n) || n < min || n > max) {
    return `${capitalize(label)} deve ficar entre ${min} e ${max}.`;
  }
  return "";
}

export function validateInstallment(raw: string): string {
  const trimmed = String(raw ?? "").trim();
  if (!trimmed) return "";
  if (trimmed.length > 16) {
    return "A parcela pode ter no máximo 16 caracteres.";
  }
  const match = /^([1-9]\d*)(?:\/([1-9]\d*))?$/.exec(trimmed);
  if (!match) {
    return "Use o formato 2/6 ou um número inteiro positivo.";
  }
  const current = Number(match[1]);
  const total = match[2] ? Number(match[2]) : null;
  if (total !== null && current > total) {
    return "A parcela atual não pode ser maior que o total de parcelas.";
  }
  if (current > 240 || (total !== null && total > 240)) {
    return "O número de parcelas excede o limite suportado (240).";
  }
  return "";
}

export function validateSingleInstitution(raw: string): string {
  const trimmed = String(raw ?? "").trim();
  if (!trimmed) return "Informe a instituição financeira.";
  if (trimmed.length > 90) {
    return "O nome da instituição pode ter no máximo 90 caracteres.";
  }
  if (/[,;+|]/.test(trimmed)) {
    return "Informe apenas uma instituição por investimento. Para outra instituição, crie um registro separado.";
  }
  return "";
}

export function validateNasUrlInput(raw: string): string {
  const trimmed = String(raw ?? "").trim();
  if (!trimmed) return "Informe o endereço do servidor NAS (ex.: 192.168.1.10:19761).";
  const withScheme = /^https?:\/\//i.test(trimmed) ? trimmed : "http://" + trimmed;
  try {
    const parsed = new URL(withScheme);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return "Use um endereço HTTP ou HTTPS válido.";
    }
    if (!parsed.hostname) {
      return "Informe o IP ou domínio do servidor NAS.";
    }
    return "";
  } catch {
    return "Endereço inválido. Exemplo aceito: 192.168.1.10:19761 ou https://nas.local.";
  }
}

export function hasFieldErrors(errors: FieldErrors): boolean {
  return Object.values(errors).some(Boolean);
}

export function focusFirstInvalidField(root: ParentNode | null | undefined): void {
  if (!root) return;
  const el = root.querySelector<HTMLElement>(
    '[aria-invalid="true"], .is-invalid input, .is-invalid button',
  );
  el?.focus({ preventScroll: false });
}

function capitalize(text: string): string {
  return text ? text.charAt(0).toUpperCase() + text.slice(1) : text;
}

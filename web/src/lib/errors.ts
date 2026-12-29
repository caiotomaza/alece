/**
 * Classificador de erros amigáveis em português brasileiro natural para o ALECE.
 * Converte falhas de rede, permissão, bloqueio, conflito, arquivo e validação
 * em estrutura clara: o que aconteceu, causa provável, como resolver e detalhe técnico.
 */

export type ErrorCategory =
  | "network"
  | "timeout"
  | "auth"
  | "permission"
  | "blocked"
  | "validation"
  | "conflict"
  | "file"
  | "rate_limit"
  | "server"
  | "unknown";

export type DetailedError = {
  category: ErrorCategory;
  title: string;
  cause: string;
  action: string;
  technical: string;
  retryable: boolean;
  isDenial: boolean;
};

export class AppError extends Error {
  status?: number;
  code?: string;
  endpoint?: string;
  rawMessage: string;
  isNetwork: boolean;
  isTimeout: boolean;

  constructor(
    message: string,
    opts: {
      status?: number;
      code?: string;
      endpoint?: string;
      rawMessage?: string;
      isNetwork?: boolean;
      isTimeout?: boolean;
    } = {},
  ) {
    super(message);
    this.name = "AppError";
    this.status = opts.status;
    this.code = opts.code;
    this.endpoint = opts.endpoint;
    this.rawMessage = opts.rawMessage ?? message;
    this.isNetwork = Boolean(opts.isNetwork);
    this.isTimeout = Boolean(opts.isTimeout);
  }
}

function sanitizeTechnical(raw: string, status?: number, endpoint?: string): string {
  const parts: string[] = [];
  if (endpoint) parts.push(`Rota: ${endpoint}`);
  if (status) parts.push(`HTTP: ${status}`);
  const clean = String(raw || "")
    .replace(/Bearer\s+[A-Za-z0-9._~+/-]+=*/gi, "Bearer [oculto]")
    .replace(/([A-Za-z]:\\[^\s"']+|\/(?:home|Users|var|tmp|opt|data)\/[^\s"']+)/g, "[caminho local]")
    .trim();
  if (clean) parts.push(`Mensagem: ${clean.slice(0, 320)}`);
  parts.push(`Horário: ${new Date().toISOString()}`);
  return parts.join("\n");
}

function extractRaw(input: unknown): {
  raw: string;
  status?: number;
  endpoint?: string;
  isNetwork: boolean;
  isTimeout: boolean;
} {
  if (input instanceof AppError) {
    return {
      raw: input.rawMessage || input.message,
      status: input.status,
      endpoint: input.endpoint,
      isNetwork: input.isNetwork,
      isTimeout: input.isTimeout,
    };
  }
  if (input instanceof Error) {
    const msg = input.message || "";
    const isNetwork =
      input.name === "TypeError" &&
      /failed to fetch|networkerror|load failed|network request failed|fetch/i.test(msg);
    const isTimeout =
      input.name === "TimeoutError" || /timed?\s*out|tempo limite/i.test(msg);
    return { raw: msg, isNetwork, isTimeout };
  }
  const str = String(input ?? "").trim();
  const isNetwork = /failed to fetch|networkerror|load failed|econnrefused|err_connection/i.test(str);
  const isTimeout = /timed?\s*out|tempo limite/i.test(str);
  return { raw: str, isNetwork, isTimeout };
}

export function describeError(
  input: unknown,
  context?: { endpoint?: string; status?: number },
): DetailedError {
  if (!input) {
    return {
      category: "unknown",
      title: "Algo não saiu como esperado",
      cause: "Não foi possível concluir a operação agora.",
      action: "Tente novamente em instantes.",
      technical: sanitizeTechnical("Erro sem detalhes", context?.status, context?.endpoint),
      retryable: true,
      isDenial: false,
    };
  }

  const info = extractRaw(input);
  const raw = info.raw.trim();
  const low = raw.toLowerCase();
  const status = info.status ?? context?.status;
  const endpoint = info.endpoint ?? context?.endpoint;
  const technical = sanitizeTechnical(raw || "Sem mensagem adicional", status, endpoint);

  // 1. Offline / falha de rede / NAS inacessível
  if (
    info.isNetwork ||
    /não foi possível conectar ao servidor|failed to fetch|networkerror|load failed|econnrefused|err_network|offline/i.test(
      raw,
    )
  ) {
    return {
      category: "network",
      title: "Não foi possível conectar ao servidor",
      cause:
        "O servidor do ALECE não respondeu ou a conexão de rede foi interrompida.",
      action:
        "Confira se o computador ou servidor NAS está ligado na mesma rede e tente novamente.",
      technical,
      retryable: true,
      isDenial: false,
    };
  }

  // 2. Timeout
  if (info.isTimeout || status === 504 || status === 408) {
    return {
      category: "timeout",
      title: "A operação demorou mais que o esperado",
      cause:
        "O servidor não respondeu dentro do prazo normal. Isso costuma ocorrer em arquivos grandes ou rede instável.",
      action:
        "Aguarde alguns segundos e tente novamente. Antes de repetir um pagamento, confira em Movimentações se ele já foi registrado.",
      technical,
      retryable: true,
      isDenial: false,
    };
  }

  // 3. Rate limit (429)
  if (status === 429 || /muitas tentativas|aguarde 15 minutos/i.test(low)) {
    return {
      category: "rate_limit",
      title: "Acesso pausado temporariamente por segurança",
      cause:
        "Houve várias tentativas inválidas seguidas para esta conta.",
      action:
        "Aguarde 15 minutos antes de tentar novamente e confira os dados digitados.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  // 4. Sessão bloqueada no NAS / 401 / credenciais
  if (
    /conexão bloqueada|sessão bloqueada|bloquead[oa] pelo administrador/i.test(low)
  ) {
    return {
      category: "blocked",
      title: "Conexão bloqueada no servidor",
      cause:
        "Um administrador bloqueou a sessão deste dispositivo nas configurações de hospedagem.",
      action:
        "Peça ao administrador para liberar o acesso em Configurações → Hospedagem ou entre novamente após o desbloqueio.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (
    status === 401 ||
    /confira suas credenciais|e-mail ou código inválido|entre novamente|sessão necessária|não autorizado/i.test(
      low,
    )
  ) {
    const isRecovery = /código/i.test(low);
    const isLogin = endpoint?.endsWith("/login") || endpoint?.endsWith("/selfPassword");
    return {
      category: "auth",
      title: isRecovery
        ? "E-mail ou código de recuperação inválido"
        : isLogin
          ? "Usuário ou senha incorretos"
          : "Sua sessão expirou ou foi encerrada",
      cause: isRecovery
        ? "O e-mail não corresponde à conta ou o código já foi utilizado."
        : isLogin
          ? "Os dados informados não conferem ou a sessão deste dispositivo foi bloqueada."
          : "Por segurança, o acesso anterior deixou de ser válido neste dispositivo.",
      action: isRecovery
        ? "Confira o e-mail e tente outro código ainda não usado."
        : isLogin
          ? "Revise os dados digitados e tente novamente. Se esqueceu a senha, use a recuperação por código."
          : "Entre novamente com seu usuário e senha para continuar.",
      technical,
      retryable: !isRecovery,
      isDenial: true,
    };
  }

  // 5. Bloqueios de regra de negócio específicos (negação clara)
  if (/último administrador|ultimo administrador/i.test(low)) {
    return {
      category: "blocked",
      title: "Não é possível remover ou rebaixar o último administrador",
      cause:
        "A instalação precisa manter pelo menos uma conta de administrador ativa para gerenciar perfis, backups e acessos.",
      action:
        "Promova outra conta para administrador antes de alterar ou desativar esta.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (/último perfil|ultimo perfil/i.test(low)) {
    return {
      category: "blocked",
      title: "Não é possível arquivar o último perfil ativo",
      cause:
        "O ALECE precisa de ao menos um perfil financeiro ativo para registrar contas e movimentações.",
      action:
        "Crie um novo perfil financeiro antes de arquivar este.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (/reserva de emergência.*manual|categoria reserva/i.test(low)) {
    return {
      category: "blocked",
      title: "A Reserva de emergência é calculada automaticamente",
      cause:
        "O objetivo de Reserva de emergência usa os meses de cobertura e os gastos essenciais do perfil, evitando metas duplicadas.",
      action:
        "Para ajustar essa meta, edite os meses de cobertura direto na linha Reserva de emergência em Investimentos.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (/apenas uma instituição/i.test(low)) {
    return {
      category: "blocked",
      title: "Use apenas uma instituição por investimento",
      cause:
        "Cada investimento agrupa aportes por nome, instituição e categoria. Misturar instituições no mesmo cadastro distorce saldos líquidos e histórico.",
      action:
        "Informe uma única instituição neste cadastro e crie um segundo registro se possuir aplicações em outro banco ou corretora.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (/saldo insuficiente/i.test(low)) {
    return {
      category: "blocked",
      title: "Saldo insuficiente na conta selecionada",
      cause:
        "O valor informado ultrapassa o saldo disponível nessa conta na data escolhida.",
      action:
        "Escolha outra conta, divida o pagamento usando uma segunda conta ou atualize os saldos antes de confirmar.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (/saldo conhecido|saldo não informado/i.test(low)) {
    return {
      category: "blocked",
      title: "A conta escolhida não tem saldo informado",
      cause:
        "Para evitar distorções financeiras, o ALECE não debita contas cujo saldo inicial ainda é desconhecido.",
      action:
        "Informe o saldo dessa conta em Visão geral → Ver saldos ou escolha outra conta com saldo disponível.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  if (/já está quitad[ao]|já paga/i.test(low)) {
    return {
      category: "conflict",
      title: "Este item já foi pago",
      cause:
        "O pagamento já estava registrado e o sistema bloqueou uma nova baixa para evitar débito duplicado.",
      action:
        "Atualize a tela para conferir o comprovante ou estorne o pagamento anterior se precisar corrigi-lo.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  // 6. Permissão negada (403)
  if (
    status === 403 ||
    /sem permissão|sem acesso|somente visualização|não tem permissão/i.test(low)
  ) {
    return {
      category: "permission",
      title: "Ação bloqueada pelo seu nível de acesso",
      cause:
        "Sua conta tem acesso restrito para esta operação (somente visualização ou área exclusiva de administradores).",
      action:
        "Peça a um administrador para ajustar suas permissões em Configurações → Perfis.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  // 7. Conflito (409)
  if (
    status === 409 ||
    /conflito|já existe|dados diferentes|duplicad/i.test(low)
  ) {
    return {
      category: "conflict",
      title: "Conflito com um registro já existente",
      cause:
        raw ||
        "Outro registro já usa esses mesmos dados ou a operação já foi gravada com valores diferentes.",
      action:
        "Atualize a tela para conferir os dados atuais e ajuste os campos antes de salvar novamente.",
      technical,
      retryable: false,
      isDenial: true,
    };
  }

  // 8. Erros de arquivo / upload / backup / PDF (413 / 415 / backup)
  if (
    status === 413 ||
    status === 415 ||
    /backup|arquivo|zip|imagem|png|jpeg|pdf|decodificar|corrompido|limite de tamanho|excede o limite/i.test(
      low,
    )
  ) {
    return {
      category: "file",
      title:
        status === 413
          ? "O arquivo enviado é grande demais"
          : status === 415
            ? "Formato de arquivo não aceito"
            : "Não foi possível processar o arquivo",
      cause:
        raw ||
        "O arquivo pode estar corrompido, protegido por senha, acima do tamanho permitido ou em um formato incompatível.",
      action:
        "Confira o formato e o tamanho permitidos, baixe o arquivo novamente na origem e tente outra vez.",
      technical,
      retryable: true,
      isDenial: false,
    };
  }

  // 9. Erros de servidor (5xx)
  if (status && status >= 500) {
    return {
      category: "server",
      title:
        status === 503
          ? "Serviço temporariamente indisponível"
          : "O servidor não conseguiu concluir a operação",
      cause:
        raw && !/^internal server error$|^500$/i.test(raw)
          ? raw
          : "Houve uma falha interna ao processar ou gravar os dados.",
      action:
        "Tente novamente em alguns instantes. Se continuar falhando, copie os detalhes técnicos abaixo para diagnóstico.",
      technical,
      retryable: true,
      isDenial: false,
    };
  }

  // 10. Validação / 400 / 422 / erro amigável já descrito
  const cleanTitle =
    raw && !/^\d{3}$/.test(raw)
      ? raw
      : "Não foi possível concluir com os dados informados";
  return {
    category: "validation",
    title: cleanTitle,
    cause:
      "Algum campo obrigatório, valor monetário, data ou seleção não passou na conferência do sistema.",
    action:
      "Revise os campos destacados no formulário e tente salvar novamente.",
    technical,
    retryable: false,
    isDenial: false,
  };
}

export type ConnectionMode = "local" | "nas";

export type ConnectionConfig = {
  mode: ConnectionMode;
  nasUrl: string;
  nasToken: string;
};

const STORAGE_KEY = "alece_connection_v1";

let nativeFetchRef: typeof window.fetch | null = null;
let interceptorInstalled = false;

export function isDesktopClient(): boolean {
  if (typeof window === "undefined") return false;
  const w = window as unknown as {
    runtime?: unknown;
    go?: unknown;
  };
  if (w.runtime || w.go) return true;
  const host = (window.location?.hostname || "").toLowerCase();
  return host === "wails.localhost";
}

export function normalizeApiUrl(raw: string): string {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  const withScheme = /^https?:\/\//i.test(trimmed) ? trimmed : "http://" + trimmed;
  try {
    const parsed = new URL(withScheme);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return "";
    return parsed.origin + parsed.pathname.replace(/\/+$/, "");
  } catch {
    return "";
  }
}

export function loadConnectionConfig(): ConnectionConfig {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<ConnectionConfig>;
      const mode: ConnectionMode = parsed.mode === "nas" ? "nas" : "local";
      return {
        mode,
        nasUrl: normalizeApiUrl(parsed.nasUrl || ""),
        nasToken: String(parsed.nasToken || ""),
      };
    }
  } catch {
    // ignore storage errors
  }
  return { mode: "local", nasUrl: "", nasToken: "" };
}

export function saveConnectionConfig(cfg: Partial<ConnectionConfig>): ConnectionConfig {
  const current = loadConnectionConfig();
  const next: ConnectionConfig = {
    mode: cfg.mode === "nas" ? "nas" : cfg.mode === "local" ? "local" : current.mode,
    nasUrl: cfg.nasUrl !== undefined ? normalizeApiUrl(cfg.nasUrl) : current.nasUrl,
    nasToken: cfg.nasToken !== undefined ? String(cfg.nasToken || "") : current.nasToken,
  };
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
  } catch {
    // ignore storage errors
  }
  return next;
}

export function setNasSessionToken(token: string): void {
  saveConnectionConfig({ nasToken: token });
}

export function clearNasSessionToken(): void {
  saveConnectionConfig({ nasToken: "" });
}

export function getActiveApiBase(): string {
  if (!isDesktopClient()) return "";
  const cfg = loadConnectionConfig();
  if (cfg.mode === "nas" && cfg.nasUrl) {
    return cfg.nasUrl;
  }
  return "";
}

export function resolveApiUrl(path: string): string {
  const base = getActiveApiBase();
  if (!base) return path;
  if (/^https?:\/\//i.test(path)) return path;
  const cleanPath = path.startsWith("/") ? path : `/${path}`;
  return `${base}${cleanPath}`;
}

export async function testNasConnection(rawUrl: string): Promise<{ ok: boolean; url: string; error?: string }> {
  const normalized = normalizeApiUrl(rawUrl);
  if (!normalized) {
    return { ok: false, url: "", error: "Informe um endereço válido do seu servidor NAS (ex.: 192.168.1.10:8080)." };
  }
  const fetchImpl = nativeFetchRef || window.fetch.bind(window);
  try {
    const res = await fetchImpl(`${normalized}/healthz`, {
      method: "GET",
      mode: "cors",
    });
    if (!res.ok) {
      return { ok: false, url: normalized, error: `Servidor respondeu com status ${res.status}.` };
    }
    const marker = res.headers.get("X-Alece");
    if (marker && marker !== "local") {
      return { ok: false, url: normalized, error: "Este endereço não parece ser uma instância do ALECE." };
    }
    return { ok: true, url: normalized };
  } catch {
    return {
      ok: false,
      url: normalized,
      error: "Não foi possível conectar ao servidor NAS. Verifique o endereço e se o ALECE está ativo na rede.",
    };
  }
}

export function installConnectionInterceptor(): void {
  if (typeof window === "undefined" || interceptorInstalled) return;
  interceptorInstalled = true;
  nativeFetchRef = window.fetch.bind(window);

  window.fetch = (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const fetchImpl = nativeFetchRef!;
    const rawUrl =
      typeof input === "string"
        ? input
        : input instanceof URL
          ? input.toString()
          : input.url;

    const isRelativeApi = rawUrl.startsWith("/api/") || rawUrl === "/healthz";
    if (!isRelativeApi || !isDesktopClient()) {
      return fetchImpl(input, init);
    }

    const cfg = loadConnectionConfig();
    if (cfg.mode !== "nas" || !cfg.nasUrl) {
      return fetchImpl(input, init);
    }

    const targetUrl = `${cfg.nasUrl}${rawUrl}`;
    const headers = new Headers(init?.headers || (input instanceof Request ? input.headers : undefined));
    if (cfg.nasToken && !headers.has("Authorization")) {
      headers.set("Authorization", `Bearer ${cfg.nasToken}`);
    }
    if (!headers.has("X-Alece-Client")) {
      headers.set("X-Alece-Client", "desktop");
    }

    const nextInit: RequestInit = {
      ...init,
      headers,
      mode: "cors",
      credentials: "omit",
    };

    if (input instanceof Request) {
      return fetchImpl(new Request(targetUrl, input), nextInit);
    }
    return fetchImpl(targetUrl, nextInit);
  };
}

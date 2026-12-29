import { isDesktopClient, resolveApiUrl } from "./connection";

export const THEME_COLORS = {
  light: "#f8faf9",
  dark: "#111214",
} as const;

export type EffectiveTheme = "light" | "dark";

export function resolveEffectiveTheme(theme: string): EffectiveTheme {
  if (theme === "dark") return "dark";
  if (theme === "light") return "light";
  if (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches
  ) {
    return "dark";
  }
  return "light";
}

export function syncThemeColorMeta(theme: string): EffectiveTheme {
  const effective = resolveEffectiveTheme(theme);
  if (typeof document === "undefined") return effective;

  const color = THEME_COLORS[effective];
  let meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (!meta) {
    meta = document.createElement("meta");
    meta.name = "theme-color";
    document.head.appendChild(meta);
  }
  meta.content = color;

  document.documentElement.style.backgroundColor = color;
  document.documentElement.style.colorScheme = effective;
  return effective;
}

export function shouldRegisterServiceWorker(): boolean {
  if (typeof window === "undefined" || typeof navigator === "undefined") {
    return false;
  }
  if (isDesktopClient()) return false;
  if (!("serviceWorker" in navigator)) return false;

  const protocol = window.location?.protocol || "";
  const host = (window.location?.hostname || "").toLowerCase();
  const isLocal =
    host === "localhost" || host === "127.0.0.1" || host === "[::1]";
  return protocol === "https:" || isLocal;
}

export async function registerPwaServiceWorker(): Promise<ServiceWorkerRegistration | null> {
  if (!shouldRegisterServiceWorker()) return null;

  const doRegister = async (): Promise<ServiceWorkerRegistration | null> => {
    try {
      const reg = await navigator.serviceWorker.register("/sw.js", {
        scope: "/",
        updateViaCache: "none",
      });
      reg.addEventListener("updatefound", () => {
        const next = reg.installing;
        if (!next) return;
        next.addEventListener("statechange", () => {
          if (
            next.state === "installed" &&
            navigator.serviceWorker.controller
          ) {
            next.postMessage({ type: "SKIP_WAITING" });
          }
        });
      });
      return reg;
    } catch {
      return null;
    }
  };

  if (document.readyState === "complete") {
    return doRegister();
  }
  return new Promise((resolve) => {
    window.addEventListener(
      "load",
      () => {
        void doRegister().then(resolve);
      },
      { once: true },
    );
  });
}

export async function checkServerReachable(timeoutMs = 4500): Promise<boolean> {
  if (typeof fetch !== "function") return true;
  const controller =
    typeof AbortController !== "undefined" ? new AbortController() : null;
  const timer =
    controller !== null
      ? setTimeout(() => controller.abort(), timeoutMs)
      : null;
  try {
    const res = await fetch(resolveApiUrl("/healthz"), {
      method: "GET",
      cache: "no-store",
      signal: controller?.signal,
    });
    return res.ok;
  } catch {
    return false;
  } finally {
    if (timer !== null) clearTimeout(timer);
  }
}

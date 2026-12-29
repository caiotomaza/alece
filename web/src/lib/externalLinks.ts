declare global {
  interface Window {
    runtime?: {
      BrowserOpenURL?: (url: string) => void;
    };
  }
}

const EXTERNAL_PROTOCOLS = new Set(["http:", "https:", "mailto:"]);

export function openExternalUrl(rawUrl: string): boolean {
  const trimmed = rawUrl.trim();
  if (!trimmed) return false;
  let parsed: URL;
  try {
    parsed = new URL(trimmed, window.location.href);
  } catch {
    return false;
  }
  if (!EXTERNAL_PROTOCOLS.has(parsed.protocol)) return false;
  if (
    (parsed.protocol === "http:" || parsed.protocol === "https:") &&
    parsed.origin === window.location.origin
  ) {
    return false;
  }

  if (typeof window.runtime?.BrowserOpenURL === "function") {
    window.runtime.BrowserOpenURL(parsed.href);
    return true;
  }
  return false;
}

let externalLinkInterceptorInstalled = false;

export function installExternalLinkInterceptor(): void {
  if (typeof document === "undefined" || externalLinkInterceptorInstalled) return;
  externalLinkInterceptorInstalled = true;
  document.addEventListener(
    "click",
    (event: MouseEvent) => {
      if (event.defaultPrevented) return;
      if (event.button !== 0 && event.button !== 1) return;
      const target = event.target as HTMLElement | null;
      const anchor = target?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!anchor || anchor.hasAttribute("download")) return;
      const href = anchor.getAttribute("href");
      if (!href || href.startsWith("#")) return;
      if (openExternalUrl(href)) {
        event.preventDefault();
        event.stopPropagation();
      }
    },
    true,
  );
}

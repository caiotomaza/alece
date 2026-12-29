import { afterEach, describe, expect, it, vi } from "vitest";
import {
  THEME_COLORS,
  checkServerReachable,
  resolveEffectiveTheme,
  shouldRegisterServiceWorker,
  syncThemeColorMeta,
} from "./pwa";

describe("PWA helpers and runtime guards", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("resolves explicit light, dark and auto themes and updates theme-color meta", () => {
    const meta = { name: "theme-color", content: "" };
    const docStyle = { backgroundColor: "", colorScheme: "" };
    vi.stubGlobal("window", {
      matchMedia: () => ({ matches: true }),
    });
    vi.stubGlobal("document", {
      querySelector: () => meta,
      documentElement: { style: docStyle },
    });

    expect(resolveEffectiveTheme("light")).toBe("light");
    expect(resolveEffectiveTheme("dark")).toBe("dark");
    expect(resolveEffectiveTheme("auto")).toBe("dark");

    syncThemeColorMeta("dark");
    expect(meta.content).toBe(THEME_COLORS.dark);
    expect(docStyle.backgroundColor).toBe(THEME_COLORS.dark);

    syncThemeColorMeta("light");
    expect(meta.content).toBe(THEME_COLORS.light);
    expect(docStyle.backgroundColor).toBe(THEME_COLORS.light);
  });

  it("registers Service Worker only in secure web browsers, never in Wails desktop", () => {
    vi.stubGlobal("navigator", { serviceWorker: {} });

    // Wails runtime object -> blocked
    vi.stubGlobal("window", {
      runtime: {},
      location: { protocol: "https:", hostname: "nas.local" },
    });
    expect(shouldRegisterServiceWorker()).toBe(false);

    // Wails hostname -> blocked
    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "wails.localhost" },
    });
    expect(shouldRegisterServiceWorker()).toBe(false);

    // Insecure LAN HTTP -> blocked (browser SW requires HTTPS or localhost)
    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "192.168.1.50" },
    });
    expect(shouldRegisterServiceWorker()).toBe(false);

    // HTTPS NAS -> allowed
    vi.stubGlobal("window", {
      location: { protocol: "https:", hostname: "finance.example.local" },
    });
    expect(shouldRegisterServiceWorker()).toBe(true);

    // Localhost -> allowed
    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "localhost" },
    });
    expect(shouldRegisterServiceWorker()).toBe(true);
  });

  it("checks server reachability via /healthz without throwing", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(
      new Response('{"status":"ok"}', { status: 200 }),
    );
    expect(await checkServerReachable(1000)).toBe(true);

    vi.spyOn(globalThis, "fetch").mockRejectedValueOnce(
      new TypeError("Failed to fetch"),
    );
    expect(await checkServerReachable(1000)).toBe(false);
  });

  it("creates theme-color meta tag when absent and follows light system preference in auto mode", () => {
    const appended: Array<{ name: string; content: string }> = [];
    const docStyle = { backgroundColor: "", colorScheme: "" };
    vi.stubGlobal("window", {
      matchMedia: () => ({ matches: false }),
    });
    vi.stubGlobal("document", {
      querySelector: () => null,
      createElement: () => ({ name: "", content: "" }),
      head: {
        appendChild: (el: { name: string; content: string }) => {
          appended.push(el);
        },
      },
      documentElement: { style: docStyle },
    });

    const effective = syncThemeColorMeta("auto");
    expect(effective).toBe("light");
    expect(appended).toHaveLength(1);
    expect(appended[0]).toEqual({
      name: "theme-color",
      content: THEME_COLORS.light,
    });
    expect(docStyle.colorScheme).toBe("light");
  });
});

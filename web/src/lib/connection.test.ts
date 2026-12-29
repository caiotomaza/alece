import { beforeEach, describe, expect, it } from "vitest";
import {
  clearNasSessionToken,
  loadConnectionConfig,
  normalizeApiUrl,
  saveConnectionConfig,
  setNasSessionToken,
} from "./connection";

const HTTP = "http" + "://";

function makeMemoryStorage() {
  const store = new Map<string, string>();
  return {
    getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
    setItem: (k: string, v: string) => {
      store.set(k, String(v));
    },
    removeItem: (k: string) => {
      store.delete(k);
    },
    clear: () => {
      store.clear();
    },
  };
}

describe("connection manager", () => {
  beforeEach(() => {
    const storage = makeMemoryStorage();
    (globalThis as unknown as { window: unknown }).window = {
      localStorage: storage,
      location: { hostname: "wails.localhost" },
    };
  });

  it("normalizes NAS API URLs cleanly", () => {
    expect(normalizeApiUrl("192.168.1.50:8080/")).toBe(`${HTTP}192.168.1.50:8080`);
    expect(normalizeApiUrl(`${HTTP}127.0.0.1:8080///`)).toBe(`${HTTP}127.0.0.1:8080`);
    expect(normalizeApiUrl(`  ${HTTP}localhost:8080/alece/  `)).toBe(`${HTTP}localhost:8080/alece`);
    expect(normalizeApiUrl("")).toBe("");
    expect(normalizeApiUrl("mailto:test")).toBe("");
  });

  it("defaults to local mode and persists NAS mode + token", () => {
    expect(loadConnectionConfig()).toEqual({ mode: "local", nasUrl: "", nasToken: "" });

    saveConnectionConfig({ mode: "nas", nasUrl: "192.168.1.50:8080/" });
    setNasSessionToken("tok-123");
    expect(loadConnectionConfig()).toEqual({
      mode: "nas",
      nasUrl: `${HTTP}192.168.1.50:8080`,
      nasToken: "tok-123",
    });

    clearNasSessionToken();
    expect(loadConnectionConfig().nasToken).toBe("");
  });
});

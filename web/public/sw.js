const CACHE_NAME = "alece-shell-v1";

const PRECACHE_URLS = [
  "/",
  "/index.html",
  "/manifest.webmanifest",
  "/favicon.svg",
  "/icons/icon-192.png",
  "/icons/icon-512.png",
  "/icons/apple-touch-icon.png",
];

function isForbiddenPath(pathname) {
  return (
    pathname === "/api" ||
    pathname.startsWith("/api/") ||
    pathname === "/healthz"
  );
}

function isCacheableStaticPath(pathname) {
  if (isForbiddenPath(pathname)) return false;
  return (
    pathname === "/" ||
    pathname === "/index.html" ||
    pathname === "/manifest.webmanifest" ||
    pathname === "/favicon.svg" ||
    pathname.startsWith("/assets/") ||
    pathname.startsWith("/icons/")
  );
}

function isSafeToCache(response) {
  if (!response || !response.ok || response.type !== "basic") return false;
  const cc = (response.headers.get("Cache-Control") || "").toLowerCase();
  if (cc.includes("private")) return false;
  return true;
}

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) =>
        Promise.allSettled(
          PRECACHE_URLS.map((url) =>
            cache.add(new Request(url, { cache: "reload" })),
          ),
        ),
      )
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key !== CACHE_NAME)
            .map((key) => caches.delete(key)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("message", (event) => {
  if (event.data && event.data.type === "SKIP_WAITING") {
    self.skipWaiting();
  }
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  if (request.method !== "GET") return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  // Regra crítica de segurança: nunca interceptar nem cachear /api/* ou /healthz.
  if (isForbiddenPath(url.pathname)) return;

  // Navegação de documento HTML: network-first com fallback seguro para o shell.
  if (request.mode === "navigate") {
    event.respondWith(
      fetch(request, { cache: "no-cache" })
        .then((response) => {
          if (isSafeToCache(response)) {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put("/index.html", copy));
          }
          return response;
        })
        .catch(async () => {
          const cached =
            (await caches.match("/index.html")) || (await caches.match("/"));
          if (cached) return cached;
          return new Response(
            "<!doctype html><html lang=\"pt-BR\"><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><title>ALECE — Sem conexão</title><body style=\"font-family:system-ui,sans-serif;background:#111214;color:#f0f2f5;display:grid;place-items:center;min-height:100vh;margin:0;padding:24px;text-align:center\"><div><h1 style=\"font-size:1.25rem;margin:0 0 8px\">Servidor ALECE inacessível</h1><p style=\"color:#98a0ab;margin:0 0 18px;max-width:36ch\">Verifique sua rede ou se o servidor NAS está ligado e tente novamente.</p><button onclick=\"location.reload()\" style=\"padding:10px 18px;border-radius:12px;border:0;background:#34c986;color:#061a11;font-weight:600;cursor:pointer\">Tentar reconectar</button></div></body></html>",
            {
              status: 503,
              headers: { "Content-Type": "text/html; charset=utf-8" },
            },
          );
        }),
    );
    return;
  }

  if (!isCacheableStaticPath(url.pathname)) return;

  // Bundles versionados por hash (/assets/*): cache-first com atualização segura.
  if (url.pathname.startsWith("/assets/")) {
    event.respondWith(
      caches.match(request).then((cached) => {
        if (cached) return cached;
        return fetch(request).then((response) => {
          if (isSafeToCache(response)) {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(request, copy));
          }
          return response;
        });
      }),
    );
    return;
  }

  // Ícones, favicon e manifesto: stale-while-revalidate.
  event.respondWith(
    caches.open(CACHE_NAME).then(async (cache) => {
      const cached = await cache.match(request);
      const networkPromise = fetch(request)
        .then((response) => {
          if (isSafeToCache(response)) {
            cache.put(request, response.clone());
          }
          return response;
        })
        .catch(() => cached);
      return cached || networkPromise;
    }),
  );
});

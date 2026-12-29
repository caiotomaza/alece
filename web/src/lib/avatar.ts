import { onUnmounted, ref, watch, type Ref } from "vue";
import { getActiveApiBase, isDesktopClient } from "./connection";

function needsAuthenticatedFetch(): boolean {
  return isDesktopClient() && Boolean(getActiveApiBase());
}

/**
 * Resolves an authenticated avatar URL into a safe `src` string.
 * In Desktop Wails + remote NAS mode, `<img>` tags cannot send `Authorization: Bearer`,
 * so we fetch the image via `fetch()` (which attaches the Bearer header) and create a
 * revocable Blob Object URL.
 */
export function useAvatarUrl(rawUrl: Ref<string>): Ref<string> {
  const resolved = ref("");
  let currentBlobUrl = "";
  let reqSeq = 0;
  let controller: AbortController | null = null;

  const revokeCurrent = () => {
    if (currentBlobUrl) {
      URL.revokeObjectURL(currentBlobUrl);
      currentBlobUrl = "";
    }
  };

  watch(
    rawUrl,
    async (url) => {
      const seq = ++reqSeq;
      controller?.abort();
      controller = null;

      if (!url) {
        revokeCurrent();
        resolved.value = "";
        return;
      }

      if (!needsAuthenticatedFetch()) {
        revokeCurrent();
        resolved.value = url;
        return;
      }

      controller = new AbortController();
      try {
        const res = await fetch(url, { signal: controller.signal });
        if (seq !== reqSeq) return;
        if (!res.ok) {
          revokeCurrent();
          resolved.value = "";
          return;
        }
        const blob = await res.blob();
        if (seq !== reqSeq) return;
        const nextBlobUrl = URL.createObjectURL(blob);
        revokeCurrent();
        currentBlobUrl = nextBlobUrl;
        resolved.value = nextBlobUrl;
      } catch {
        if (seq !== reqSeq) return;
        revokeCurrent();
        resolved.value = "";
      }
    },
    { immediate: true },
  );

  onUnmounted(() => {
    reqSeq++;
    controller?.abort();
    revokeCurrent();
  });

  return resolved;
}

/**
 * Resolves a map of `{ id -> rawAvatarUrl }` into `{ id -> displaySrc }`,
 * revoking stale Blob Object URLs automatically on update and unmount.
 */
export function useAvatarMap(
  rawMap: Ref<Record<string, string>>,
): Ref<Record<string, string>> {
  const resolved = ref<Record<string, string>>({});
  const cache = new Map<string, { raw: string; blobUrl: string }>();
  let reqSeq = 0;
  let controller: AbortController | null = null;

  const revokeAll = () => {
    for (const entry of cache.values()) {
      URL.revokeObjectURL(entry.blobUrl);
    }
    cache.clear();
  };

  watch(
    rawMap,
    async (nextMap) => {
      const seq = ++reqSeq;
      controller?.abort();
      controller = null;

      if (!needsAuthenticatedFetch()) {
        revokeAll();
        resolved.value = { ...nextMap };
        return;
      }

      // Revoke entries no longer present or whose raw URL changed.
      for (const [id, entry] of [...cache.entries()]) {
        if (nextMap[id] !== entry.raw) {
          URL.revokeObjectURL(entry.blobUrl);
          cache.delete(id);
        }
      }

      const out: Record<string, string> = {};
      const pending: Array<[string, string]> = [];
      for (const [id, url] of Object.entries(nextMap)) {
        if (!url) continue;
        const cached = cache.get(id);
        if (cached && cached.raw === url) {
          out[id] = cached.blobUrl;
        } else {
          pending.push([id, url]);
        }
      }
      resolved.value = { ...out };

      if (!pending.length) return;
      controller = new AbortController();
      const signal = controller.signal;

      await Promise.all(
        pending.map(async ([id, url]) => {
          try {
            const res = await fetch(url, { signal });
            if (seq !== reqSeq || !res.ok) return;
            const blob = await res.blob();
            if (seq !== reqSeq) return;
            const blobUrl = URL.createObjectURL(blob);
            const prev = cache.get(id);
            if (prev) URL.revokeObjectURL(prev.blobUrl);
            cache.set(id, { raw: url, blobUrl });
            resolved.value = { ...resolved.value, [id]: blobUrl };
          } catch {
            // ignore cancelled or unreachable avatar
          }
        }),
      );
    },
    { immediate: true },
  );

  onUnmounted(() => {
    reqSeq++;
    controller?.abort();
    revokeAll();
  });

  return resolved;
}

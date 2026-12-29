export type SortDir = "asc" | "desc";
export type SortType = "text" | "number" | "date";

export type SortState = {
  key: string;
  dir: SortDir;
};

export function createSortState(key = "", dir: SortDir = "asc"): SortState {
  return { key, dir };
}

export function toggleSort(
  state: SortState,
  key: string,
  type: SortType = "text",
): void {
  const initialDir: SortDir =
    type === "number" || type === "date" ? "desc" : "asc";
  if (state.key === key) {
    if (state.dir === initialDir) {
      state.dir = initialDir === "asc" ? "desc" : "asc";
    } else {
      state.key = "";
      state.dir = "asc";
    }
    return;
  }
  state.key = key;
  state.dir = initialDir;
}

function toBigIntSafe(v: string | number | bigint | null | undefined): bigint {
  if (typeof v === "bigint") return v;
  if (typeof v === "number") {
    return Number.isFinite(v) ? BigInt(Math.trunc(v)) : 0n;
  }
  const s = String(v ?? "").trim();
  if (!s) return 0n;
  try {
    return BigInt(s);
  } catch {
    const n = Number(s);
    return Number.isFinite(n) ? BigInt(Math.trunc(n)) : 0n;
  }
}

export function compareValues(
  a: string | number | bigint | null | undefined,
  b: string | number | bigint | null | undefined,
  type: SortType,
): number {
  if (type === "number") {
    const ba = toBigIntSafe(a);
    const bb = toBigIntSafe(b);
    return ba < bb ? -1 : ba > bb ? 1 : 0;
  }
  if (type === "date") {
    const sa = String(a ?? "").trim();
    const sb = String(b ?? "").trim();
    return sa.localeCompare(sb);
  }
  const sa = String(a ?? "").trim();
  const sb = String(b ?? "").trim();
  return sa.localeCompare(sb, "pt-BR", { sensitivity: "base", numeric: true });
}

export function sortRows<T>(
  rows: readonly T[],
  state: SortState,
  columns: Record<
    string,
    {
      type: SortType;
      get: (row: T) => string | number | bigint | null | undefined;
    }
  >,
): T[] {
  if (!state.key || !columns[state.key]) {
    return [...rows];
  }
  const col = columns[state.key];
  const factor = state.dir === "asc" ? 1 : -1;
  return [...rows].sort((a, b) => compareValues(col.get(a), col.get(b), col.type) * factor);
}

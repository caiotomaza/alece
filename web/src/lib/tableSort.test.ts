import { describe, expect, it } from "vitest";
import { createSortState, sortRows, toggleSort } from "./tableSort";

describe("tableSort", () => {
  it("sorts numbers descending first (maior -> menor) then ascending", () => {
    const state = createSortState();
    const rows = [
      { name: "TIM", cents: 6000n },
      { name: "Consorcio", cents: 44428n },
      { name: "Barbeiro", cents: 2500n },
    ];
    toggleSort(state, "cents", "number");
    expect(state).toEqual({ key: "cents", dir: "desc" });
    expect(
      sortRows(rows, state, { cents: { type: "number", get: (r) => r.cents } }).map((r) => r.name),
    ).toEqual(["Consorcio", "TIM", "Barbeiro"]);

    toggleSort(state, "cents", "number");
    expect(state).toEqual({ key: "cents", dir: "asc" });
    expect(
      sortRows(rows, state, { cents: { type: "number", get: (r) => r.cents } }).map((r) => r.name),
    ).toEqual(["Barbeiro", "TIM", "Consorcio"]);

    // 3º clique: limpa ordenação e restaura ordem original
    toggleSort(state, "cents", "number");
    expect(state).toEqual({ key: "", dir: "asc" });
    expect(
      sortRows(rows, state, { cents: { type: "number", get: (r) => r.cents } }).map((r) => r.name),
    ).toEqual(["TIM", "Consorcio", "Barbeiro"]);
  });

  it("sorts text A->Z first (pt-BR), then Z->A, then resets on 3rd click", () => {
    const state = createSortState();
    const rows = [
      { name: "TIM" },
      { name: "Água" },
      { name: "Barbeiro" },
    ];
    toggleSort(state, "name", "text");
    expect(state).toEqual({ key: "name", dir: "asc" });
    expect(
      sortRows(rows, state, { name: { type: "text", get: (r) => r.name } }).map((r) => r.name),
    ).toEqual(["Água", "Barbeiro", "TIM"]);

    toggleSort(state, "name", "text");
    expect(state).toEqual({ key: "name", dir: "desc" });
    expect(
      sortRows(rows, state, { name: { type: "text", get: (r) => r.name } }).map((r) => r.name),
    ).toEqual(["TIM", "Barbeiro", "Água"]);

    toggleSort(state, "name", "text");
    expect(state).toEqual({ key: "", dir: "asc" });
    expect(
      sortRows(rows, state, { name: { type: "text", get: (r) => r.name } }).map((r) => r.name),
    ).toEqual(["TIM", "Água", "Barbeiro"]);
  });

  it("sorts dates descending first (mais recente -> mais antiga), then ascending, then resets on 3rd click", () => {
    const state = createSortState();
    const rows = [
      { id: "a", date: "2026-10-02" },
      { id: "b", date: "2026-12-15" },
      { id: "c", date: "2026-11-20" },
    ];
    toggleSort(state, "date", "date");
    expect(state).toEqual({ key: "date", dir: "desc" });
    expect(
      sortRows(rows, state, { date: { type: "date", get: (r) => r.date } }).map((r) => r.id),
    ).toEqual(["b", "c", "a"]);

    toggleSort(state, "date", "date");
    expect(state).toEqual({ key: "date", dir: "asc" });
    expect(
      sortRows(rows, state, { date: { type: "date", get: (r) => r.date } }).map((r) => r.id),
    ).toEqual(["a", "c", "b"]);

    toggleSort(state, "date", "date");
    expect(state).toEqual({ key: "", dir: "asc" });
    expect(
      sortRows(rows, state, { date: { type: "date", get: (r) => r.date } }).map((r) => r.id),
    ).toEqual(["a", "b", "c"]);
  });

  it("resets direction when switching columns and handles negative BigInt values and PT-BR accents", () => {
    const state = createSortState();
    const rows = [
      { name: "Óleo", cents: -1500n },
      { name: "Água", cents: 0n },
      { name: "Aluguel", cents: 120000n },
      { name: "Ética", cents: -50000n },
    ];
    toggleSort(state, "cents", "number");
    expect(state).toEqual({ key: "cents", dir: "desc" });
    expect(
      sortRows(rows, state, { cents: { type: "number", get: (r) => r.cents } }).map((r) => r.name),
    ).toEqual(["Aluguel", "Água", "Óleo", "Ética"]);

    // Switching from number column to text column starts at text default ("asc")
    toggleSort(state, "name", "text");
    expect(state).toEqual({ key: "name", dir: "asc" });
    expect(
      sortRows(rows, state, { name: { type: "text", get: (r) => r.name } }).map((r) => r.name),
    ).toEqual(["Água", "Aluguel", "Ética", "Óleo"]);
  });
});

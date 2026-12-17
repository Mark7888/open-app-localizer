// The editor's row logic, kept free of React so it is tested on its own
// (SPEC §11.3, §11.4). Go aligns the two panes into one row list; here the
// list is narrowed by collapsed nodes, filters and the search, keeping the
// ancestors of every row that stays, so both panes stay aligned.
import type { Cell, Row } from "../api";

/** The editor filters (SPEC §11.4). */
export type Filter = "changed" | "missing" | "problems";
export const FILTERS: Filter[] = ["changed", "missing", "problems"];

/** Which pane is edited: the right one, or the left one when the primary is selected (SPEC §11.3). */
export type Side = "left" | "right";

export function cellOf(row: Row, side: Side): Cell | null | undefined {
  return side === "left" ? row.left : row.right;
}

/** Whether a cell is a change to approve or revert. */
export function isChange(c: Cell | null | undefined): boolean {
  return !!c && (c.state === "added" || c.state === "changed" || c.state === "deleted");
}

/** Whether the row's token is missing on the edited side: null, or absent while the primary has it. */
export function isMissing(row: Row, side: Side): boolean {
  if (row.kind !== "token") return false;
  const c = cellOf(row, side);
  if (c) return c.kind === "null";
  return side === "right" && !!row.left && row.left.present;
}

function problemsOf(row: Row, side: Side) {
  return side === "left" ? row.leftProblems : row.rightProblems;
}

/** Whether a row passes the filters; no filter passes everything. Filters are combined with "or". */
export function matchesFilters(row: Row, filters: Filter[], side: Side): boolean {
  if (filters.length === 0) return true;
  return filters.some((f) => {
    switch (f) {
      case "changed":
        return isChange(cellOf(row, side));
      case "missing":
        return isMissing(row, side);
      case "problems":
        return (problemsOf(row, side)?.length ?? 0) > 0;
    }
    return false;
  });
}

/** Whether a row's key path or either side's value contains the search text, ignoring case. */
export function matchesSearch(row: Row, search: string): boolean {
  const q = search.trim().toLowerCase();
  if (!q) return true;
  return [row.dotted, row.left?.value, row.right?.value].some((s) => !!s && s.toLowerCase().includes(q));
}

export interface VisibleOptions {
  collapsed: ReadonlySet<string>;
  filters: Filter[];
  search: string;
  side: Side;
}

/**
 * The rows to draw: rows that match the filters and the search, plus their
 * ancestors, minus the descendants of collapsed rows. While searching,
 * collapsed rows are opened so every match shows.
 */
export function visibleRows(rows: Row[], { collapsed, filters, search, side }: VisibleOptions): Row[] {
  const narrowing = filters.length > 0 || search.trim() !== "";
  const byId = new Map(rows.map((r) => [r.id, r]));
  let keep: Set<string> | null = null;
  if (narrowing) {
    keep = new Set<string>();
    for (const r of rows) {
      if (r.kind === "token" || r.kind === "node") {
        if (!matchesFilters(r, filters, side) || !matchesSearch(r, search)) continue;
      } else if (!matchesSearch(r, search) || filters.length > 0) {
        continue;
      }
      for (let cur: Row | undefined = r; cur && !keep.has(cur.id); cur = byId.get(cur.parent)) keep.add(cur.id);
    }
  }
  const searching = search.trim() !== "";
  const out: Row[] = [];
  // Rows come in tree order, so a collapsed row hides the deeper rows that follow it.
  let hiddenBelow = -1;
  for (const r of rows) {
    if (hiddenBelow >= 0 && r.depth > hiddenBelow) continue;
    hiddenBelow = -1;
    if (keep && !keep.has(r.id)) continue;
    out.push(r);
    if (!searching && r.kind !== "token" && collapsed.has(r.id)) hiddenBelow = r.depth;
  }
  return out;
}

/** The IDs of a row's ancestors, nearest first. */
export function ancestors(rows: Row[], id: string): string[] {
  const byId = new Map(rows.map((r) => [r.id, r]));
  const out: string[] = [];
  for (let cur = byId.get(byId.get(id)?.parent ?? ""); cur; cur = byId.get(cur.parent)) out.push(cur.id);
  return out;
}

/** The row ID Go gives a token path in a namespace (editor.RowID). */
export function rowId(ns: string, path: string): string {
  return `${ns}\u001e${path}`;
}

/** A value as one line: line breaks shown as ↵ (SPEC §11.6). */
export function oneLine(s: string): string {
  return s.replace(/\r?\n/g, "↵");
}

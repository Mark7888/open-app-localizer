import type { Branch } from "../../api";

/** Filters branches by a case-insensitive substring of their name. */
export function filterBranches(branches: Branch[], query: string): Branch[] {
  const q = query.trim().toLowerCase();
  return q ? branches.filter((b) => b.name.toLowerCase().includes(q)) : branches;
}

import { describe, expect, it } from "vitest";
import { editorView, row } from "../test/fakeApi";
import { ancestors, isMissing, isUnknownKey, matchesFilters, nextStop, oneLine, rowId, visibleRows, type VisibleOptions } from "./rows";

const rows = editorView().rows;
const none: VisibleOptions = { collapsed: new Set(), filters: [], search: "", side: "right" };
const keys = (opts: Partial<VisibleOptions>) => visibleRows(rows, { ...none, ...opts }).map((r) => r.dotted);
const home = rowId("", "home");

describe("visibleRows", () => {
  it("shows every row without filters", () => {
    expect(keys({})).toEqual(["title", "home", "home.cta", "extra"]);
  });

  it("hides the rows below a collapsed node", () => {
    expect(keys({ collapsed: new Set([home]) })).toEqual(["title", "home", "extra"]);
  });

  it("keeps the ancestors of a match", () => {
    expect(keys({ filters: ["missing"] })).toEqual(["home", "home.cta"]);
  });

  it("combines filters with or", () => {
    expect(keys({ filters: ["missing", "changed"], side: "left" })).toEqual(["title"]);
    expect(keys({ filters: ["missing", "changed"] })).toEqual(["home", "home.cta"]);
  });

  it("searches keys and values on both sides, ignoring case", () => {
    expect(keys({ search: "HALLO" })).toEqual(["title"]);
    expect(keys({ search: "start" })).toEqual(["home", "home.cta"]);
    expect(keys({ search: "home.c" })).toEqual(["home", "home.cta"]);
  });

  it("opens collapsed nodes while searching", () => {
    expect(keys({ search: "start", collapsed: new Set([home]) })).toEqual(["home", "home.cta"]);
  });

  it("filters problems by the edited side", () => {
    const withProblem = [
      row({ path: ["a"], left: { kind: "string", value: "A", state: "unchanged", present: true } as never, rightProblems: [{ id: "1", level: "warning", message: "x" }] as never }),
      row({ path: ["b"], left: { kind: "string", value: "B", state: "unchanged", present: true } as never }),
    ];
    expect(visibleRows(withProblem, { ...none, filters: ["problems"] }).map((r) => r.key)).toEqual(["a"]);
    expect(visibleRows(withProblem, { ...none, filters: ["problems"], side: "left" })).toEqual([]);
  });
});

describe("row helpers", () => {
  it("counts a key the primary has but the language lacks as missing", () => {
    const absent = row({ path: ["x"], left: { kind: "string", value: "X", state: "unchanged", present: true } as never });
    expect(isMissing(absent, "right")).toBe(true);
    expect(isMissing(absent, "left")).toBe(false);
    expect(matchesFilters(absent, ["missing"], "right")).toBe(true);
  });

  it("lists ancestors nearest first", () => {
    const deep = [row({ path: ["a"], kind: "node" }), row({ path: ["a", "b"], kind: "node" }), row({ path: ["a", "b", "c"] })];
    expect(ancestors(deep, rowId("", "a\u001fb\u001fc"))).toEqual([rowId("", "a\u001fb"), rowId("", "a")]);
  });

  it("shows line breaks as arrows on one line", () => {
    expect(oneLine("a\nb\r\nc")).toBe("a↵b↵c");
  });
});

describe("nextStop", () => {
  const ids = (side: "left" | "right") => {
    const out: string[] = [];
    let at = "";
    for (let i = 0; i < rows.length; i++) {
      at = nextStop(rows, at, 1, side);
      if (!at || out.includes(at)) break;
      out.push(at);
    }
    return out.map((id) => rows.find((r) => r.id === id)?.dotted);
  };

  it("stops at changes, missing values and problems, skipping groups", () => {
    expect(ids("left")).toEqual(["title"]);
    expect(ids("right")).toEqual(["home.cta"]);
  });

  it("wraps around in both directions", () => {
    const cta = rows.find((r) => r.dotted === "home.cta")?.id ?? "";
    expect(nextStop(rows, cta, 1, "right")).toBe(cta);
    expect(nextStop(rows, cta, -1, "right")).toBe(cta);
  });

  it("finds nothing in an empty list", () => {
    expect(nextStop([], "", 1, "right")).toBe("");
  });
});

describe("isUnknownKey", () => {
  it("is a translation-only key added since the snapshot", () => {
    expect(isUnknownKey(row({ path: ["x"], right: { kind: "string", value: "X", state: "added", present: true } as never }))).toBe(true);
    expect(isUnknownKey(row({ path: ["x"], right: { kind: "string", value: "X", state: "unchanged", present: true } as never }))).toBe(false);
  });
});

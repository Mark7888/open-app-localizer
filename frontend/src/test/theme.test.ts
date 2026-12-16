import { describe, expect, it } from "vitest";
import { applyTheme, nextTheme, resolveTheme } from "../theme";
import { phaseFor } from "../stores/appStore";
import { ghMissing, ok, settings } from "./fakeApi";

describe("theme", () => {
  it.each([
    ["system", "light"],
    ["light", "dark"],
    ["dark", "system"],
  ] as const)("cycles %s to %s", (from, want) => {
    expect(nextTheme(from)).toBe(want);
  });

  it("follows the OS for system", () => {
    // vitest.setup.ts stubs matchMedia as not matching, so the OS is light.
    expect(resolveTheme("system")).toBe("light");
    applyTheme("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    applyTheme("light");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });
});

describe("phaseFor", () => {
  it.each([
    [false, true, "firstRun"],
    [true, false, "deps"],
    [true, true, "ready"],
  ] as const)("firstRunDone=%s depsOK=%s gives %s", (done, depsOK, want) => {
    expect(phaseFor(settings({ firstRunDone: done }), depsOK ? ok : ghMissing)).toBe(want);
  });
});

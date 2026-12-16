import { useEffect } from "react";
import type { Theme } from "./api";

/** Whether the OS asks for a dark theme. */
function systemPrefersDark(): boolean {
  return window.matchMedia("(prefers-color-scheme: dark)").matches;
}

/** The theme actually shown for a setting. */
export function resolveTheme(theme: Theme): "light" | "dark" {
  if (theme === "system") return systemPrefersDark() ? "dark" : "light";
  return theme;
}

/** Applies a theme to the document: Chakra UI styles dark mode by the "dark" class. */
export function applyTheme(theme: Theme): void {
  const shown = resolveTheme(theme);
  const root = document.documentElement;
  root.classList.toggle("dark", shown === "dark");
  root.classList.toggle("light", shown === "light");
  root.style.colorScheme = shown;
}

/** Keeps the document's theme in step with the setting, and with the OS while it is "system". */
export function useTheme(theme: Theme): void {
  useEffect(() => {
    applyTheme(theme);
    if (theme !== "system") return;
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => applyTheme("system");
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [theme]);
}

/** The next theme in the toolbar toggle's cycle. */
export function nextTheme(theme: Theme): Theme {
  return theme === "system" ? "light" : theme === "light" ? "dark" : "system";
}

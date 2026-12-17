import { useAppStore } from "./stores/appStore";

/** Whether shortcuts use ⌘ (macOS) or Ctrl (SPEC §16). */
export function useIsMac(): boolean {
  return useAppStore((s) => s.info?.os) === "darwin";
}

/** Whether a key event holds the platform's command key: ⌘ on macOS, Ctrl elsewhere. */
export function hasMod(e: KeyboardEvent | React.KeyboardEvent, mac: boolean): boolean {
  return mac ? e.metaKey : e.ctrlKey;
}

/** A shortcut as the platform writes it: "Ctrl+F" or "⌘F". */
export function shortcut(mac: boolean, key: string, shift = false): string {
  if (mac) return `${shift ? "⇧" : ""}⌘${key}`;
  return `Ctrl+${shift ? "Shift+" : ""}${key}`;
}

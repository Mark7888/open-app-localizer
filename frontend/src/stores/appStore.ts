import { create } from "zustand";
import { api, errorMessage, type BuildInfo, type DepReport, type Settings } from "../api";

/** Where the app is in starting up (SPEC §3.2, §5). */
export type Phase = "loading" | "firstRun" | "deps" | "ready";

/** The screen shown once the app is ready. Settings is not a screen: it opens on top of one (settingsOpen). */
export type Screen = { name: "repos" } | { name: "repo"; owner: string; repo: string };

interface AppState {
  phase: Phase;
  screen: Screen;
  /** Settings is shown over the current screen, which stays mounted so its state survives. */
  settingsOpen: boolean;
  deps: DepReport | null;
  checking: boolean;
  settings: Settings | null;
  settingsProblem: string;
  saveError: string;
  info: BuildInfo | null;

  init: () => Promise<void>;
  recheck: () => Promise<void>;
  completeFirstRun: () => Promise<void>;
  saveSettings: (patch: Partial<Settings>) => Promise<boolean>;
  navigate: (screen: Screen) => void;
  openSettings: () => void;
  closeSettings: () => void;
}

/** The phase that follows from the settings and the dependency checks. */
export function phaseFor(settings: Settings, deps: DepReport): Phase {
  if (!settings.firstRunDone) return "firstRun";
  return deps.ok ? "ready" : "deps";
}

export const useAppStore = create<AppState>((set, get) => ({
  phase: "loading",
  screen: { name: "repos" },
  settingsOpen: false,
  deps: null,
  checking: false,
  settings: null,
  settingsProblem: "",
  saveError: "",
  info: null,

  init: async () => {
    set({ checking: true });
    const [state, info, deps] = await Promise.all([
      api.settings.get(),
      api.system.info(),
      api.system.checkDependencies(),
    ]);
    set({
      settings: state.settings,
      settingsProblem: state.problem ?? "",
      info,
      deps,
      checking: false,
      // The app always starts on the repository list (SPEC §6.1).
      screen: { name: "repos" },
      settingsOpen: false,
      phase: phaseFor(state.settings, deps),
    });
  },

  recheck: async () => {
    set({ checking: true });
    try {
      const deps = await api.system.checkDependencies();
      const settings = get().settings;
      set({ deps, phase: settings ? phaseFor(settings, deps) : get().phase });
    } finally {
      set({ checking: false });
    }
  },

  completeFirstRun: async () => {
    const ok = await get().saveSettings({ firstRunDone: true });
    const { settings, deps } = get();
    if (ok && settings && deps) set({ phase: phaseFor(settings, deps) });
  },

  saveSettings: async (patch) => {
    const current = get().settings;
    if (!current) return false;
    try {
      const saved = await api.settings.save({ ...current, ...patch });
      set({ settings: saved, saveError: "", settingsProblem: "" });
      return true;
    } catch (e) {
      set({ saveError: errorMessage(e) });
      return false;
    }
  },

  navigate: (screen) => set({ screen, settingsOpen: false }),
  openSettings: () => set({ settingsOpen: true }),
  closeSettings: () => set({ settingsOpen: false }),
}));

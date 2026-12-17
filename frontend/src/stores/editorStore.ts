import { create } from "zustand";
import { api, errorMessage, type ApplyResult, type EditorOverview, type EditorView, type ModeChoice, type Problem, type RenamePair, type TokenRef, type UIState } from "../api";
import { ancestors, nextStop, rowId, type Filter } from "../editor/rows";

/** How long the UI state waits before it is saved, so a burst of clicks is one write. */
export const SAVE_UI_DELAY = 500;

interface EditorState {
  /** The project the store holds; "" before the first load. */
  projectId: string;
  overview: EditorOverview | null;
  view: EditorView | null;
  /** The language in the right pane (or the primary). */
  lang: string;
  collapsed: Set<string>;
  filters: Filter[];
  search: string;
  problemsOpen: boolean;
  /** The selected row: highlighted, shows its diff and previous value. */
  selected: string;
  /** A row to scroll to once it is drawn (after a jump from the problems panel). */
  scrollTo: string;
  loading: boolean;
  /** The last failed action's message. */
  error: string;
  /** The project whose literal-dots question was answered "No" in this session (SPEC §9.4). */
  collisionDismissed: string;

  /** Loads the selected project: overview, remembered UI state, rows. */
  load: (projectId: string) => Promise<void>;
  /** Reads the overview and rows again (after a change on disk). */
  refresh: () => Promise<void>;
  selectLanguage: (lang: string) => Promise<void>;
  setValue: (lang: string, ns: string, path: string, value: string) => Promise<boolean>;
  approve: (lang: string, ns: string, path: string) => Promise<void>;
  revert: (lang: string, ns: string, path: string) => Promise<void>;
  addLanguage: (code: string) => Promise<boolean>;
  removeLanguage: (code: string) => Promise<boolean>;
  toggleCollapsed: (id: string) => void;
  toggleFilter: (f: Filter) => void;
  setSearch: (s: string) => void;
  setProblemsOpen: (open: boolean) => void;
  select: (id: string) => void;
  /** Shows a problem's token: selects its language, opens its ancestors and scrolls to it (SPEC §13). */
  jumpTo: (p: Problem) => Promise<void>;
  clearScrollTo: () => void;
  dismissCollision: () => void;
  clearError: () => void;
  reset: () => void;

  /** Undoes the newest change of the active file: the selected row's file, or the language's files (SPEC §15). */
  undo: () => Promise<void>;
  redo: () => Promise<void>;
  approveAll: (lang: string) => Promise<void>;
  revertAll: (lang: string) => Promise<void>;
  deleteKey: (lang: string, ns: string, path: string) => Promise<void>;
  confirmRenames: (pairs: RenamePair[]) => Promise<void>;
  declineRenames: (pairs: RenamePair[]) => Promise<void>;
  acceptDeletions: (refs: TokenRef[]) => Promise<void>;
  restoreDeletion: (ns: string, path: string) => Promise<void>;
  startTranslations: (choices: ModeChoice[]) => Promise<void>;
  addMissingKeys: () => Promise<void>;
  /** Takes the outcome of Apply. */
  applied: (r: ApplyResult) => Promise<void>;
  /** Selects the next (1) or previous (-1) change or problem, F8 / Shift+F8 (SPEC §16). */
  step: (dir: 1 | -1) => void;
  /** Opens the next (1) or previous (-1) language in the file list. */
  stepLanguage: (dir: 1 | -1) => Promise<void>;
  /** Shows only one filter, e.g. the missing values to fill in (SPEC §12.5). */
  showOnly: (f: Filter) => void;
}

const initial = {
  projectId: "",
  overview: null,
  view: null,
  lang: "",
  collapsed: new Set<string>(),
  filters: [] as Filter[],
  search: "",
  problemsOpen: false,
  selected: "",
  scrollTo: "",
  loading: false,
  error: "",
  collisionDismissed: "",
};

export const useEditorStore = create<EditorState>((set, get) => {
  let saveTimer: ReturnType<typeof setTimeout> | undefined;

  /** Remembers the view state for the project and branch (SPEC §10.9), a moment after the last change. */
  function saveUI() {
    clearTimeout(saveTimer);
    const projectId = get().projectId;
    saveTimer = setTimeout(() => {
      const s = get();
      if (s.projectId !== projectId) return;
      const ui: UIState = { language: s.lang, collapsed: [...s.collapsed], filters: s.filters, problemsOpen: s.problemsOpen };
      api.editor.saveUI(ui).catch(() => {
        // Losing the remembered view is not worth an error on screen.
      });
    }, SAVE_UI_DELAY);
  }

  /** The language to show: the remembered or current one if the project still has it, else the first translation. */
  function pickLanguage(o: EditorOverview, ...prefer: string[]): string {
    for (const code of prefer) if (code && o.languages.some((l) => l.code === code)) return code;
    return o.languages.find((l) => !l.primary)?.code ?? o.languages[0]?.code ?? "";
  }

  async function loadView(lang: string): Promise<EditorView | null> {
    if (!lang) return null;
    return api.editor.view(lang);
  }

  /** Takes an overview from an edit, then re-reads the rows. */
  async function after(o: EditorOverview) {
    const lang = pickLanguage(o, get().lang);
    const view = await loadView(lang);
    set({ overview: o, view, lang });
  }

  async function run(fn: () => Promise<void>): Promise<boolean> {
    try {
      await fn();
      return true;
    } catch (e) {
      set({ error: errorMessage(e) });
      return false;
    }
  }

  /** Runs an operation that returns the new overview. */
  const op = (fn: () => Promise<EditorOverview>) =>
    run(async () => after(await fn())).then(() => undefined);

  /** The file the undo keys act on: the selected row's namespace, or every file of the language. */
  function activeNS(): string {
    const s = get();
    return s.view?.rows.find((r) => r.id === s.selected)?.ns ?? "";
  }

  /** Selects a row, opening its collapsed ancestors and scrolling to it. */
  function reveal(id: string) {
    const view = get().view;
    if (!view) return;
    const collapsed = new Set(get().collapsed);
    for (const a of ancestors(view.rows, id)) collapsed.delete(a);
    set({ collapsed, selected: id, scrollTo: id });
  }

  return {
    ...initial,

    load: async (projectId) => {
      clearTimeout(saveTimer);
      set({ ...initial, collapsed: new Set(), projectId, loading: true });
      try {
        const o = await api.editor.overview();
        if (get().projectId !== projectId) return;
        const lang = pickLanguage(o, o.ui.language);
        const view = await loadView(lang);
        if (get().projectId !== projectId) return;
        set({
          overview: o,
          view,
          lang,
          collapsed: new Set(o.ui.collapsed ?? []),
          filters: (o.ui.filters ?? []).filter((f): f is Filter => f === "changed" || f === "missing" || f === "problems"),
          problemsOpen: o.ui.problemsOpen,
          loading: false,
        });
      } catch (e) {
        if (get().projectId === projectId) set({ error: errorMessage(e), loading: false });
      }
    },

    refresh: async () => {
      const projectId = get().projectId;
      if (!projectId) return;
      try {
        const o = await api.editor.overview();
        if (get().projectId !== projectId) return;
        await after(o);
      } catch (e) {
        if (get().projectId === projectId) set({ error: errorMessage(e) });
      }
    },

    selectLanguage: async (lang) => {
      if (lang === get().lang) return;
      set({ lang, selected: "" });
      await run(async () => {
        const view = await loadView(lang);
        if (get().lang === lang) set({ view });
      });
      saveUI();
    },

    setValue: (lang, ns, path, value) => run(async () => after(await api.editor.setValue(lang, ns, path, value))),
    approve: async (lang, ns, path) => {
      await run(async () => after(await api.editor.approve(lang, ns, path)));
    },
    revert: async (lang, ns, path) => {
      await run(async () => after(await api.editor.revert(lang, ns, path)));
    },

    addLanguage: (code) =>
      run(async () => {
        const o = await api.editor.addLanguage(code);
        const view = await loadView(code);
        set({ overview: o, view, lang: code, selected: "" });
        saveUI();
      }),

    removeLanguage: (code) =>
      run(async () => {
        const o = await api.editor.removeLanguage(code);
        const lang = pickLanguage(o, get().lang === code ? "" : get().lang);
        set({ overview: o, view: await loadView(lang), lang, selected: "" });
        saveUI();
      }),

    toggleCollapsed: (id) => {
      const collapsed = new Set(get().collapsed);
      if (collapsed.has(id)) collapsed.delete(id);
      else collapsed.add(id);
      set({ collapsed });
      saveUI();
    },

    toggleFilter: (f) => {
      const filters = get().filters.includes(f) ? get().filters.filter((x) => x !== f) : [...get().filters, f];
      set({ filters });
      saveUI();
    },

    setSearch: (search) => set({ search }),

    setProblemsOpen: (problemsOpen) => {
      set({ problemsOpen });
      saveUI();
    },

    select: (selected) => set({ selected }),

    jumpTo: async (p) => {
      if (!p.lang) return;
      if (p.lang !== get().lang) await get().selectLanguage(p.lang);
      const view = get().view;
      if (!view) return;
      const id = rowId(p.ns, p.token);
      const target = view.rows.find((r) => r.id === id) ?? view.rows.find((r) => r.id === rowId(p.ns, ""));
      if (!target) return;
      const collapsed = new Set(get().collapsed);
      for (const a of ancestors(view.rows, target.id)) collapsed.delete(a);
      // Filters and the search could hide the row: clear them so the jump lands.
      set({ collapsed, filters: [], search: "", selected: target.id, scrollTo: target.id });
      saveUI();
    },

    undo: async () => {
      const { lang } = get();
      if (!lang) return;
      await run(async () => {
        const r = await api.editor.undo(lang, activeNS());
        if (r.done) await after(r.overview);
      });
    },
    redo: async () => {
      const { lang } = get();
      if (!lang) return;
      await run(async () => {
        const r = await api.editor.redo(lang, activeNS());
        if (r.done) await after(r.overview);
      });
    },
    approveAll: (lang) => op(() => api.editor.approveAll(lang)),
    revertAll: (lang) => op(() => api.editor.revertAll(lang)),
    deleteKey: (lang, ns, path) => op(() => api.editor.deleteKey(lang, ns, path)),
    confirmRenames: (pairs) => op(() => api.editor.confirmRenames(pairs)),
    declineRenames: (pairs) => op(() => api.editor.declineRenames(pairs)),
    acceptDeletions: (refs) => op(() => api.editor.acceptDeletions(refs)),
    restoreDeletion: (ns, path) => op(() => api.editor.restoreDeletion(ns, path)),
    startTranslations: (choices) => op(() => api.editor.startTranslations(choices)),
    addMissingKeys: () => op(() => api.editor.addMissingKeys()),
    applied: async (r) => {
      await run(async () => after(r.overview));
    },

    step: (dir) => {
      const { view, selected } = get();
      if (!view) return;
      const side = view.lang === view.primary ? "left" : "right";
      const id = nextStop(view.rows, selected, dir, side);
      if (!id) return;
      // The search and filters could hide the row, as with a problem jump.
      set({ search: "", filters: [] });
      reveal(id);
    },

    stepLanguage: async (dir) => {
      const langs = get().overview?.languages ?? [];
      if (langs.length === 0) return;
      const i = langs.findIndex((l) => l.code === get().lang);
      const next = langs[(((i + dir) % langs.length) + langs.length) % langs.length];
      if (next) await get().selectLanguage(next.code);
    },

    showOnly: (f) => {
      set({ filters: [f], search: "" });
      saveUI();
    },

    clearScrollTo: () => set({ scrollTo: "" }),
    dismissCollision: () => set({ collisionDismissed: get().projectId }),
    clearError: () => set({ error: "" }),
    reset: () => {
      clearTimeout(saveTimer);
      set({ ...initial, collapsed: new Set() });
    },
  };
});

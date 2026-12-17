import { create } from "zustand";
import { api, errorMessage, type RepoState } from "../api";

/** A git operation the top bar is waiting for. */
export type Busy = "" | "fetch" | "pull" | "push" | "forcePull" | "branch";

interface RepoStoreState {
  /** The open repository as Go last reported it; null before it is opened. */
  state: RepoState | null;
  /** owner/name being shown, so events from a repository closed meanwhile are dropped. */
  target: string;
  busy: Busy;
  /** The last failed action's message, shown as a dismissable alert. */
  error: string;
  /** A pull that stopped on a conflict, with git's message: opens the conflict dialog (SPEC §7.5). */
  conflict: string | null;
  /** A push the remote rejected: the bar says to pull first (SPEC §17.4). */
  pushRejected: boolean;
  /** Projects with unfinished work, shown before a pull (SPEC §7.4); null when no warning is open. */
  pullWarning: string[] | null;

  open: (owner: string, name: string) => Promise<void>;
  retry: () => Promise<void>;
  cancelClone: () => Promise<void>;
  close: () => Promise<void>;
  /** Takes a state pushed by Go (EVENT_REPO_CHANGED). */
  receive: (s: RepoState) => void;
  /** Takes a state returned by a call made elsewhere (dialogs, setup). */
  setState: (s: RepoState) => void;
  fetchNow: () => Promise<void>;
  /** Pulls, after warning when any project has unfinished work (SPEC §7.4). */
  requestPull: () => Promise<void>;
  pull: () => Promise<void>;
  cancelPull: () => void;
  forcePull: () => Promise<boolean>;
  push: () => Promise<void>;
  selectProject: (id: string) => Promise<void>;
  setBusy: (b: Busy) => void;
  setError: (e: unknown) => void;
  clearError: () => void;
  clearConflict: () => void;
}

const key = (owner: string, name: string) => `${owner}/${name}`.toLowerCase();

export const useRepoStore = create<RepoStoreState>((set, get) => {
  /** Runs one top-bar operation, recording it as busy and catching its error. */
  async function run<T>(busy: Busy, fn: () => Promise<T>): Promise<T | undefined> {
    if (get().busy) return undefined;
    set({ busy, error: "" });
    try {
      return await fn();
    } catch (e) {
      set({ error: errorMessage(e) });
      return undefined;
    } finally {
      set({ busy: "" });
    }
  }

  return {
    state: null,
    target: "",
    busy: "",
    error: "",
    conflict: null,
    pushRejected: false,
    pullWarning: null,

    open: async (owner, name) => {
      const target = key(owner, name);
      set({ state: null, target, busy: "", error: "", conflict: null, pushRejected: false, pullWarning: null });
      try {
        const s = await api.session.open(owner, name);
        if (get().target === target) set({ state: s });
      } catch (e) {
        if (get().target === target) set({ error: errorMessage(e) });
      }
    },

    retry: async () => {
      const target = get().target;
      set({ error: "" });
      try {
        const s = await api.session.retry();
        if (get().target === target) set({ state: s });
      } catch (e) {
        set({ error: errorMessage(e) });
      }
    },

    cancelClone: async () => {
      await api.session.cancelClone();
    },

    close: async () => {
      set({ state: null, target: "", busy: "", error: "", conflict: null, pushRejected: false, pullWarning: null });
      await api.session.close();
    },

    receive: (s) => {
      if (key(s.owner, s.name) === get().target) set({ state: s });
    },

    setState: (s) => set({ state: s }),

    fetchNow: async () => {
      const s = await run("fetch", () => api.session.fetchNow());
      if (s) set({ state: s, pushRejected: false });
    },

    requestPull: async () => {
      if (get().busy) return;
      let names: string[] = [];
      try {
        names = await api.session.unfinishedProjects();
      } catch {
        // Not knowing is no reason to block the pull; it only skips the warning.
      }
      if (names.length > 0) set({ pullWarning: names });
      else await get().pull();
    },

    cancelPull: () => set({ pullWarning: null }),

    pull: async () => {
      set({ pullWarning: null });
      const r = await run("pull", () => api.session.pull());
      if (!r) return;
      set({ state: r.state, conflict: r.conflict ? r.message : null, pushRejected: false });
    },

    forcePull: async () => {
      const s = await run("forcePull", () => api.session.forcePull());
      if (s) set({ state: s, conflict: null });
      return !!s;
    },

    push: async () => {
      const r = await run("push", () => api.session.push());
      if (r) set({ state: r.state, pushRejected: r.rejected });
    },

    selectProject: async (id) => {
      try {
        set({ state: await api.session.selectProject(id) });
      } catch (e) {
        set({ error: errorMessage(e) });
      }
    },

    setBusy: (busy) => set({ busy }),
    setError: (e) => set({ error: errorMessage(e) }),
    clearError: () => set({ error: "" }),
    clearConflict: () => set({ conflict: null }),
  };
});

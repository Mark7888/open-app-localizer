import { create } from "zustand";
import {
  api,
  errorMessage,
  type AIEstimate,
  type AIHistory,
  type AIModel,
  type AIRequest,
  type AIRunState,
  type KeyStatus,
  type TokenRef,
} from "../api";

/** A run waiting for the user to accept its cost estimate (SPEC §14.9). */
export interface PendingRun {
  request: AIRequest;
  estimate: AIEstimate;
}

interface AIState {
  /** Whether an OpenRouter key is stored; null before the first check. */
  key: KeyStatus | null;
  /** The current or last run of the open repository. */
  run: AIRunState | null;
  /** The finished run's panel was closed. */
  dismissed: boolean;
  pending: PendingRun | null;
  /** An estimate is being worked out. */
  estimating: boolean;
  /** Why the last AI action failed. */
  error: string;
  models: AIModel[] | null;
  modelsLoading: boolean;
  modelsError: string;
  /** The token whose history modal is open. */
  historyOf: TokenRef | null;
  history: AIHistory | null;
  historyError: string;

  loadKey: () => Promise<void>;
  /** Checks and stores a key; resolves to "" or the error. */
  saveKey: (key: string) => Promise<string>;
  removeKey: () => Promise<void>;
  loadModels: (refresh?: boolean) => Promise<void>;
  /** Asks for the cost of a run, then shows the confirmation. */
  request: (r: AIRequest) => Promise<void>;
  /** Starts the run the user confirmed. */
  confirm: () => Promise<void>;
  /** Starts a run without asking (a retry of a few tokens has no estimate worth showing). */
  startNow: (r: AIRequest) => Promise<void>;
  dismissPending: () => void;
  cancel: () => Promise<void>;
  answerCap: (goOn: boolean) => Promise<void>;
  receive: (s: AIRunState) => void;
  loadState: () => Promise<void>;
  dismiss: () => void;
  openHistory: (ref: TokenRef) => Promise<void>;
  closeHistory: () => void;
  clearError: () => void;
}

export const useAIStore = create<AIState>((set, get) => ({
  key: null,
  run: null,
  dismissed: false,
  pending: null,
  estimating: false,
  error: "",
  models: null,
  modelsLoading: false,
  modelsError: "",
  historyOf: null,
  history: null,
  historyError: "",

  loadKey: async () => {
    try {
      set({ key: await api.ai.keyStatus() });
    } catch (e) {
      set({ key: { set: false, error: errorMessage(e) } as KeyStatus });
    }
  },

  saveKey: async (key) => {
    try {
      set({ key: await api.ai.saveKey(key) });
      return "";
    } catch (e) {
      return errorMessage(e);
    }
  },

  removeKey: async () => {
    try {
      set({ key: await api.ai.removeKey(), error: "" });
    } catch (e) {
      set({ error: errorMessage(e) });
    }
  },

  loadModels: async (refresh = false) => {
    if (get().modelsLoading || (get().models && !refresh)) return;
    set({ modelsLoading: true, modelsError: "" });
    try {
      set({ models: await api.ai.models(refresh), modelsLoading: false });
    } catch (e) {
      set({ modelsError: errorMessage(e), modelsLoading: false });
    }
  },

  request: async (r) => {
    set({ estimating: true, error: "" });
    try {
      const estimate = await api.ai.estimate(r);
      set({ pending: { request: r, estimate }, estimating: false });
    } catch (e) {
      set({ error: errorMessage(e), estimating: false });
    }
  },

  confirm: async () => {
    const p = get().pending;
    if (!p) return;
    set({ pending: null });
    await get().startNow(p.request);
  },

  startNow: async (r) => {
    set({ error: "" });
    try {
      const run = await api.ai.start(r);
      set({ run, dismissed: false });
    } catch (e) {
      set({ error: errorMessage(e) });
    }
  },

  dismissPending: () => set({ pending: null }),

  cancel: async () => {
    await api.ai.cancel().catch(() => {
      // The run may have ended meanwhile; its last state arrives as an event.
    });
  },

  answerCap: async (goOn) => {
    await api.ai.answerCap(goOn).catch(() => {});
  },

  receive: (run) => {
    // A new run shows its panel again.
    set({ run, dismissed: run.running ? false : get().dismissed });
  },

  loadState: async () => {
    try {
      const run = await api.ai.state();
      set({ run: run.running || run.finished ? run : null });
    } catch {
      // No repository open: nothing runs.
    }
  },

  dismiss: () => set({ dismissed: true }),

  openHistory: async (ref) => {
    set({ historyOf: ref, history: null, historyError: "" });
    try {
      const h = await api.ai.history(ref.lang ?? "", ref.ns, ref.path);
      if (get().historyOf === ref) set({ history: h });
    } catch (e) {
      if (get().historyOf === ref) set({ historyError: errorMessage(e) });
    }
  },

  closeHistory: () => set({ historyOf: null, history: null, historyError: "" }),

  clearError: () => set({ error: "" }),
}));

/** Whether AI actions are available: a key is stored (SPEC §14.12). */
export function useAIEnabled(): boolean {
  return useAIStore((s) => !!s.key?.set);
}

/** Whether a run is going on. */
export function useAIRunning(): boolean {
  return useAIStore((s) => !!s.run?.running);
}

/** Formats US dollars for estimates and costs. */
export function formatCost(usd: number): string {
  if (usd === 0) return "$0.00";
  if (usd < 0.01) return `$${usd.toPrecision(2)}`;
  return `$${usd.toFixed(2)}`;
}

/** Formats a price per million tokens. */
export function formatPrice(perMillion: number): string {
  if (perMillion < 0) return "?";
  if (perMillion === 0) return "$0";
  return perMillion < 1 ? `$${perMillion.toPrecision(2)}` : `$${perMillion.toFixed(2)}`;
}

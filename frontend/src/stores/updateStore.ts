import { create } from "zustand";
import { api, errorMessage, type InstallRequest, type UpdateView } from "../api";

interface UpdateState {
  view: UpdateView | null;
  error: string;
  load: () => Promise<void>;
  check: () => Promise<void>;
  install: (req: InstallRequest) => Promise<void>;
  setView: (v: UpdateView) => void;
}

export const useUpdateStore = create<UpdateState>((set) => ({
  view: null,
  error: "",
  load: async () => {
    try {
      set({ view: await api.updates.status(), error: "" });
    } catch (e) {
      set({ error: errorMessage(e) });
    }
  },
  check: async () => {
    set({ error: "" });
    try {
      set({ view: await api.updates.check() });
    } catch (e) {
      // The view the event carried already shows the failure; keep the
      // message for when it does not.
      set({ error: errorMessage(e) });
    }
  },
  install: async (req) => {
    set({ error: "" });
    try {
      set({ view: await api.updates.install(req) });
    } catch (e) {
      set({ error: errorMessage(e) });
    }
  },
  setView: (view) => set({ view }),
}));

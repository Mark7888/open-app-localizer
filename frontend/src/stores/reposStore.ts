import { create } from "zustand";
import { api, errorMessage, type Repo, type RepoList } from "../api";

interface ReposState {
  added: Repo[];
  addedError: string;
  available: RepoList | null;
  availableLoading: boolean;
  availableError: string;
  adding: boolean;
  addError: string;

  loadAdded: () => Promise<void>;
  loadAvailable: () => Promise<void>;
  add: (input: string) => Promise<boolean>;
  remove: (owner: string, name: string) => Promise<void>;
}

export const useReposStore = create<ReposState>((set, get) => ({
  added: [],
  addedError: "",
  available: null,
  availableLoading: false,
  availableError: "",
  adding: false,
  addError: "",

  loadAdded: async () => {
    try {
      set({ added: await api.repos.listAdded(), addedError: "" });
    } catch (e) {
      set({ addedError: errorMessage(e) });
    }
  },

  loadAvailable: async () => {
    if (get().availableLoading) return;
    set({ availableLoading: true, availableError: "" });
    try {
      set({ available: await api.repos.listAvailable() });
    } catch (e) {
      set({ availableError: errorMessage(e) });
    } finally {
      set({ availableLoading: false });
    }
  },

  add: async (input) => {
    set({ adding: true, addError: "" });
    try {
      await api.repos.add(input);
      await get().loadAdded();
      return true;
    } catch (e) {
      set({ addError: errorMessage(e) });
      return false;
    } finally {
      set({ adding: false });
    }
  },

  remove: async (owner, name) => {
    try {
      await api.repos.remove(owner, name);
      await get().loadAdded();
    } catch (e) {
      set({ addedError: errorMessage(e) });
    }
  },
}));

/** Whether owner/name is in the added list; GitHub names are case-insensitive. */
export function isAdded(added: Repo[], owner: string, name: string): boolean {
  return added.some(
    (r) => r.owner.toLowerCase() === owner.toLowerCase() && r.name.toLowerCase() === name.toLowerCase(),
  );
}

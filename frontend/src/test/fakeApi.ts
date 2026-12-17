import { vi } from "vitest";
import type { DepReport, Folder, Loss, RepoList, RepoState, Settings, SwitchResult, UpdateView } from "../api";

/** Builders for the values the Go side returns. Wails models are classes, but plain objects of the same shape do. */
export const ok: DepReport = {
  ok: true,
  items: [
    { id: "git", status: "ok", version: "2.45.0", minimum: "2.20.0" },
    { id: "gh", status: "ok", version: "2.60.0", minimum: "2.48.0" },
    { id: "gh_auth", status: "ok" },
  ],
} as DepReport;

export const ghMissing: DepReport = {
  ok: false,
  items: [
    { id: "git", status: "ok", version: "2.45.0", minimum: "2.20.0" },
    { id: "gh", status: "missing", minimum: "2.48.0" },
    { id: "gh_auth", status: "blocked" },
  ],
} as DepReport;

export function settings(over: Partial<Settings> = {}): Settings {
  return { version: 1, theme: "system", updateChannel: "stable", firstRunDone: true, ...over } as Settings;
}

export const repoList: RepoList = {
  login: "me",
  own: [
    { owner: "me", name: "web", fullName: "me/web", description: "The website", private: false, defaultBranch: "main", pushedAt: "" },
    { owner: "me", name: "mobile", fullName: "me/mobile", description: "", private: true, defaultBranch: "main", pushedAt: "" },
  ],
  collaborator: [],
  organizations: [],
} as unknown as RepoList;

export function updateView(over: Partial<UpdateView> = {}): UpdateView {
  return {
    current: { version: "1.0.0", channel: "stable", commit: "abc", stamp: 0 },
    channel: "stable",
    nightlyCommit: "",
    state: "idle",
    message: "",
    canInstall: true,
    downloadPage: "https://github.com/Mark7888/open-app-localizer/releases",
    ...over,
  } as UpdateView;
}

/** An open, ready repository with one project, up to date with origin. */
export function repoState(over: Partial<RepoState> = {}): RepoState {
  return {
    owner: "me",
    name: "web",
    clonePath: "/a/repos/me/web",
    phase: "ready",
    clone: { phase: "", percent: 0 },
    branch: "main",
    remote: { branch: "main", upstream: "origin/main", hasUpstream: true, ahead: 0, behind: 0 },
    fetching: false,
    lastFetch: Date.now(),
    config: {
      status: "ok",
      projects: [
        {
          id: "p1",
          name: "web",
          path: "apps/web/locales",
          layout: "namespaced",
          primary: "en",
          primaryName: "English",
          literalDots: false,
          broken: false,
        },
      ],
      problems: [],
    },
    projectId: "p1",
    ...over,
  } as RepoState;
}

export const noLoss: Loss = { commits: [], changes: [] } as unknown as Loss;

/** A fresh mock of the api object in src/api. */
export function makeApi() {
  const listeners: ((s: RepoState) => void)[] = [];
  return {
    /** Sends a state as Go's repo:changed event would. */
    emitRepo: (s: RepoState) => listeners.forEach((fn) => fn(s)),
    system: {
      checkDependencies: vi.fn(async () => ok),
      info: vi.fn(async () => ({
        version: "1.0.0",
        channel: "stable",
        commit: "0123456789abcdef",
        os: "linux",
        arch: "amd64",
        appDir: "/a",
        logsDir: "/a/logs",
        license: "MPL-2.0",
        docsUrl: "https://example.test/docs",
        repoUrl: "https://example.test/repo",
      })),
      openURL: vi.fn(async () => {}),
      openLogsFolder: vi.fn(async () => {}),
    },
    settings: {
      get: vi.fn(async () => ({ settings: settings(), problem: "" })),
      save: vi.fn(async (s: Settings) => s),
    },
    repos: {
      listAdded: vi.fn(async () => [] as { owner: string; name: string }[]),
      listAvailable: vi.fn(async () => repoList),
      add: vi.fn(async (input: string) => ({ owner: "me", name: input.split("/").pop() ?? "" })),
      removalInfo: vi.fn(async () => ({ clonePath: "/a/repos/me/web", hasClone: false, loss: noLoss })),
      remove: vi.fn(async () => {}),
    },
    session: {
      open: vi.fn(async () => repoState()),
      retry: vi.fn(async () => repoState()),
      cancelClone: vi.fn(async () => {}),
      close: vi.fn(async () => {}),
      state: vi.fn(async () => repoState()),
      fetchNow: vi.fn(async () => repoState()),
      branches: vi.fn(async () => [
        { name: "main", local: true, remote: true, current: true },
        { name: "feature", local: false, remote: true, current: false },
      ]),
      localChanges: vi.fn(async () => []),
      switchBranch: vi.fn<(name: string, discard: boolean) => Promise<SwitchResult>>(
        async (name) => ({ switched: true, changes: [], state: repoState({ branch: name }) }) as unknown as SwitchResult,
      ),
      createBranch: vi.fn(async (name: string) => repoState({ branch: name })),
      pull: vi.fn(async () => ({ conflict: false, message: "", state: repoState() })),
      forcePullLoss: vi.fn(async () => noLoss),
      forcePull: vi.fn(async () => repoState()),
      push: vi.fn(async () => ({ rejected: false, state: repoState() })),
      unpushed: vi.fn(async () => []),
      openFolder: vi.fn(async () => {}),
      selectProject: vi.fn<(id: string) => Promise<RepoState>>(async (id) => repoState({ projectId: id })),
      folderChildren: vi.fn(async () => []),
      suggestions: vi.fn(async () => []),
      inspectFolder: vi.fn<(path: string) => Promise<Folder>>(async () => ({}) as Folder),
      addProjects: vi.fn(async () => repoState()),
      updateProject: vi.fn(async () => repoState()),
      relocateProject: vi.fn(async () => repoState()),
      removeProject: vi.fn(async () => repoState()),
      projectLanguages: vi.fn(async () => []),
      onChange: vi.fn((fn: (s: RepoState) => void) => {
        listeners.push(fn);
        return () => {
          listeners.splice(listeners.indexOf(fn), 1);
        };
      }),
    },
    clipboard: {
      copy: vi.fn(async () => {}),
    },
    updates: {
      status: vi.fn(async () => updateView()),
      check: vi.fn(async () => updateView({ state: "up_to_date" })),
      install: vi.fn(async () => updateView({ state: "downloading" })),
      onChange: vi.fn(() => () => {}),
    },
  };
}

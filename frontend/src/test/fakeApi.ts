import { vi } from "vitest";
import type { DepReport, RepoList, Settings, UpdateView } from "../api";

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

/** A fresh mock of the api object in src/api. */
export function makeApi() {
  return {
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
      remove: vi.fn(async () => {}),
    },
    updates: {
      status: vi.fn(async () => updateView()),
      check: vi.fn(async () => updateView({ state: "up_to_date" })),
      install: vi.fn(async () => updateView({ state: "downloading" })),
      onChange: vi.fn(() => () => {}),
    },
  };
}

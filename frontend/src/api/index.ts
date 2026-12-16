// The one place the frontend calls Go (CLAUDE.md): every call goes through
// the generated Wails bindings in wailsjs/, wrapped so that a failure is
// always an ApiError carrying Go's message.
import * as ReposBinding from "../../wailsjs/go/app/Repos";
import * as SettingsBinding from "../../wailsjs/go/app/Settings";
import * as SystemBinding from "../../wailsjs/go/app/System";
import * as UpdatesBinding from "../../wailsjs/go/app/Updates";
import type { app, config, github, tools, update } from "../../wailsjs/go/models";
import { EventsOn } from "../../wailsjs/runtime/runtime";

export type BuildInfo = app.BuildInfo;
export type SettingsState = app.SettingsState;
export type Settings = config.Settings;
export type Repo = config.Repo;
export type AvailableRepo = github.Repo;
export type RepoList = github.RepoList;
export type Dep = tools.Dep;
export type DepReport = tools.DepReport;
export type UpdateView = update.View;
export type Candidate = update.Candidate;
export type InstallRequest = update.InstallRequest;

export type Theme = "system" | "light" | "dark";
export type Channel = "stable" | "beta" | "nightly";

/** EventUpdateChanged in internal/app/events.go. */
export const EVENT_UPDATE_CHANGED = "update:changed";

/** An error from a Go call, with Go's message. */
export class ApiError extends Error {
  constructor(message: string, options?: { cause?: unknown }) {
    super(message, options);
    this.name = "ApiError";
  }
}

/** The text of anything thrown, for showing to the user. */
export function errorMessage(e: unknown): string {
  if (typeof e === "string") return e;
  if (e instanceof Error) return e.message;
  return String(e);
}

async function call<T>(fn: () => Promise<T>): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    // Wails rejects with Go's error string.
    throw new ApiError(errorMessage(e), { cause: e });
  }
}

export const api = {
  system: {
    checkDependencies: () => call(() => SystemBinding.CheckDependencies()),
    info: () => call(() => SystemBinding.Info()),
    openURL: (url: string) => call(() => SystemBinding.OpenURL(url)),
    openLogsFolder: () => call(() => SystemBinding.OpenLogsFolder()),
  },
  settings: {
    get: () => call(() => SettingsBinding.Get()),
    save: (s: Settings) => call(() => SettingsBinding.Save(s)),
  },
  repos: {
    listAdded: () => call(() => ReposBinding.ListAdded()),
    listAvailable: () => call(() => ReposBinding.ListAvailable()),
    add: (input: string) => call(() => ReposBinding.Add(input)),
    remove: (owner: string, name: string) => call(() => ReposBinding.Remove(owner, name)),
  },
  updates: {
    status: () => call(() => UpdatesBinding.Status()),
    check: () => call(() => UpdatesBinding.Check()),
    install: (req: InstallRequest) => call(() => UpdatesBinding.Install(req)),
    /** Calls fn with the updater's state whenever it changes; returns an unsubscribe function. */
    onChange: (fn: (v: UpdateView) => void) => EventsOn(EVENT_UPDATE_CHANGED, (v: UpdateView) => fn(v)),
  },
};

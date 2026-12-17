// The one place the frontend calls Go (CLAUDE.md): every call goes through
// the generated Wails bindings in wailsjs/, wrapped so that a failure is
// always an ApiError carrying Go's message.
import * as ReposBinding from "../../wailsjs/go/app/Repos";
import * as SessionBinding from "../../wailsjs/go/app/Session";
import * as SettingsBinding from "../../wailsjs/go/app/Settings";
import * as SystemBinding from "../../wailsjs/go/app/System";
import * as UpdatesBinding from "../../wailsjs/go/app/Updates";
import type { app, config, github, gitx, project, tools, update } from "../../wailsjs/go/models";
import { ClipboardSetText, EventsOn } from "../../wailsjs/runtime/runtime";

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

export type RemovalInfo = app.RemovalInfo;
export type RepoState = app.RepoState;
export type ProjectInfo = app.ProjectInfo;
export type PullResult = app.PullResult;
export type PushResult = app.PushResult;
export type SwitchResult = app.SwitchResult;
export type Branch = gitx.Branch;
export type Change = gitx.Change;
export type Commit = gitx.Commit;
export type Loss = gitx.Loss;
export type FolderDir = project.Dir;
export type Folder = project.Folder;
export type ProjectInput = project.Input;
export type Language = project.Language;
export type Layout = "flat" | "namespaced";

export type Theme = "system" | "light" | "dark";
export type Channel = "stable" | "beta" | "nightly";

/** EventUpdateChanged in internal/app/events.go. */
export const EVENT_UPDATE_CHANGED = "update:changed";
/** EventRepoChanged in internal/app/events.go. */
export const EVENT_REPO_CHANGED = "repo:changed";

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
    removalInfo: (owner: string, name: string) => call(() => ReposBinding.RemovalInfo(owner, name)),
    remove: (owner: string, name: string) => call(() => ReposBinding.Remove(owner, name)),
  },
  session: {
    open: (owner: string, name: string) => call(() => SessionBinding.Open(owner, name)),
    retry: () => call(() => SessionBinding.Retry()),
    cancelClone: () => call(() => SessionBinding.CancelClone()),
    close: () => call(() => SessionBinding.Close()),
    state: () => call(() => SessionBinding.State()),
    fetchNow: () => call(() => SessionBinding.FetchNow()),
    branches: () => call(() => SessionBinding.Branches()),
    localChanges: () => call(() => SessionBinding.LocalChanges()),
    switchBranch: (name: string, discard: boolean) => call(() => SessionBinding.SwitchBranch(name, discard)),
    createBranch: (name: string) => call(() => SessionBinding.CreateBranch(name)),
    pull: () => call(() => SessionBinding.Pull()),
    forcePullLoss: () => call(() => SessionBinding.ForcePullLoss()),
    forcePull: () => call(() => SessionBinding.ForcePull()),
    push: () => call(() => SessionBinding.Push()),
    unpushed: () => call(() => SessionBinding.Unpushed()),
    openFolder: () => call(() => SessionBinding.OpenFolder()),
    selectProject: (id: string) => call(() => SessionBinding.SelectProject(id)),
    folderChildren: (rel: string) => call(() => SessionBinding.FolderChildren(rel)),
    suggestions: () => call(() => SessionBinding.Suggestions()),
    inspectFolder: (rel: string) => call(() => SessionBinding.InspectFolder(rel)),
    addProjects: (inputs: ProjectInput[]) => call(() => SessionBinding.AddProjects(inputs)),
    updateProject: (id: string, input: ProjectInput) => call(() => SessionBinding.UpdateProject(id, input)),
    relocateProject: (id: string, path: string) => call(() => SessionBinding.RelocateProject(id, path)),
    removeProject: (id: string, deleteSnapshots: boolean) => call(() => SessionBinding.RemoveProject(id, deleteSnapshots)),
    projectLanguages: (id: string) => call(() => SessionBinding.ProjectLanguages(id)),
    /** Calls fn with the open repository's state whenever it changes; returns an unsubscribe function. */
    onChange: (fn: (s: RepoState) => void) => EventsOn(EVENT_REPO_CHANGED, (s: RepoState) => fn(s)),
  },
  clipboard: {
    /** Puts text on the system clipboard. */
    copy: (text: string) =>
      call(async () => {
        if (!(await ClipboardSetText(text))) throw new Error("the clipboard did not accept the text");
      }),
  },
  updates: {
    status: () => call(() => UpdatesBinding.Status()),
    check: () => call(() => UpdatesBinding.Check()),
    install: (req: InstallRequest) => call(() => UpdatesBinding.Install(req)),
    /** Calls fn with the updater's state whenever it changes; returns an unsubscribe function. */
    onChange: (fn: (v: UpdateView) => void) => EventsOn(EVENT_UPDATE_CHANGED, (v: UpdateView) => fn(v)),
  },
};

// The one place the frontend calls Go (CLAUDE.md): every call goes through
// the generated Wails bindings in wailsjs/, wrapped so that a failure is
// always an ApiError carrying Go's message.
import * as EditorBinding from "../../wailsjs/go/app/Editor";
import * as ReposBinding from "../../wailsjs/go/app/Repos";
import * as SessionBinding from "../../wailsjs/go/app/Session";
import * as SettingsBinding from "../../wailsjs/go/app/Settings";
import * as SystemBinding from "../../wailsjs/go/app/System";
import * as UpdatesBinding from "../../wailsjs/go/app/Updates";
import { config } from "../../wailsjs/go/models";
import type { app, editor, github, gitx, i18n, project, resolve, tools, update, validate } from "../../wailsjs/go/models";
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

export type EditorOverview = app.EditorOverview;
/** EditorChange in internal/app/editor.go; sent only as an event, so Wails generates no model for it. */
export interface EditorChange {
  /** Changed paths relative to the repository root; empty when the whole project should be re-read. */
  files: string[];
  /** A change made outside the app (another editor, git). */
  outside: boolean;
}
export type LanguageEntry = editor.LanguageEntry;
export type EditorView = editor.View;
export type Row = editor.Row;
export type Cell = editor.Cell;
export type RowProblem = editor.RowProblem;
export type FileInfo = editor.FileInfo;
export type Problem = validate.Problem;
export type KnownLanguage = i18n.KnownLanguage;
export type UIState = config.UIState;

export type ResolveState = resolve.State;
export type StepInfo = resolve.StepInfo;
export type RenameRow = resolve.Rename;
export type RenameCandidate = resolve.Candidate;
export type ResolveToken = resolve.Token;
export type ApplyInfo = app.ApplyInfo;
export type ApplyResult = app.ApplyResult;
export type UndoResult = app.UndoResult;
/** A token of the project in every language (config.TokenRef). */
export interface TokenRef {
  ns: string;
  path: string;
  lang?: string;
}
/** A removed primary key and the added key it may have become (config.RenamePair). */
export interface RenamePair {
  from: TokenRef;
  to: TokenRef;
}
/** How a token is translated in step 4 (SPEC §12.5). */
export type Mode = "manual" | "automatic";
/** The mode chosen for one primary token in one language (app.ModeChoice). */
export interface ModeChoice {
  ns: string;
  path: string;
  lang: string;
  mode: Mode;
}
/** A token's state against its snapshot (SPEC §10.2). */
export type TokenState = "unchanged" | "added" | "changed" | "deleted" | "missing";

export type Theme = "system" | "light" | "dark";
export type Channel = "stable" | "beta" | "nightly";

/** EventUpdateChanged in internal/app/events.go. */
export const EVENT_UPDATE_CHANGED = "update:changed";
/** EventRepoChanged in internal/app/events.go. */
export const EVENT_REPO_CHANGED = "repo:changed";
/** EventEditorChanged in internal/app/events.go. */
export const EVENT_EDITOR_CHANGED = "editor:changed";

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
    unfinishedProjects: () => call(() => SessionBinding.UnfinishedProjects()),
    /** Calls fn with the open repository's state whenever it changes; returns an unsubscribe function. */
    onChange: (fn: (s: RepoState) => void) => EventsOn(EVENT_REPO_CHANGED, (s: RepoState) => fn(s)),
  },
  editor: {
    overview: () => call(() => EditorBinding.Overview()),
    view: (lang: string) => call(() => EditorBinding.View(lang)),
    setValue: (lang: string, ns: string, path: string, value: string) => call(() => EditorBinding.SetValue(lang, ns, path, value)),
    setMissing: (lang: string, ns: string, path: string) => call(() => EditorBinding.SetMissing(lang, ns, path)),
    approve: (lang: string, ns: string, path: string) => call(() => EditorBinding.Approve(lang, ns, path)),
    revert: (lang: string, ns: string, path: string) => call(() => EditorBinding.Revert(lang, ns, path)),
    knownLanguages: () => call(() => EditorBinding.KnownLanguages()),
    addLanguage: (code: string) => call(() => EditorBinding.AddLanguage(code)),
    languageFiles: (code: string) => call(() => EditorBinding.LanguageFiles(code)),
    removeLanguage: (code: string) => call(() => EditorBinding.RemoveLanguage(code)),
    useLiteralDots: () => call(() => EditorBinding.UseLiteralDots()),
    saveUI: (ui: UIState) => call(() => EditorBinding.SaveUI(ui)),
    undo: (lang: string, ns: string) => call(() => EditorBinding.Undo(lang, ns)),
    redo: (lang: string, ns: string) => call(() => EditorBinding.Redo(lang, ns)),
    approveAll: (lang: string) => call(() => EditorBinding.ApproveAll(lang)),
    revertAll: (lang: string) => call(() => EditorBinding.RevertAll(lang)),
    deleteKey: (lang: string, ns: string, path: string) => call(() => EditorBinding.DeleteKey(lang, ns, path)),
    confirmRenames: (pairs: RenamePair[]) => call(() => EditorBinding.ConfirmRenames(pairs.map((p) => config.RenamePair.createFrom(p)))),
    declineRenames: (pairs: RenamePair[]) => call(() => EditorBinding.DeclineRenames(pairs.map((p) => config.RenamePair.createFrom(p)))),
    acceptDeletions: (refs: TokenRef[]) => call(() => EditorBinding.AcceptDeletions(refs.map((r) => config.TokenRef.createFrom(r)))),
    restoreDeletion: (ns: string, path: string) => call(() => EditorBinding.RestoreDeletion(ns, path)),
    startTranslations: (choices: ModeChoice[]) => call(() => EditorBinding.StartTranslations(choices)),
    addMissingKeys: () => call(() => EditorBinding.AddMissingKeys()),
    applyInfo: () => call(() => EditorBinding.ApplyInfo()),
    apply: (message: string) => call(() => EditorBinding.Apply(message)),
    /** Calls fn when the selected project's files change; returns an unsubscribe function. */
    onChange: (fn: (c: EditorChange) => void) => EventsOn(EVENT_EDITOR_CHANGED, (c: EditorChange) => fn(c)),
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

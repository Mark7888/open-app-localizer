import { vi } from "vitest";
import type {
  AIEstimate,
  AIHistory,
  AIModel,
  AIRequest,
  AIRunState,
  KeyStatus,
  LocalSettings,
  RepoAIConfig,
  ApplyInfo,
  ApplyResult,
  DepReport,
  EditorChange,
  EditorOverview,
  EditorView,
  Folder,
  KnownLanguage,
  LanguageEntry,
  Loss,
  Problem,
  RepoList,
  RenamePair,
  RepoState,
  ResolveState,
  Row,
  TokenRef,
  UndoResult,
  Settings,
  ModeChoice,
  SwitchResult,
  UIState,
  UpdateView,
} from "../api";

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

/** The default AI settings (ai.Config.Normalize of nothing). */
export function aiConfig(over: Partial<Settings["ai"]> = {}): Settings["ai"] {
  return {
    translator: { model: "", advanced: { provider: {} } },
    reviewer: { model: "", advanced: { provider: {} } },
    maxRounds: 3,
    ...over,
  } as Settings["ai"];
}

export function settings(over: Partial<Settings> = {}): Settings {
  return { version: 1, theme: "system", updateChannel: "stable", firstRunDone: true, singleLineCells: false, ai: aiConfig(), ...over } as Settings;
}

export const models: AIModel[] = [
  { id: "openai/gpt-x", name: "GPT X", promptPrice: 2, completionPrice: 8, contextLength: 128000, reasoning: true },
  { id: "anthropic/claude-y", name: "Claude Y", promptPrice: 3, completionPrice: 15, contextLength: 200000, reasoning: true },
] as AIModel[];

/** An AI run's state. */
export function aiRun(over: Partial<AIRunState> = {}, progress: Partial<AIRunState["progress"]> = {}): AIRunState {
  return {
    running: true,
    cancelled: false,
    finished: false,
    ...over,
    progress: {
      kind: "translate",
      languages: [{ lang: "de", name: "German", tokens: 2, done: 0, chunks: 1, chunksDone: 0 }],
      lang: "de",
      phase: "translating",
      model: "openai/gpt-x",
      round: 1,
      maxRounds: 3,
      tokens: 2,
      done: 0,
      cost: 0.01,
      costKnown: true,
      passed: 0,
      minor: 0,
      rejected: 0,
      failed: 0,
      ...progress,
    },
  } as AIRunState;
}

export function aiEstimate(over: Partial<AIEstimate> = {}): AIEstimate {
  return {
    kind: "translate",
    estimate: { min: 0.03, max: 0.15, known: true, tokens: 2, requests: 2 },
    cap: 0.45,
    languages: ["de"],
    translator: "openai/gpt-x",
    reviewer: "anthropic/claude-y",
    maxRounds: 3,
    ...over,
  } as AIEstimate;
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

const SEP = "\u001f";
const NS_SEP = "\u001e";

/** A token or node row; path is the key's parts, ns the namespace ("" in a flat project). */
export function row(over: Omit<Partial<Row>, "path"> & { path: string[] }): Row {
  const { path, ...rest } = over;
  const ns = rest.ns ?? "";
  const id = ns + NS_SEP + path.join(SEP);
  const parentPath = path.slice(0, -1);
  return {
    id,
    parent: parentPath.length ? ns + NS_SEP + parentPath.join(SEP) : "",
    depth: path.length - 1,
    kind: "token",
    ns,
    path: path.join(SEP),
    key: path[path.length - 1] ?? "",
    dotted: path.join("."),
    plural: "",
    leftProblems: [],
    rightProblems: [],
    ...rest,
  } as Row;
}

export function language(over: Partial<LanguageEntry> & { code: string }): LanguageEntry {
  return {
    name: over.code,
    file: `${over.code}.json`,
    primary: false,
    counts: { added: 0, changed: 0, deleted: 0, missing: 0 },
    errors: 0,
    warnings: 0,
    ...over,
  } as LanguageEntry;
}

/** A stepper at the given step; the counts follow from the lists given. */
export function resolveState(over: Partial<ResolveState> = {}): ResolveState {
  const r = {
    current: 5,
    changes: [],
    renames: [],
    deletions: [],
    translations: [],
    missing: 0,
    absent: 0,
    toApprove: 0,
    problems: 0,
    canApply: false,
    ...over,
  } as unknown as ResolveState;
  const counts = [
    r.changes.reduce((n, c) => n + c.count, 0),
    r.renames.length,
    r.deletions.length,
    r.translations.length + r.missing + r.toApprove + r.problems,
  ];
  r.steps = counts.map((count, i) => ({
    step: i + 1,
    count,
    status: i + 1 === r.current ? "current" : i + 1 > r.current && count > 0 ? "waiting" : "done",
  })) as ResolveState["steps"];
  return r;
}

/** English primary and German, with a changed, a missing and a nested key. */
export function editorOverview(over: Partial<EditorOverview> = {}): EditorOverview {
  return {
    projectId: "p1",
    languages: [
      language({ code: "en", name: "English", primary: true, counts: { added: 0, changed: 1, deleted: 0, missing: 0 } }),
      language({ code: "de", name: "German", counts: { added: 0, changed: 0, deleted: 0, missing: 1 }, warnings: 1 }),
    ],
    strays: [],
    problems: [] as Problem[],
    unfinished: true,
    collision: false,
    namespaced: false,
    ui: { language: "", collapsed: [], filters: [], problemsOpen: false } as UIState,
    resolve: resolveState({ current: 1, changes: [{ lang: "de", count: 1 }] as never }),
    ...over,
  } as EditorOverview;
}

export function editorView(over: Partial<EditorView> = {}): EditorView {
  return {
    lang: "de",
    primary: "en",
    rows: [
      row({
        path: ["title"],
        left: { kind: "string", value: "Hello", state: "changed", present: true, previous: "Hi" },
        right: { kind: "string", value: "Hallo", state: "unchanged", present: true },
      }),
      row({
        path: ["home"],
        kind: "node",
        left: { kind: "object", value: "", state: "unchanged", present: true },
        right: { kind: "object", value: "", state: "unchanged", present: true },
      }),
      row({
        path: ["home", "cta"],
        left: { kind: "string", value: "Start", state: "unchanged", present: true },
        right: { kind: "null", value: "", state: "missing", present: true },
      }),
      row({
        path: ["extra"],
        right: { kind: "string", value: "Extra", state: "unchanged", present: true },
      }),
    ],
    leftFiles: [{ ns: "", rel: "locales/en.json", readOnly: false, error: "", exists: true }],
    rightFiles: [{ ns: "", rel: "locales/de.json", readOnly: false, error: "", exists: true }],
    ...over,
  } as EditorView;
}

/** A fresh mock of the api object in src/api. */
export function makeApi() {
  const listeners: ((s: RepoState) => void)[] = [];
  const editorListeners: ((c: EditorChange) => void)[] = [];
  const aiListeners: ((s: AIRunState) => void)[] = [];
  return {
    /** Sends a run state as Go's ai:changed event would. */
    emitAI: (s: AIRunState) => aiListeners.forEach((fn) => fn(s)),
    /** Sends a change as Go's editor:changed event would. */
    emitEditor: (c: EditorChange) => editorListeners.forEach((fn) => fn(c)),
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
      unfinishedProjects: vi.fn(async () => [] as string[]),
      onChange: vi.fn((fn: (s: RepoState) => void) => {
        listeners.push(fn);
        return () => {
          listeners.splice(listeners.indexOf(fn), 1);
        };
      }),
    },
    editor: {
      overview: vi.fn(async () => editorOverview()),
      view: vi.fn(async (lang: string) => editorView({ lang })),
      setValue: vi.fn<(lang: string, ns: string, path: string, value: string) => Promise<EditorOverview>>(async () => editorOverview()),
      setMissing: vi.fn(async () => editorOverview()),
      approve: vi.fn<(lang: string, ns: string, path: string) => Promise<EditorOverview>>(async () => editorOverview()),
      revert: vi.fn<(lang: string, ns: string, path: string) => Promise<EditorOverview>>(async () => editorOverview()),
      knownLanguages: vi.fn(
        async () =>
          [
            { code: "fr", name: "French" },
            { code: "pt-BR", name: "Portuguese (Brazil)" },
          ] as KnownLanguage[],
      ),
      addLanguage: vi.fn(async (code: string) =>
        editorOverview({ languages: [...editorOverview().languages, language({ code, counts: { added: 0, changed: 0, deleted: 0, missing: 3 } })] }),
      ),
      languageFiles: vi.fn(async (code: string) => [`locales/${code}.json`, `locales/.oal/${code}.json`]),
      removeLanguage: vi.fn(async () => editorOverview({ languages: editorOverview().languages.slice(0, 1) })),
      useLiteralDots: vi.fn(async () => repoState()),
      saveUI: vi.fn(async () => {}),
      undo: vi.fn<(lang: string, ns: string) => Promise<UndoResult>>(async () => ({ done: true, label: "x", overview: editorOverview() }) as UndoResult),
      redo: vi.fn<(lang: string, ns: string) => Promise<UndoResult>>(async () => ({ done: true, label: "x", overview: editorOverview() }) as UndoResult),
      approveAll: vi.fn<(lang: string) => Promise<EditorOverview>>(async () => editorOverview()),
      revertAll: vi.fn<(lang: string) => Promise<EditorOverview>>(async () => editorOverview()),
      deleteKey: vi.fn<(lang: string, ns: string, path: string) => Promise<EditorOverview>>(async () => editorOverview()),
      confirmRenames: vi.fn<(pairs: RenamePair[]) => Promise<EditorOverview>>(async () => editorOverview()),
      declineRenames: vi.fn<(pairs: RenamePair[]) => Promise<EditorOverview>>(async () => editorOverview()),
      acceptDeletions: vi.fn<(refs: TokenRef[]) => Promise<EditorOverview>>(async () => editorOverview()),
      restoreDeletion: vi.fn<(ns: string, path: string) => Promise<EditorOverview>>(async () => editorOverview()),
      startTranslations: vi.fn<(choices: ModeChoice[]) => Promise<EditorOverview>>(async () => editorOverview()),
      addMissingKeys: vi.fn(async () => editorOverview()),
      applyInfo: vi.fn(
        async () =>
          ({
            message: "i18n: add 1 key; update de",
            summary: { added: 1, changed: 0, renamed: 0, deleted: 0, languages: ["de"] },
            files: [{ path: "locales/de.json", kind: "modified" }],
            author: { name: "Me", email: "me@example.com" },
            authorError: "",
            unfinished: false,
          }) as unknown as ApplyInfo,
      ),
      apply: vi.fn<(message: string) => Promise<ApplyResult>>(async () => ({ state: repoState(), overview: editorOverview({ unfinished: false, resolve: resolveState({ canApply: true }) }) }) as ApplyResult),
      onChange: vi.fn((fn: (c: EditorChange) => void) => {
        editorListeners.push(fn);
        return () => {
          editorListeners.splice(editorListeners.indexOf(fn), 1);
        };
      }),
    },
    ai: {
      keyStatus: vi.fn(async () => ({ set: true }) as KeyStatus),
      saveKey: vi.fn<(key: string) => Promise<KeyStatus>>(async () => ({ set: true }) as KeyStatus),
      removeKey: vi.fn(async () => ({ set: false }) as KeyStatus),
      models: vi.fn<(refresh: boolean) => Promise<AIModel[]>>(async () => models),
      repoConfig: vi.fn(async () => ({ global: aiConfig({ translator: { model: "openai/gpt-x", advanced: { provider: {} } } as never }), override: {}, effective: aiConfig() }) as unknown as RepoAIConfig),
      saveRepoOverride: vi.fn(async () => ({ global: aiConfig(), override: {}, effective: aiConfig() }) as unknown as RepoAIConfig),
      resetRepoOverride: vi.fn(async () => ({ global: aiConfig(), override: {}, effective: aiConfig() }) as unknown as RepoAIConfig),
      local: vi.fn(async () => ({ version: 1, context: "", glossary: [] }) as unknown as LocalSettings),
      saveLocal: vi.fn(async (l: LocalSettings) => l),
      estimate: vi.fn<(r: AIRequest) => Promise<AIEstimate>>(async () => aiEstimate()),
      start: vi.fn<(r: AIRequest) => Promise<AIRunState>>(async () => aiRun()),
      state: vi.fn(async () => aiRun({ running: false })),
      cancel: vi.fn(async () => {}),
      answerCap: vi.fn<(goOn: boolean) => Promise<void>>(async () => {}),
      history: vi.fn<(lang: string, ns: string, path: string) => Promise<AIHistory>>(
        async () =>
          ({
            ref: { lang: "de", ns: "", path: "title" },
            kind: "translate",
            status: "rejected",
            value: "Hallo",
            calls: [
              { role: "translator", model: "openai/gpt-x", round: 1, output: "Hallo", usage: { promptTokens: 100, completionTokens: 10, cost: 0.002, costKnown: true }, keys: 1 },
              {
                role: "reviewer",
                model: "anthropic/claude-y",
                round: 1,
                verdict: { pass: false, severity: "major", reason: "Too informal.", suggestedFix: "Guten Tag" },
                usage: { promptTokens: 120, completionTokens: 30, cost: 0.003, costKnown: true },
                keys: 1,
              },
            ],
            at: 0,
          }) as unknown as AIHistory,
      ),
      onChange: vi.fn((fn: (s: AIRunState) => void) => {
        aiListeners.push(fn);
        return () => {
          aiListeners.splice(aiListeners.indexOf(fn), 1);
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

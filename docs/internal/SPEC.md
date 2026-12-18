# Open App Localizer — Specification

**Status:** implemented in v1 (phases 1–5 of `PLAN.md`); checked against the code on 2026-12-17.
**Repository:** `github.com/Mark7888/open-app-localizer` · **Bundle ID:** `com.mark7888.openapplocalizer` · **License:** MPL-2.0 · **Default branch:** `master`

This document is the source of truth for behaviour. Code and comments cite it as
`SPEC §n` (for example `SPEC §10.3`). When behaviour changes, this file changes in
the same PR.

---

## Contents

1. [Purpose and principles](#1-purpose-and-principles)
2. [Tech stack and platforms](#2-tech-stack-and-platforms)
3. [External tools: `git` and `gh`](#3-external-tools-git-and-gh)
4. [App data, settings and secrets](#4-app-data-settings-and-secrets)
5. [First run](#5-first-run)
6. [Repository list](#6-repository-list)
7. [Git integration](#7-git-integration)
8. [Projects and `.openapplocalizer.json`](#8-projects-and-openapplocalizerjson)
9. [The file model (i18next)](#9-the-file-model-i18next)
10. [Snapshots and the state model](#10-snapshots-and-the-state-model)
11. [The repository screen and the editor](#11-the-repository-screen-and-the-editor)
12. [The resolve flow (stepper)](#12-the-resolve-flow-stepper)
13. [Validation and the problems panel](#13-validation-and-the-problems-panel)
14. [AI translation and review](#14-ai-translation-and-review)
15. [Undo and redo](#15-undo-and-redo)
16. [Keyboard shortcuts](#16-keyboard-shortcuts)
17. [Apply, commit and push](#17-apply-commit-and-push)
18. [Settings screens](#18-settings-screens)
19. [App UI: theme, language, window](#19-app-ui-theme-language-window)
20. [Releases and updates](#20-releases-and-updates)
21. [Logging and privacy](#21-logging-and-privacy)
22. [Testing](#22-testing)
23. [Documentation site](#23-documentation-site)
24. [Later (out of scope for v1)](#24-later-out-of-scope-for-v1)
25. [Glossary](#25-glossary)

---

## 1. Purpose and principles

Open App Localizer (OAL) is a desktop app that keeps the i18next JSON translation
files of a GitHub repository in sync with a **primary language**. It detects what
changed since the last approved state, walks the user through reviewing those
changes, translates new and changed strings (manually or with LLMs through
OpenRouter), and commits and pushes the result.

Principles:

1. **As easy to use as possible.** One obvious next action at any moment (the
   stepper, §12). Only actions that can be taken now are enabled.
2. **Nothing lives only in memory.** All work in progress is on disk, in the
   working tree and the snapshot files (§10). A crash or restart loses nothing
   except undo history (§15).
3. **Not a git client.** OAL does the few git operations its workflow needs
   (§7). Anything else (real conflicts, history surgery) is the user's job in
   their own tools; OAL shows the clone's path and gets out of the way.
4. **Nothing unfinished is committed.** Apply is blocked while any problem or
   unresolved change exists (§13, §17).
5. **Visible errors.** Every failure (git, gh, AI model, file parse) is shown in
   the UI with the reason; nothing fails silently.

## 2. Tech stack and platforms

| Area | Choice |
|---|---|
| Desktop shell | **Wails v2**, single window |
| Backend | **Go 1.26** (`GOTOOLCHAIN=auto`). No HTTP framework: the frontend calls Go through Wails-generated TypeScript bindings; Go pushes state to the UI with Wails events (fetch finished, file changed, AI progress, …). |
| Frontend | **React 19 + TypeScript + Vite**, built and embedded into the Go binary |
| UI library | **Chakra UI v3** |
| State | **Zustand** |
| Libraries | Use established libraries instead of hand-writing: e.g. a diff library (`diff-match-patch` / `jsdiff`) for character diffs, a virtualised tree/list library for the editor (§11.3). Each new dependency must have an MPL-compatible license (`CLAUDE.md`). |
| Git | The system `git` binary (§3) |
| GitHub | The `gh` CLI (§3). OAL stores no GitHub token. |
| LLM | OpenRouter through the official Go SDK **`github.com/OpenRouterTeam/go-sdk`** (beta: pin an exact version; expect breaking changes on upgrade) |
| CLDR plural rules | Embedded CLDR plural data (§9.6) |
| File watching | `fsnotify` |
| Secrets | OS keychain (`github.com/zalando/go-keyring` or equivalent) |
| Node (build) | Node 24+ |

**Platforms and artefacts** (§20): macOS arm64, macOS x64 (separate builds, no
universal binary), Windows x64 (portable `.exe` + NSIS installer), Linux amd64
and arm64 (plain binary in a `.tar.gz`).

**Linux runtime dependency:** WebKitGTK. Builds use the `webkit2_41` build tag
(webkit2gtk-4.1, needed on Ubuntu 24.04+ and other current distros). The install
docs list the package per distro (§23).

## 3. External tools: `git` and `gh`

### 3.1 Requirements

| Tool | Minimum | Why |
|---|---|---|
| `git` | **2.20** | Nothing in the plan needs newer; `status --porcelain=v2`, `commit --only`, `-c credential.helper=` are all older. |
| `gh` | **2.48.0** | `gh api --paginate --slurp` (collect all pages of the repo list into one JSON array) was added in 2.48.0. |

`gh` must be installed **and logged in to github.com** (`gh auth status` succeeds
for `github.com`). Only github.com is supported in v1 (§24).

### 3.2 Dependency check

Runs at every start, before anything else, and on the first-run screen (§5):

1. `git --version` → found and ≥ minimum.
2. `gh --version` → found and ≥ minimum.
3. `gh auth status --hostname github.com` → logged in.

Any failure shows a **blocking checklist screen**: each item with ✓/✗, the
detected version, what is wrong ("not found", "version 2.30 is too old, need
2.48.0 or newer", "not logged in"), install/login instructions per OS (with
links), and a **Check again** button. The app cannot be used until all pass.

### 3.3 Using `gh`

- **The GitHub token is never cached.** Whenever OAL needs a token (only the
  Nightly update channel, §20.3), it runs `gh auth token` fresh. (gh ≥ 2.103
  can issue short-lived, auto-refreshing tokens; a cached copy would expire.)
- Repo listing uses `gh api --paginate --slurp` (§6).
- All `gh` and `git` invocations run with a timeout, `GIT_TERMINAL_PROMPT=0`
  and no interactive input. Their stderr is captured for error messages (and
  must not leak tokens into logs, §21).

### 3.4 Git credentials

1. Every networked git command (`clone`, `fetch`, `pull`, `push`) first runs as
   plain `git`, using whatever the user's git already has (HTTPS credential
   helper or SSH).
2. If it fails with an **authentication** error, OAL retries that command
   **once** with gh as the credential helper for that invocation only:
   `git -c credential.helper= -c 'credential.helper=!gh auth git-credential' …`
   (the empty value first clears other helpers for this command).
3. The user's git configuration is **never modified**.
4. Clone URL: HTTPS (`https://github.com/<owner>/<repo>.git`).

The commit author is whatever the user's git config says (`user.name`,
`user.email`). If either is unset, the commit dialog (§17) shows an error with
the command to set it; OAL does not set it.

## 4. App data, settings and secrets

### 4.1 Location

The app folder is the OS-standard config directory (`os.UserConfigDir()`):

- macOS: `~/Library/Application Support/Open App Localizer/`
- Windows: `%APPDATA%\Open App Localizer\`
- Linux: `$XDG_CONFIG_HOME/open-app-localizer/` (default `~/.config/open-app-localizer/`)

The location is **fixed**; users cannot change it. Everything is JSON.

### 4.2 Layout

```
<app dir>/
  settings.json                      global settings (§18.1)
  repos.json                         the added repos and per-repo UI state
  repos/<owner>/<repo>/              the clones (§6.4)
  state/<owner>/<repo>/
    local.json                       repo-wide local settings: project context + glossary (§14.6)
    session/<branch>/<project-id>.json   restored session: declined renames, AI history,
                                         remembered UI state (§10.9, §14.5)
  logs/                              log files (§21)
```

Branch names are path-escaped for the file system.

### 4.3 Secrets

The **OpenRouter API key** is stored in the **OS keychain** (macOS Keychain,
Windows Credential Manager, Secret Service/libsecret on Linux), service
`com.mark7888.openapplocalizer`. It is never written to any file or log. No
GitHub token is stored (§3.3).

If the keychain is unavailable (e.g. Linux without a Secret Service), the AI
section of Settings shows an error explaining why the key cannot be saved; the
app works without AI (§14.12).

### 4.4 What lives where

| Setting | Where | Shared via git? |
|---|---|---|
| Theme, update channel, default models, default max AI rounds, UI flags | `settings.json` | no |
| OpenRouter API key | keychain | no |
| Added repos, last branch per repo, last project per repo | `repos.json` | no |
| Project context, glossary | `state/<repo>/local.json` | no |
| Session state (declined and confirmed renames, filled-in values, AI history, UI state) | `state/<repo>/session/…` | no |
| Projects, layouts, primary languages, key separator, repo-wide model and round overrides | `.openapplocalizer.json` in the repo | **yes** |
| Snapshots | `<project path>/.openapplocalizer/` in the repo | **yes** |

## 5. First run

One setup screen with a checklist, in order:

1. **git** installed and new enough (§3.2).
2. **gh** installed, new enough and logged in (§3.2).
3. **OpenRouter API key** (optional): input field + "Skip, add it later in
   Settings". The key is validated before saving with `GET /api/v1/key`
   (the key's own metadata), which costs nothing.
4. **Continue** → the repository list (§6).

Steps 1–2 also run at every later start; step 3 only on first run.

## 6. Repository list

### 6.1 Screen

The app always **starts on this screen** (it does not reopen the last repo).

- **Added repositories** at the top: the repos the user has added, each with
  name, owner, last-opened branch. Click → opens the repo screen (§11).
  Each has a **Remove** action (§6.5).
- **Add a repository:**
  - An input for a GitHub repo link (`https://github.com/owner/repo`,
    `github.com/owner/repo`, `owner/repo`; `.git` suffix allowed).
  - Lists of available repos, in three sections:
    - **Own** — repos owned by the user.
    - **Collaborator** — repos where the user is a collaborator.
    - **Organizations** — repos available through org membership, grouped by
      organization.
  - Source: `gh api --paginate --slurp "/user/repos?affiliation=owner,collaborator,organization_member&per_page=100"`,
    split into sections by `owner` and affiliation.
  - A search box filters all sections. A refresh button reloads the list.

### 6.2 Adding

Adding a repo puts it in `repos.json`. Cloning happens when it is first opened
(§6.3).

### 6.3 Opening

When a repo is opened:

1. If the clone folder is missing (first open, or deleted from disk), clone it
   (progress shown; cancellable). Cloning fails → error with the git output and
   a Retry button. The clone goes into a hidden sibling folder
   (`.<repo>.cloning`) and is renamed into place only when complete, so a
   cancelled or failed clone never leaves a half clone at the clone path; the
   temporary folder is deleted. If the clone folder exists but is not a git
   clone, OAL does not touch it: the repo screen shows an error (the user
   removes the repo, which deletes the folder, or deletes it by hand).
2. Fetch (§7.1). A failed fetch does not stop the opening.
3. Check out the remembered branch (or the default branch on first open). If
   the working tree has uncommitted changes, OAL stays on the current branch
   (and remembers it) rather than discarding anything; the skipped checkout is
   logged.
4. Load `.openapplocalizer.json`; if missing, run project setup (§8.3).
5. Restore the session for this repo/branch/project (§10.9).

### 6.4 Clone location

`<app dir>/repos/<owner>/<repo>/`. Fixed, not user-changeable. Users may look at
or edit files there with their own tools (OAL watches for changes, §10.7), but
must not move it. The repo screen shows the path with "Open folder" and "Copy
path" actions.

### 6.5 Removing

Remove → confirmation ("This deletes the local clone at <path>, including
unpushed commits and uncommitted changes: <list if any>") → deletes the clone,
the repo's `state/` folder and its `repos.json` entry. The loss list covers
commits on **any** local branch that no remote-tracking branch contains
(`git log --branches --not --remotes`), plus modified, deleted and untracked
files of the checked-out branch. If the repo is open, it is closed first. The
clone is deleted before the `repos.json` entry, so a failed deletion leaves
the repo listed and the removal can be retried.

## 7. Git integration

### 7.1 Fetching

- Fetch (`git fetch --prune origin`) runs **when a repo is opened**, **every 5
  minutes** while it is open, and on **Fetch now** (button + shortcut, §16).
- Only the open repo is fetched; others never are. The 5-minute timer runs
  only while the repo is open and stops when it is closed.
- A small status shows the last fetch time and a spinner while fetching. A
  failed fetch (offline, auth) shows a non-blocking warning with the reason.

### 7.2 Branches

The branch picker (top bar) lists local and remote branches together.

- **Choosing a branch** behaves like `git checkout <branch>`: a remote-only
  branch gets a local tracking branch.
- **Create branch:** name input, created from the current branch's HEAD, then
  checked out. Not pushed until the first push (§17.4), which sets upstream.
- **Switching with local changes** (uncommitted changes in the working tree,
  including unfinished resolve work): an "Are you sure?" dialog listing what
  will be lost, then `git reset --hard` + `git clean -fd` on the **whole working
  tree** before checkout. Undo history is cleared (§15.4). Unpushed commits stay
  on their branch (they are not lost by switching).
- The selected branch is remembered per repo (`repos.json`).

### 7.3 Remote status

After every fetch OAL computes ahead/behind against the upstream
(`git rev-list --left-right --count HEAD...@{u}`) and shows:

- **Behind (remote has new commits):** a warning bar "N new commits on origin"
  with a **Pull** button.
- **Ahead:** "N commits not pushed" with a **Push** button and a way to list
  them (§17.5).
- No upstream yet (new local branch): "Not published" with **Push**. The
  unpushed list then shows the commits no remote-tracking branch contains.

### 7.4 Pull

Before pulling, if **any project** has unfinished resolve work (§10.6), OAL
warns: "You have unfinished changes. It is safer to finish and apply them first.
Pull anyway?" The warning names the projects with unfinished work.

Pull runs **`git pull --rebase`**, explicit, so behaviour does not depend on the
user's `pull.rebase`/`pull.ff` config:

- Fast-forward with a clean tree → done.
- Dirty working tree whose changes don't touch files changed upstream → allowed.
  Uses `--autostash` so git stashes and re-applies the local changes.
- Local unpushed commits + new remote commits → local commits are rebased on top.
- **Anything git cannot do cleanly** (rebase conflict, autostash conflict,
  overwriting local changes) → OAL aborts the operation (`git rebase --abort` /
  restores the autostash) so the clone is back to where it was, then shows the
  **conflict dialog** (§7.5).

### 7.5 Conflict dialog

Only two options:

1. **Force pull:** `git reset --hard @{u}` + `git clean -fd`. The confirmation
   lists exactly what will be lost: unpushed commits (subject + hash),
   modified/deleted files, untracked files.
2. **Cancel:** shows the clone path (with Open folder / Copy path) and the text
   "Resolve this in your own git tool; Open App Localizer is not a git client."
   OAL re-checks the state on the next fetch or when files change.

### 7.6 Changes arriving mid-resolve

A pull or an outside edit during a resolve is allowed (after the warning in
§7.4). The resolve state is re-evaluated from disk (§10), and the stepper falls
back to an earlier step if needed (for example, a new non-primary change sends
it back to step 1).

## 8. Projects and `.openapplocalizer.json`

### 8.1 Projects

A **project** is one i18n folder in the repo with its own languages, primary
language and snapshots. A repo has one or more projects (monorepos: web app +
mobile app, …). Projects are fully independent: they are resolved, applied and
committed separately.

### 8.2 The repo config file

`.openapplocalizer.json` at the repo root, committed. It is read from the
**checked-out branch**, so different branches may have different projects or
settings.

```json
{
  "version": 1,
  "projects": [
    {
      "id": "7f3c…",
      "name": "web",
      "path": "apps/web/public/locales",
      "layout": "namespaced",
      "primary": "en",
      "keySeparator": "."
    }
  ],
  "ai": {
    "translatorModel": "…",
    "reviewerModel": "…",
    "translatorAdvanced": { },
    "reviewerAdvanced": { },
    "maxRounds": 3
  }
}
```

| Field | Meaning |
|---|---|
| `version` | Schema version of this file. |
| `projects[].id` | Stable random ID; local state is keyed by it. |
| `projects[].name` | Display name. Default: derived from the path (e.g. `apps/web/public/locales` → `web`: the nearest path segment that isn't a generic name like `locales`, `i18n`, `public`, `src`, `lang`, `translations`, `assets`). Editable. |
| `projects[].path` | i18n folder, relative to the repo root, `/`-separated. |
| `projects[].layout` | `flat` (`<path>/<code>.json`) or `namespaced` (`<path>/<code>/<namespace>.json`). |
| `projects[].primary` | Primary language code. |
| `projects[].keySeparator` | `"."` (default) or `false` (literal dots, §9.4). |
| `ai` | **Optional, repo-wide** overrides of the global AI defaults (§14.2). Present only when the user overrides; removed when they reset to global. Every field is optional: `translatorModel`, `reviewerModel` (empty: global), `translatorAdvanced`, `reviewerAdvanced` (replace that role's global Advanced options as a whole: `temperature`, `maxTokens`, `reasoningEffort`, `provider` with `order`, `allowFallbacks`, `sort`, `denyDataCollection`), `maxRounds` (1–10, 0: global). |

Rules:

- Project paths must be unique and must not be nested inside each other
  (validation error in setup, and an error banner on the repo screen listing
  every broken rule of the file).
- A project path must stay inside the repo, cannot be the repo root, and
  cannot be or lie inside `.git` or a `.openapplocalizer` snapshot folder.
- Project IDs are 16 random hex characters. IDs and names must be unique.
- OAL writes the file with 2-space indentation and a trailing newline. In
  the `ai` object it writes only the keys above and keeps every other key as
  it is; an `ai` value that cannot be read is reported in repo settings and
  the global settings apply.
- Project context and glossary are **not** in this file (they are local, §14.6).
- An unknown `version`, or a file that is not valid JSON, is an error shown on
  the repo screen with the parse error. OAL does not overwrite it.

### 8.3 Project setup (repo without config, or "Add project")

1. **Pick the folder** from an in-app folder tree of the clone (not the OS
   dialog). OAL **suggests** candidates: folders containing `*.json` files named
   like language codes, or language-code subfolders containing `*.json`
   (common names: `locales`, `i18n`, `lang`, `translations`, `public/locales`,
   `src/locales`, …). The user can pick **several** folders at once (several
   projects).
2. **Layout:** detected (flat vs namespaced) and shown as "Detected: … — is this
   right?" with the option to change it. A folder mixing both layouts is an
   error.
3. **Primary language:** a list of the detected languages. Default suggestion
   `en` if present.
4. **Name:** pre-filled from the path, editable.
5. **Key separator:** `.` by default, with a choice of literal dots in the
   setup step itself. If a dotted/nested collision is found later (§9.4),
   OAL asks whether the project uses literal dots.
6. Save: writes `.openapplocalizer.json` to the working tree. It is committed by
   the first Apply (§17).
7. **Baseline:** snapshots are created as described in §10.5.

### 8.4 Switching projects

A **project dropdown** in the top bar, next to the branch picker. The last
project per repo is remembered.

### 8.5 Changing a project later (repo settings)

- **Primary language, folder, layout, name, key separator** can be changed.
- Changing the **primary language** rebuilds the snapshots the way first setup
  does (§10.5).
- Changing the **folder** moves the project. Snapshots are expected under the new
  folder. If they're missing there, the baseline runs.
- **Remove project:** removes it from the config file. Asks whether to also
  delete its `.openapplocalizer/` snapshot folder (language files are never
  deleted by this).
- **Add project:** runs §8.3.

### 8.6 A project folder that no longer exists

For example, the folder was moved or deleted in a commit. The project is shown
as **broken** when its folder does not exist, or holds no language files for
its layout (a commit moved the language files away but left the snapshot
folder behind). It offers:

- **Relocate…**: pick the new folder. Its snapshot folder moves with it if it
  exists at the old location; otherwise the baseline runs.
- **Remove project**.

## 9. The file model (i18next)

The target is **i18next JSON v4**.

### 9.1 Layouts and file names

- `flat`: `<path>/<code>.json`.
- `namespaced`: `<path>/<code>/<namespace>.json`. Namespaces are taken from the
  primary language's folder.
- The snapshot folder `<path>/.openapplocalizer/` is always ignored when scanning.
- Files that don't match the layout (wrong extension, unknown structure) are
  listed as warnings in the problems panel and otherwise ignored.

### 9.2 Language codes

- **BCP 47**, hyphen-separated: language (`en`), language + region (`en-US`,
  `pt-BR`), script (`zh-Hant`, `sr-Latn`), and so on. Validated with
  `golang.org/x/text/language`. The file name must be the code exactly (case as
  written, e.g. `pt-BR.json`).
- The primary language subtag must be two letters, or three letters that have
  an English display name. This keeps names like `app.json` or `res/` from
  passing as obscure ISO 639-3 codes. Deprecated codes are not replaced.
- **Underscores are not allowed** (`pt_BR.json` → unknown file).
- A file or folder whose name is not a valid code → **warning** in the file list
  ("unknown language file, ignored") and in the problems panel. It is not parsed.
- Display name: the **English** name (from `golang.org/x/text/language/display`) ("German (de.json)", "Portuguese (Brazil)
  (pt-BR.json)"; for namespaced projects "German (de)").

### 9.3 Values

| JSON value | Treatment |
|---|---|
| string | A translatable token. `""` is a valid value. |
| object | A tree node (nested keys). |
| array | Each element is a token (`steps.0`, `steps.1`, …) under the array node. Elements may be strings or objects. |
| `null` | **Missing**: needs a translation (§10.4). At runtime i18next falls back to the fallback language. |
| number, boolean | **Error** (not part of the format). Blocks Apply. |

**Arrays of different length:** a non-primary array whose length differs from
the primary's is a **warning that blocks Apply**. An insertion in the middle of
a primary array shows up as a chain of index changes. That's accepted
(element-wise model).

### 9.4 Keys: nesting, dots and the key separator

- With `keySeparator: "."` (default), nested objects are shown as a tree. A flat
  key containing dots (`"home.title": "…"`) is shown as **one token labelled
  with its dotted name** at the level where it sits.
- **Collision:** a flat dotted key and a nested path that resolve to the same
  key in one file (`"home.title"` and `{"home":{"title"}}`) is an **error**.
  Only values collide: a dotted key next to an object of the same name
  (`"home.title"` and `{"home":{"subtitle"}}`) is fine. On the first collision,
  OAL asks "Does this project use literal dots (`keySeparator: false`)?".
  Yes → saves `keySeparator: false` to the project config and the error goes
  away. No → the collision stays an error and the question is not asked again
  while the project stays open.
- With `keySeparator: false`, dotted keys are literal and shown as one leaf each.
- The mode can also be switched manually in repo settings, at any time. OAL
  suggests literal mode only when there is a collision.

### 9.5 Placeholders and markup

Recognised in values (default i18next syntax):

- Interpolation `{{name}}`, including formats `{{value, number}}`.
- Nesting `$t(key)` and `$t(key, { … })`.
- Trans tags: indexed `<1>…</1>` and named `<strong>…</strong>`, self-closing `<br/>`.

Validation:

- Each non-primary value must contain **exactly the same set** of
  interpolation variables, `$t()` references and tags as the primary value.
  Order may differ. A mismatch is an **error** that blocks Apply.
- **Plural forms** are compared with the primary's `_other` form (or the same
  form when the primary has it), ignoring `{{count}}`: a language's `_one`
  form may say "one item" instead of "{{count}} item".
- A `$t(key)` that points at a key that does not exist (in the same language,
  same namespace or `ns:key`) is a **warning** that blocks Apply.

### 9.6 Plurals

Plural keys use i18next v4 CLDR suffixes: `_zero`, `_one`, `_two`, `_few`,
`_many`, `_other`, and ordinal `_ordinal_one`, … `_ordinal_other`. A **plural
group** is a base key with at least one plural suffix in the primary.

For each plural group, the **expected suffixes per language come from that
language's CLDR plural rules** (embedded CLDR data):

- Missing forms the language needs → missing (`null`), to translate.
- Extra forms the language doesn't use → warning (offer delete).
- `_zero` is expected in a language whose CLDR rules lack a zero form only
  where the primary has it (languages with a CLDR zero form, such as Arabic
  or Latvian, always need it). The `_ordinal_*` forms are expected only for
  keys the primary has ordinal forms of.
- The AI gets all the primary's forms plus the exact form it must produce, with
  example numbers for that form (§14.6).

This replaces "exact same tokens as the primary" for plural groups. Everywhere
else, the token set must match the primary exactly.

### 9.7 Writing files

- **Formatting follows the primary file:** indentation (spaces/tabs and width)
  and trailing newline are detected from the primary file and used for every
  file the tool writes in that project (language files and snapshots).
- Non-ASCII is written as-is (`"Größe"`, not `ö`). No HTML escaping (`<`,
  `>`, `&` stay literal).
- **Key order always follows the current primary file's order.** That applies
  to every non-primary file and snapshot the tool writes. New keys land at the
  primary's position. Keys missing from the primary (extra keys) stay at the end
  of their object until resolved.
- Writes are atomic (temp file + rename) and remembered so the file watcher
  ignores OAL's own writes (§10.7).

## 10. Snapshots and the state model

### 10.1 Snapshot files

- One snapshot per language file, mirroring it: `<path>/.openapplocalizer/<code>.json`
  (flat) or `<path>/.openapplocalizer/<code>/<namespace>.json` (namespaced),
  including the primary.
- A snapshot has the **same nested JSON shape** as the language file, holding the
  **last approved value** of every token. No hashes (string comparison is exact).
  Snapshots never contain `null`.
- Snapshots are committed with the language files.

### 10.2 What "changed" means

For each token, compare the language file with its snapshot:

| Language file vs snapshot | State | Colour |
|---|---|---|
| same | unchanged | — |
| in file, not in snapshot | **added** | green |
| in both, different | **changed** | yellow |
| in snapshot, not in file | **deleted** | red |
| `null` in file | **missing** (needs translation) | separate "missing" style |

### 10.3 Operations

| Operation | Effect on disk |
|---|---|
| **Approve** (token / file / all) | Copy the current file value into the snapshot. Approving takes the state *at that moment*: later edits show as changed again. Approving a deletion removes the key from the snapshot, except a deletion in a non-primary language of a key the primary still has: that writes `null` to the file (missing) and keeps the snapshot value as the previous value (§10.4). A `null` cannot be approved, and neither can a number or boolean. |
| **Revert** (token / file / all) | Copy the snapshot value back into the file. Reverting a deletion restores the key at the primary's position; reverting an added key deletes it. |
| **Rename** (§12.3) | Renames the key in every language file and snapshot of the project, keeping values. |
| **Edit** | Writes the file (auto-save, §11.6). |
| **AI write** | Writes the AI's value into the file; it shows as changed/added and needs approval (§14). |
| **Apply** (§17) | Checks that nothing is unresolved, then commits. |

Every operation writes immediately. There is no separate "save the resolve".

### 10.4 Missing values

- When the primary gains a token or a primary value changes and the user picks a
  translation mode in step 4 (§12.5), the token is set to **`null` in every
  non-primary file**. The non-primary snapshot keeps the old translation, which
  is shown as the **previous value** (§11.5).
- A non-primary deletion of a token the primary still has becomes `null`
  (missing) once approved in step 1 (§12.2).
- `null` blocks Apply.

### 10.5 Baseline (first setup, new primary, new language)

**First setup of a project** (no snapshots):

1. The primary's current values become its snapshot (approved).
2. For each non-primary language, compare its tokens with the primary's (plural
   rules apply, §9.6):
   - Tokens present in both → current values become the snapshot (approved).
   - Tokens the primary has but the language lacks → written as `null` in the
     language file (missing, needs translation).
   - Tokens the language has but the primary lacks → **added** state (in the
     file, not in the snapshot), shown as unknown keys whose only option is
     delete (§12.2).

**Primary language changed** (§8.5): the snapshots are rebuilt with the same
procedure.

**When it runs:** each time a project is opened or its files change, OAL looks
for languages to baseline:

- The primary has no snapshot at all → the whole project is baselined (first
  setup), every language.
- Otherwise, only a language with **no snapshot at all** (a new language added
  outside OAL, or its deleted snapshot folder) is baselined, alone.
- A single missing snapshot file of a language that has others (a new
  namespace file in the primary, say) is not baselined: its keys show as
  **added**, to review like any other change.

### 10.6 Unfinished work

A project has **unfinished work** when any of the following is true:

- any token in any language differs from its snapshot;
- any value is `null`;
- any blocking problem exists (§13).

Unfinished work blocks Apply for that project and triggers the pull warning
(§7.4).

### 10.7 File watching and outside edits

- `fsnotify` watches every project folder (recursively for namespaced projects)
  and `.openapplocalizer.json`. Events are debounced (~200 ms), then the affected
  files are re-parsed and the state recomputed, and the UI is told with the
  `editor:changed` event (the changed paths, and whether the change came from
  outside OAL).
- OAL's own writes (language files, snapshots and `.openapplocalizer.json`)
  are recognised and ignored (path + content hash of the last write). A file already reported is not reported again while its content is
  unchanged: one write can arrive as several events, and a late one would
  otherwise count as another outside edit and clear undo history recorded
  since.
- While OAL runs an operation that can move or delete folders (branch switch,
  pull, force pull, project changes, removing a language), the project folders
  are not watched: on Windows a watched folder cannot be renamed or removed.
  Each of these operations re-reads the project afterwards.
- An outside edit **clears that file's undo history** (§15.4).
- **Concurrent edit conflict:** if a file changes on disk while the user has an
  **unsaved edit** in a cell of that file, OAL shows **both versions** (the
  user's input and the token's value from disk) and asks which to keep. The
  rest of the outside change is loaded either way.
- A file that becomes invalid JSON → error in the problems panel with the parse
  position. The file stays read-only in the editor until fixed.

### 10.8 Adding and removing languages

- **Add language:** a searchable list of BCP 47 codes with English names: every
  locale CLDR has plural rules for plus common regional and script variants
  (`pt-BR`, `zh-Hant`, …); codes already present are excluded. Any other valid
  code can be typed in. Creates the file (or, for namespaced projects,
  every namespace file) with **every key `null`** in the primary's order, plus
  an empty snapshot. Optionally starts AI translation right away (§14).
- **Remove language:** confirmation, then deletes the language's file(s) and its
  snapshot(s). Not allowed for the primary.
- Both appear in the file list (§11.2).

### 10.9 Session state (survives restarts)

Per repo + branch + project in `state/<repo>/session/<branch>/<project-id>.json`:

- **declined rename pairs** (so they aren't suggested again);
- **confirmed renames** (for the commit message, §17.2);
- **filled values:** translation tokens the user filled in from `null` in
  step 4, so step 1 leaves them to step 4 (§12.2);
- **AI history** per token (translator ↔ reviewer exchanges, verdicts) (§14.5);
- UI state: selected language, collapsed nodes (everything starts expanded),
  filters, and whether the problems panel is open.

Cleared on **Apply** for that project (except UI state). Everything else is
recomputed from disk. Undo history is not persisted (§15.4).

## 11. The repository screen and the editor

### 11.1 Layout

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ ← Repos  owner/repo   [Project ▾] [Branch ▾]  ⟳ fetched 2m ago   ↓3 ↑1 [Push] │  top bar
├──────────────────────────────────────────────────────────────────────────────┤
│ ① Language changes → ② Renames → ③ Deletions → ④ Translations → Apply        │  stepper
├──────────────────────────────────────────────────────────────────────────────┤
│ [Approve all] [Revert all] … step-specific actions        🔍 search  filters   │  step bar
├────────────┬─────────────────────────────────┬───────────────────────────────┤
│ Languages  │ Primary (English, en)  read-only │ German (de)            editable│
│ ● English  │ ▾ common                        │ ▾ common                       │
│   German 4 │   title     "Welcome"           │   title   "Willkommen"         │
│   French 2 │   ▾ steps                       │   ▾ steps                      │
│ ⚠ pt_BR    │     0  "Install"                │     0  [ "Installieren"   ]    │
│ + Add lang │                                 │                                │
├────────────┴─────────────────────────────────┴───────────────────────────────┤
│ Problems (3) ▾                                                                │  problems panel
└──────────────────────────────────────────────────────────────────────────────┘
```

### 11.2 File list (left)

A narrow list, like VS Code's explorer:

- One entry per language, by English name and file ("German (de.json)"). The
  primary is first and marked.
- Per entry: counts coloured like git: `+` added (green), `~` changed
  (yellow), `−` deleted (red), `?` missing (purple), then the number of errors
  and warnings. Zero counts are hidden. Missing counts `null`s and keys the
  primary has that the language lacks; a key the language deleted since its
  snapshot counts as deleted only.
- Unknown files: listed with a warning icon, not selectable.
- **Add language** at the bottom; **Remove language** in the entry's context menu.
- Selecting a language opens it in the editor.

### 11.3 Editor (two panes)

- **Left pane:** the primary, as a tree. Read-only.
- **Right pane:** the selected language, as a tree, editable inline.
- **When the primary itself is selected:** the right pane is greyed out and the
  left pane becomes editable.
- **Namespaces** are the top-level tree nodes (flat projects have a single
  implicit root).
- Leaf rows show the key and the value. String values are an inline editable
  cell (right pane).
- **Both panes scroll together and line up row by row.** Where one side has a
  key the other lacks (missing key, extra key, plural forms that differ per
  language), the other side shows an **empty placeholder row**. Expanding or
  collapsing a node does the same in both panes.
- **Virtualised:** only visible rows are rendered, so files with thousands of
  keys stay fast. Sync-scrolling is built on the shared row model.
- **Row order:** keys in the primary's order; a key only the selected language
  has comes right after the key that precedes it in that language's file.
- Rows are coloured by state (§10.2). Selecting a token (clicking its key or
  its cell) highlights the row and shows, under it, the previous value (§11.5)
  with a **character-by-character diff** against the snapshot value for a
  changed token, and the token's problems in full.
- A file that is not valid JSON shows a read-only notice above the panes and
  contributes no rows until it is fixed.

### 11.4 Search and filters

- Search box (Ctrl/⌘+F): matches key paths and values in both panes.
- Filters: **changed** (added/changed/deleted), **missing**, **errors/warnings**,
  judged on the edited side. They can be combined: a row shows when it passes
  **any** of the chosen filters. Filtering keeps ancestors visible so the tree
  stays readable, and keeps both panes aligned. While searching, collapsed
  nodes open so every match shows.
- Jumping to a problem (§13) clears the search and filters and opens the
  collapsed nodes above the token, so the jump always lands.

### 11.5 Previous value

When the user selects a token or clicks into an editable cell, a **"Previous
value:"** line appears under **both** the primary row and the target row,
showing each snapshot's value (when it differs from the current value, or the
current value is `null`).

### 11.6 Editing and auto-save

- Enter commits the cell, Esc cancels. Shift+Enter inserts a line break.
- **Multi-line values:** a cell grows into a multi-line text area automatically
  when its value contains line breaks. A toolbar toggle turns this off (cells
  stay single-line and show `↵`); the choice is the global setting
  `singleLineCells` (§18.1).
- **Concurrent edit:** see §10.7. Typing into a cell whose token is `null`
  fills it, even with an empty string (type and delete). Opening it and
  leaving without typing keeps it missing.
- **Auto-save:** when the user leaves the cell (blur), or after **2 seconds**
  idle while typing.
- Per-token actions on hover/selection: Approve, Revert, **Translate with AI**,
  **Review with AI** (§14.11). Errors on the token are shown inline.

### 11.7 Top-bar status

Fetch status and time, behind/ahead counts, Pull / Push buttons (§7.3), the
unpushed-commits list (§17.5), and a "multi-line cells" toggle and theme toggle
in the toolbar.

## 12. The resolve flow (stepper)

### 12.1 Overview

A stepper shows where the project is:

**① Language changes → ② Renames → ③ Deletions → ④ Translations → Apply → Push**

- The stepper is computed from disk state (§10), per project.
- The steps are not buttons: the step bar always shows the current step.
  Completed steps show ✓; steps with nothing to do are skipped (shown as ✓
  with "nothing to do"). Disk state cannot tell a finished step from one that
  never had work, so every step before the current one shows ✓ alone, later
  steps without work show "nothing to do", and every step does while no step
  has work. A step with work shows its count.
- The current step is the first one with work, in order. Step 1 must be
  complete before steps 2–4 become available.
- Below the stepper a **step bar** holds the current step's actions and lists.
  When no step has work and the project has no unfinished work, it offers
  **Apply**.
- When new changes arrive (§7.6, §10.7), the stepper re-evaluates and may move
  back.

### 12.2 Step 1: Changes in non-primary languages

**Available when** any non-primary language has tokens that differ from its
snapshot, excluding `null`s and values filled in from `null`.

Disk state does not record where a `null` came from, so **every `null` is
step-4 work**: step 1 only shows non-null differences and deleted keys. A
value the user fills in from `null` in step 4 is remembered in the session
(§10.9) and stays step-4 work (it needs approval there, not in step 1). A
translation that differs from its snapshot for any other reason is step 1.

- Review mode: the file list shows a count per language. The user goes through
  languages **in any order**.
- Above the editor, below the stepper, a **step bar** with **Approve all** and
  **Revert all** (for the selected language). Plus per-token Approve / Revert.
- Changed values can be edited before approving.
- Kinds of change:

| Change | Options |
|---|---|
| Value changed (e.g. fix by a native speaker) | Approve / Revert / edit |
| Key deleted (primary still has it) | Approve → becomes `null` (missing, translate in step 4) / Revert |
| Key added that the primary doesn't have (unknown) | **Delete** only |
| Key renamed | Treated as delete + add |
| Placeholder/array/plural problems on a changed value | Shown inline. Must be fixed or reverted. |

- **AI review** (§14.3, §14.11): checks each changed value against the primary and
  flags likely mistakes. After it finishes, **Fix with AI** applies the
  reviewer's suggestions through the translator. Results still need approval.

### 12.3 Step 2: Renames (primary)

**Candidates:** a primary token **removed** + a primary token **added**,
detected algorithmically (git-style similarity):

- **Exact value match** → strong candidate.
- **Similar value** (≥ 90% similarity, normalised edit distance) → candidate
  marked "rename + change". If confirmed, the translations are kept but the
  token is also treated as changed in step 4 (its translations become `null`
  with the old value as previous value).
- **Moved between namespaces** → candidate, marked "moved from common → settings".
- **Restructure** (`home.title` → `pages.home.title`) → normal rename by path.

**Multiple candidates** (e.g. several removed and added keys with the same
value): a **matching table**. Each removed key has a dropdown of candidate new
keys (best match pre-selected by value similarity, then path similarity) or
"Not a rename".

Actions per row: **Confirm** / **Decline**, plus **Confirm all suggestions**
(rows set to "Not a rename" are declined by it).

Plural forms (`_one`, `_other`, …) move together: renaming one form of a
plural key renames the whole group.

- **Confirm:** renames the key in every language file and snapshot, keeping
  values, at the primary's position.
- **Decline:** remembered (§10.9) for every candidate of the row, so none of
  them is suggested again. The removed key goes to step 3, the added key to
  step 4.

### 12.4 Step 3: Deletions (primary)

Primary tokens in the snapshot but not in the file (after renames):

- **Accept** (per token, or Accept all): removes the key from every language
  file and snapshot.
- **Restore:** puts the key back into the primary at its original position with
  the snapshot value (right after the key that precedes it in the primary's
  snapshot).

Plural groups are accepted or restored together: accepting removes every form
once the primary has none left, restoring brings back every deleted form.

### 12.5 Step 4: Additions and changes (primary)

Primary tokens **added** or **changed** (after renames), plus any `null`s.

1. For each token, choose **Manual** or **Automatic (AI)**, per token and per
   language, in a grid of tokens × languages. Bulk actions: "All manual",
   "All automatic", per-language ("Hungarian: manual"). **Start translating**
   applies the choices.
2. Starting **approves the primary token** (copies into the primary
   snapshot) and sets the non-primary values to `null` (§10.4), every plural
   form the language needs.
3. **Manual:** the user fills in the `null`s in the editor (filter "missing").
   Each filled value shows as changed and **needs approval** (same controls as
   step 1).
4. **Automatic:** runs the AI pipeline (§14) for the chosen languages. Results
   are written to the files and **need approval**. The reviewer's verdict is
   shown per token.

Once no token waits for a mode, the step bar shows what is left: the number of
missing values (with **Show missing**, which turns on the "missing" filter), the
values that need approval (with **Approve all** for the open language), and
the blocking problems. Keys a translation lacks entirely can be added as
`null` with **Add missing keys**, so they can be filled in.

Step 4 is done when there are no `null`s, every token matches its snapshot, and
there are no blocking problems.

A key changed in both the primary and a language in the same round: step 1
approves the language's edit, and step 4 then nulls it anyway because the
primary changed. Accepted. This is rare.

### 12.6 Apply

Enabled when the project has no unfinished work (§10.6). See §17.

## 13. Validation and the problems panel

A VS Code-style **problems panel** at the bottom (toggle: Ctrl/⌘+Shift+M) lists
every error and warning for the current project. Clicking one jumps to the token
(selecting the language). Counts show in the panel header and file list.

| Problem | Level | Blocks Apply |
|---|---|---|
| Invalid JSON | error | yes |
| Number/boolean value | error | yes |
| Dotted/nested key collision | error | yes |
| Placeholder/tag/`$t()` set mismatch vs primary | error | yes |
| `$t(key)` to a non-existent key | warning | yes |
| Non-primary array length ≠ primary | warning | yes |
| Missing token (`null`, or absent vs primary) | warning | yes |
| Extra token not in primary (unknown key) | warning | yes |
| Extra plural form the language doesn't use | warning | yes |
| Namespace file in a language but not in the primary | warning | yes |
| Unknown language file/folder (invalid code, underscore) | warning | no (ignored) |
| File not matching the layout | warning | no (ignored) |
| Reviewer rejected (§14.4) | warning | no (user decides) |

"Reviewer rejected" stands while the token still has the value the reviewer
judged; any change to the value clears it.

Two kinds of problem are shown outside the panel, on the repo screen: a
project whose folder is missing or holds no language files is **broken**
(§8.6) and shows Relocate / Remove instead of the editor, so it has no
problems list and cannot be applied; and rules of `.openapplocalizer.json`
that are broken (§8.2) are listed in an error banner above the editor.

All blocking items must be resolved before Apply. Nothing unfinished is ever
committed.

## 14. AI translation and review

### 14.1 Provider

OpenRouter through `github.com/OpenRouterTeam/go-sdk`. The API key is in the
keychain (§4.3).

### 14.2 Models and roles

| Role | Does |
|---|---|
| **Translator** | Translates; also performs **Fix with AI** (using reviewer feedback). |
| **Reviewer** | Reviews translations and language edits. |

- **Global defaults** in Settings, with **repo-wide overrides** stored in
  `.openapplocalizer.json` (`ai` block, §8.2). An override applies to all
  projects in the repo.
- **Model picker:** OpenRouter's model list with **price** (input/output per
  million tokens) and **context size**, searchable, **filtered to models that
  support structured output** (JSON schema).
- **Advanced** dropdown per role: temperature, max output tokens, reasoning
  effort (where the model supports it), provider preferences (OpenRouter
  routing options: preferred providers in order, allow fallbacks, sort by
  price/throughput/latency, deny data collection). Every request also sets
  `require_parameters`, so only providers that honour the JSON schema serve
  it.
- **Max output tokens** left empty sends 32768, lowered to the model's own
  output limit (`top_provider.max_completion_tokens` in the model list) when
  that is smaller. Without a cap OpenRouter holds credits for the model's
  whole output limit before each request, and can refuse a request with a
  402 on a balance that easily covers it.
- The model list (`GET /api/v1/models?supported_parameters=structured_outputs`)
  is fetched when a model picker opens or a run needs prices, and kept for an
  hour; the picker can refresh it.
- **No fallback model.** If the selected model fails (removed, errors,
  unavailable), OAL shows a clear, visible error naming the model and the
  reason, and stops the run.

### 14.3 The translate → review loop

For each token being translated into a language:

1. **Translator** produces a value.
2. **Reviewer** checks it and returns, per token: `verdict` (pass/fail),
   `severity` (minor/major), `reason`, and an optional `suggestedFix`.
3. A **fail** is sent back to the Translator with the reviewer's feedback; go
   to 2. A pass, or a fail with minor severity, ends the loop.
4. At most **N rounds** (default **3**). N is a global setting, overridable
   repo-wide (`ai.maxRounds`).
5. If it still fails after N rounds, the last translation is written with a
   **"Reviewer rejected"** mark and the reviewer's notes.

All results land in the files as changed values that **need approval** (§12.5).

Each token ends with a status, shown as its badge (§14.4): **passed**,
**minor** (a minor fail ended the loop), **rejected** (still a major fail
after round N, or a major fail of a review) or **failed** (§14.10).

Three kinds of run share the loop:

- **Translate:** from the primary value (§12.5, per-cell Translate with AI,
  Add language).
- **Review:** one reviewer pass over the current values, nothing written
  (§12.2 AI review, per-cell Review with AI). The verdict is the token's
  status; the reviewed value is remembered so "Reviewer rejected" (§13)
  clears when it changes.
- **Fix:** the translator gets the current value and the reviewer's last
  verdict, then the loop runs as for Translate (Fix with AI).

A token the user changes while a run works on it keeps the user's value: a
finished chunk skips any token whose value is no longer the one the run
started from. A run belongs to the open project and branch; if either
changes, its next write stops it. One run at a time per repository.

Code-level checks run on every translation before review: placeholder set
(§9.5), non-empty, valid JSON shape. A check failure counts as a failed round
with the check's message as feedback.

### 14.4 Showing results

- A **badge** on each AI-touched token: passed / rejected (with severity).
  Click → the history modal.
- "Reviewer rejected" also appears in the problems panel (non-blocking, §13).

### 14.5 History modal

Per token: the full back-and-forth between translator and reviewer for every
round (input context, each translation, each verdict with severity, reason and
suggested fix), plus model names, token counts and cost per call. Persisted
across restarts in the session state (§10.9). Cleared on Apply.

The input kept per call is the token's own item as sent (key, source,
context), not the whole prompt; usage and cost are the whole request's, with
the number of keys that shared it. Later runs on a token append to its
history (at most 60 calls are kept); its status is the latest run's.

### 14.6 Context sent to the models

- **Key path** and **neighbouring keys** (siblings in the same object, with
  their primary values) for meaning.
- For a changed token: the **old primary value** and the **old translation**,
  so existing wording is kept where possible.
- **Project context** (free text: what the app is, audience, tone, and
  per-language style rules such as du/Sie, tu/vous, tegező/magázó).
- **Glossary:** never-translate terms and fixed translations per language.
- For plurals: all primary forms, the form to produce, and example numbers for
  that form in the target language.
- Placeholders and tags are sent **unmasked** so the model has context. The
  prompt instructs the model to keep them exactly. Validation (§14.3) enforces it.
- Up to eight siblings are sent; plural forms of the same key go into the
  plural block instead. Only glossary entries whose term appears in the
  chunk's source text (case-insensitive) are sent, with the fixed
  translation for the target language.

Project context and glossary are **repo-wide and local** (`state/<repo>/local.json`),
edited in repo settings. Not committed.

```json
{
  "version": 1,
  "context": "…",
  "glossary": [
    { "term": "Acme", "neverTranslate": true, "translations": {} },
    { "term": "cart", "neverTranslate": false, "translations": { "de": "Warenkorb" }, "note": "…" }
  ]
}
```

### 14.7 Batching and order

- Requests are per language, in **chunks of 50 keys**, with a structured-output
  JSON schema (`{ key → value }` for translation; `{ key → verdict }` for review).
  In the request and schema each key is a short ID (`t1`…`t50`), so the
  schema is valid whatever characters the real keys contain; the items list
  maps IDs to keys. Strict schemas: every ID is required, nothing else is
  allowed. A Markdown code fence around the JSON is tolerated.
- **Languages run one after another** (no parallelism between languages). Chunks
  of one language run in sequence.
- Each finished chunk is **written to disk immediately**. Cancelling keeps
  what's done.

### 14.8 Progress

A progress panel: overall bar, per-language bar (chunks, rounds), current
model, running cost, and **Cancel**.

### 14.9 Cost

- **Estimate before running:** computed from prompt sizes and the models'
  prices, shown as a **range**: minimum = 1 round (translate + review), maximum
  = N rounds. Example: "between $0.03 and $0.15". The user confirms.
  Prompt sizes are the real prompts at about four bytes a token; a
  translation's output is guessed at 1.3 × its source, a verdict at 60
  tokens plus the source. A review run is one pass: minimum = maximum. When a
  model's price is unknown the confirmation says so, and the run has no cap.
- **Actual cost** shown afterwards (and in the history modal per call), from
  OpenRouter's usage data (`usage.cost`); when a response lacks it, from its
  token counts and the model's price, else the running cost is shown as "at
  least".
- **Automatic spending cap:** 3 × the maximum estimate. When reached, the run
  pauses and asks: amount spent, how much of the work is left (e.g. "10% left"),
  a new estimate for the rest, **Continue** / **Stop**. Continue raises the
  cap to the amount spent plus 3 × the new maximum. The cap is checked
  before every request.

### 14.10 Errors and retries

- On an API error, invalid JSON or missing keys in a response: **retry 3 times**
  with a short backoff (1 s, 2 s, 4 s). The SDK's own retries are off. After
  the last attempt the keys a response did return are kept; only the missing
  ones fail. A translation that fails review because the review request
  failed is not written.
- Still failing → the affected tokens are marked **failed** with the error and a
  **Retry** button (per token and "Retry all failed"). Model-level errors
  (model not found, auth, no credits) stop the run with a visible error (§14.2).
  Model-level means HTTP 400, 401, 402, 403, 404, 413 or 422; 408, 429, 5xx
  and network errors are retried.
- One 402 is not model-level: OpenRouter's "would exceed your available
  credits given your current in-flight requests" (its message mentions
  in-flight requests). The credits are only held by requests still in
  progress, so it is retried like an API error but with a longer backoff
  (5 s, 15 s, 30 s); if it still fails, the tokens are marked failed and the
  run goes on.

### 14.11 AI everywhere

AI can replace manual work wherever there is a manual action:

- **Step 1:** AI review of language changes, then **Fix with AI** (§12.2).
- **Step 4:** Automatic translation (§12.5).
- **Any editable cell:** **Translate with AI** and **Review with AI**, also
  outside the stepper (for example, to redo one bad translation).
- **Add language:** optional translate-all after creating it (§10.8): a
  checkbox in the Add language dialog.
- **Step 4 automatic** is one call: the run approves its primary tokens and
  nulls their translations (as Start translating does) only once the cost is
  confirmed, so cancelling the confirmation changes nothing. Manual choices
  in the same grid are applied first.

Rename detection is **not** AI-based (§12.3).

### 14.12 No API key

All AI actions are disabled, with a tooltip that points to Settings → AI.
Everything works manually.

## 15. Undo and redo

### 15.1 What can be undone

Every change OAL makes to files: cell edits, approve, revert, rename confirm,
deletion accept/restore, delete unknown key, mode choice in step 4 (and the
resulting `null`s), add missing keys, and AI writes. Adding or removing a
language is not undone: it clears the history of the files it touched.

### 15.2 Scope

- **One history per file.** Undo in file B goes back only through B's actions,
  even if A was edited in between.
- An AI run writes into many files; undo in the active file undoes only that
  file's AI writes. Each finished chunk is one entry per file it wrote.
- A **bulk action spanning several files** (e.g. Approve all across languages,
  confirm rename in every language) is **one entry** that is undone as a whole,
  in every file it touched, whichever of those files is active.

A language file and its snapshot share one history: an action on a token
changes both, and they are undone together. Undo and redo act on the file of
the selected row (the open language, in the selected row's namespace).

An entry that spans several files can only be undone when it is the latest
entry in **all** of them; otherwise OAL says which action has to be undone
first. If a file no longer holds what the entry wrote (changed outside OAL
before the watcher reported it), the entry is dropped, that file's history is
cleared, and nothing is written. The history keeps the latest 200 entries
across all files; older ones are dropped.

### 15.3 Keys

Ctrl/⌘+Z, Ctrl+Shift+Z / Ctrl+Y / ⇧⌘Z (§16). Undo inside a text cell being
edited is the text field's own undo; after the cell commits it's a file entry.
The toolbar has Undo and Redo buttons too.

### 15.4 Clearing

Undo history is cleared on: an **outside change** to that file, **branch
switch**, **pull**, **force pull**, changes to the **repo config** (§8.5),
**Apply**, **commit**, and **restart** (not persisted).

## 16. Keyboard shortcuts

| Action | Windows / Linux | macOS |
|---|---|---|
| Undo / Redo | Ctrl+Z / Ctrl+Shift+Z (also Ctrl+Y) | ⌘Z / ⇧⌘Z |
| Search tokens | Ctrl+F | ⌘F |
| Next / previous change or problem | F8 / Shift+F8 (also Alt+↓ / Alt+↑) | same |
| Approve current token | Ctrl+Enter | ⌘↩ |
| Revert current token | Ctrl+Backspace | ⌘⌫ |
| Commit edit / cancel edit | Enter / Esc (Shift+Enter: new line) | same |
| Toggle problems panel | Ctrl+Shift+M | ⇧⌘M |
| Fetch now | Ctrl+Shift+F | ⇧⌘F |
| Settings | Ctrl+, | ⌘, |
| Next / previous language | Ctrl+PgDn / Ctrl+PgUp | ⌘⌥↓ / ⌘⌥↑ |

Shortcuts are listed in a help overlay (keyboard button in the top bar).
Undo, redo and the arrow-key shortcuts are left to a text field while one
has focus. F8 visits the rows with a change, a missing value or a problem on
the edited side, wrapping around; it clears the search and filters so the row
is visible.

## 17. Apply, commit and push

### 17.1 Apply

Per project. Enabled only when the project has no unfinished work (§10.6).
Opens the commit dialog.

### 17.2 Commit dialog

- **Message pre-filled algorithmically** from the change summary. Example:
  `i18n(web): add 12 keys, change 2, rename 3, delete 1; update de, fr, ja`.
  The counts compare the primary snapshot in `HEAD` with the one on disk
  (renames from the session, §10.9); the languages are those with changed
  files. With nothing to count it reads `i18n: update snapshots`. The project
  name appears when the repo has more than one project. Editable; an empty
  message is refused.
- Lists the files that will be committed (`git status` of the commit paths),
  with whether each is added, modified or deleted. Nothing to commit → error.
- Author from the user's git config (§3.4). Missing → error with instructions,
  and Commit stays disabled.
- Apply checks again that the project has no unfinished work (§10.6) before
  committing.

### 17.3 What is committed

Only the project's i18n folder (including its `.openapplocalizer/`) and
`.openapplocalizer.json`:

```
git commit --only -m "<message>" -- <project path> .openapplocalizer.json
```

`--only` commits those paths' working-tree state and leaves anything else the
user had staged (`git add`) **staged and out of the commit**. New, untracked
files under those paths are added first with `git add -- <paths>`.

After the commit: the project's session state is cleared (§10.9), undo history
is cleared (§15.4), and the stepper returns to "nothing to do".

### 17.4 Push

- "N commits not pushed" + **Push** in the top bar; the stepper ends with a
  Push button too.
- `git push` (with `-u origin <branch>` when there is no upstream yet).
- **Rejected** (non-fast-forward): OAL fetches automatically and shows the
  "remote has changes" state (§7.3). The user pulls (§7.4). If that conflicts,
  the conflict dialog (§7.5) follows: resolve manually or discard.

### 17.5 Unpushed commits list

Clicking the ahead count opens a list of unpushed commits: subject, hash,
author, time, and changed files.

## 18. Settings screens

### 18.1 Global settings (`settings.json` + keychain)

Settings (gear button or Ctrl+,) opens as a full-window overlay on top of the
current screen, not in place of it. The screen underneath stays mounted: an
open repository is not closed, and its project, language, selection and
branch state are unchanged when Settings closes. Back or Esc closes it. While
it is open, the editor's and the repo top bar's keyboard shortcuts are off.

- **Appearance:** theme (System / Light / Dark; default System).
- **Editor:** single-line cells (`singleLineCells`, default off), stored in
  `settings.json` but set only from the editor toolbar's "Multi-line cells"
  toggle (§11.6); the Settings screen has no control for it.
- **AI:** OpenRouter API key (keychain; set / replace / remove), default
  Translator and Reviewer models with Advanced options, default max rounds (3).
- **Updates:** channel (Stable / Beta / Nightly), "Check for updates" (§20).
- **About:** version, channel, license, third-party notices, links (docs,
  GitHub), "Open logs folder" (§21).

### 18.2 Repo settings

- **Projects:** list; add / edit (name, folder, layout, primary, key separator) /
  remove / relocate (§8.5–8.6).
- **AI overrides (repo-wide):** models, Advanced, max rounds. "Reset to global"
  removes the override from `.openapplocalizer.json`. Changes are written at
  once and committed by the next Apply.
- **Project context and glossary** (local, repo-wide).
- **Clone:** path, Open folder, Copy path, Remove repository.

## 19. App UI: theme, language, window

- **Theme:** toggle in the toolbar and Settings; default follows the system.
- **UI language:** the app uses **i18next** with `frontend/src/locales/en.json`
  only for now. The app's own strings are kept in that file, never hard-coded,
  so the app can later translate itself with itself.
- **Window:** single window; one repo open at a time. Size and position are
  left to the OS (not persisted). Minimum size **1024 × 640**.
- **Startup:** always the repository list. Opening a repo restores its last
  branch, project and session (§10.9). Unfinished work on disk is still there.

## 20. Releases and updates

Copied from two-place-paste (`.github/workflows/release.yml`, `desktop.yml`,
`scripts/version.sh`, `scripts/manifest.sh`, `scripts/publish-beta.sh`,
`desktop/internal/update`), adapted for Wails and Linux. The code is **copied**
into this repo (no shared module).

### 20.1 Versioning

From git tags, nothing written back (`scripts/version.sh`):

| Build | Version | Channel |
|---|---|---|
| Tag `vX.Y.Z` | `X.Y.Z` | Stable |
| Tag `vX.Y.Z-rc.N` | prerelease | (not Stable) |
| Push to `master` | `X.Y.(Z+1)-dev.<timestamp>+<sha>` | Beta |
| Other branches / PRs | same scheme | Nightly |

A release is only built from a tag on `master`.

### 20.2 Artefacts

Same asset names in every release, so `releases/latest/download/<name>` always
works:

- `OpenAppLocalizer-macOS-arm64.zip`, `OpenAppLocalizer-macOS-x64.zip` (the
  `.app`, ad-hoc signed; no Apple Developer ID; first install via
  `install-macos.sh`, like two-place-paste)
- `OpenAppLocalizer-Windows-x64.exe` (portable), `OpenAppLocalizer-Setup.exe`
  (NSIS)
- `OpenAppLocalizer-Linux-amd64.tar.gz`, `OpenAppLocalizer-Linux-arm64.tar.gz`
  (plain binary + license + notices)
- `manifest-desktop.json` + `manifest-desktop.json.sig` (ed25519-signed list of
  files and SHA-256 checksums), `SHA256SUMS`

Builds without the signing secrets (pull requests from forks) produce an
unsigned manifest. Stable and Beta only ever carry signed builds. On Nightly
(§20.3) the updater installs an unsigned build only after the user confirms it,
and checks it against the SHA-256 digest GitHub recorded for the artifact.

### 20.3 Channels

- **Stable:** the latest GitHub Release (no API, no token).
- **Beta:** the rolling `channel-beta` prerelease updated on every push to
  `master` (no token).
- **Nightly:** the build of one commit the user picks, downloaded from Actions
  artifacts. Needs a token: taken from **`gh auth token`, fresh each time**
  (§3.3). Shows where the commit came from (branch/PR, author, message, whether
  the PR changes `.github/workflows`) before installing. An unsigned build
  (§20.2) needs an explicit "I have checked where this build came from"; a
  build older than the running one needs "Install the older build anyway".
  The commit is entered in Settings (at least 7 hex characters) and resolved
  to a full SHA through the GitHub API when saved.

The channel picker is in Settings (§18.1), the same as two-place-paste.

### 20.4 Updating

- **Manual only:** no automatic checks. The user presses **Check for updates**
  in Settings. If newer: version, release notes link, **Download and install**.
- Install: download → verify checksum against the signed manifest (key compiled
  into the binary) → swap the binary/app in place → relaunch (as two-place-paste
  does per platform).
- **Linux:** the updater replaces the binary in place when its location is
  writable. Otherwise it shows "New version available" with a download link.
- Unfinished work is safe across updates (it's on disk).

### 20.5 Workflows (`.github/workflows/`)

| Workflow | Does |
|---|---|
| `go.yml` | build, vet, `-race` tests, golangci-lint |
| `node.yml` | frontend lint, typecheck, Vitest, build |
| `desktop.yml` | Wails builds for the platform matrix; signs manifest; publishes Beta on `master` |
| `release.yml` | on `v*` tags: version check → `desktop.yml` → publish the Release |
| `docs.yml` | builds the docs site; deploys to GitHub Pages from `master` (§23) |
| `scripts.yml` | `scripts/*_test.sh` |
| CodeQL | Go and JavaScript, like two-place-paste |

### 20.6 Third-party notices

Generated at build time (two-place-paste's `scripts/notices`), shipped with
every build and shown in Settings → About.

## 21. Logging and privacy

- Logs: `log/slog`, rotating files in `<app dir>/logs/`. "Open logs folder" in
  Settings → About.
- **Never logged:** the OpenRouter API key, GitHub tokens, `gh auth token`
  output, credential helper output, full prompt/response bodies. Translation
  text is not logged at info level (debug only, opt-in).
- **No telemetry.** The only network traffic is: git/gh to GitHub, OpenRouter
  (only when the user runs an AI action, saves a key or opens a model list),
  and update checks (only when the user
  asks).
- The docs site has a page explaining what is sent to OpenRouter (keys, values,
  context, glossary) (§23).

## 22. Testing

**v1:**

- **Go unit tests** (standard library only, table-driven, `t.Parallel()`), at
  least for:
  - JSON parse/write (order, indentation, non-ASCII, atomic writes)
  - Token model, flatten/tree, dotted vs nested, collisions, key separator
  - Diff vs snapshot, baseline (§10.5), state classification
  - Rename detection (exact, similar, cross-namespace, restructure, multi-match)
  - CLDR plural expectations per language
  - Placeholder/tag/`$t()` extraction and comparison
  - Language code validation and English names
  - Undo/redo stacks (per file, multi-file entries)
  - Commit-message summary
  - Cost estimate and cap arithmetic
  - Git command construction and output parsing (with fake runners)
  - Update manifest verification (copied tests)
- **Frontend component tests** with **Vitest** (+ Testing Library): editor
  alignment and placeholders, sync scroll model, stepper state, filters,
  previous-value display, dialogs.

- **Repo session tests** (`internal/app`) run the system `git` against
  temporary local bare repos (clone, fetch, remembered branch, rebase pull,
  conflict abort and force pull, branch switch and create, push and rejected
  push, project setup and removal). They are skipped when `git` is not on the
  `PATH`, need no network and no `gh`.

**Later (TODO):** fuller integration tests against real temporary git repos
(including `commit --only` with the user's staged changes), and E2E tests with
Playwright through Wails (§24).

## 23. Documentation site

Like two-place-paste: **Starlight** (Astro) in `docs/site/`, published to
**GitHub Pages** at `https://mark7888.github.io/open-app-localizer/`
(`base: '/open-app-localizer'`), built and deployed by `docs.yml` (builds on PRs
and checks every internal link with `starlight-links-validator`; deploys from
`master`). "Last updated" from git history; edit links to `master`.

Sidebar:

- **Start here:** Getting started, How it works (snapshots, the stepper)
- **Install:** Windows, macOS, Linux (incl. WebKitGTK per distro), Updates and
  channels, Uninstall, Requirements (git, gh, login)
- **Using Open App Localizer:** Add a repository, Set up a project (incl.
  multiple projects), The editor, Reviewing language changes, Renames,
  Deletions, Translations (manual and AI), AI settings (models, context,
  glossary, costs), Languages (add/remove, codes, plurals), Apply, commit and
  push, Branches and pulling, Keyboard shortcuts, Settings, Troubleshooting
- **Reference:** `.openapplocalizer.json`, Supported i18next features, Snapshot
  files, Problems list
- **Privacy:** what goes where (§21)
- **FAQ**
- **Contributing:** Development, Repository

Every behaviour or UI change updates the docs in the same PR (`CLAUDE.md`).
Screenshots live in `docs/site/src/assets/screenshots/`.

## 24. Later (out of scope for v1)

- Integration tests with real git repos; E2E tests with Playwright through Wails.
- GitHub Enterprise and other hosts.
- Committing other changed files from the commit dialog (opt-in list).
- Translating the app's own UI into more languages (using OAL itself).
- Other formats (ICU message format via i18next-icu, other libraries).
- Fetching repos that aren't open; multi-window or several repos at once.
- Automatic update checks.

## 25. Glossary

| Term | Meaning |
|---|---|
| Primary language | The source language of a project; all other languages follow its keys and order. |
| Token | One translatable leaf value, addressed by its key path (`common:home.title`, `steps.0`). |
| Snapshot | The last approved state of a language file, in `<path>/.openapplocalizer/`. |
| Approve | Copy a value into the snapshot. |
| Missing | A `null` value, or a key the primary has but the language lacks. |
| Unknown key | A key in a language that the primary doesn't have. |
| Project | One i18n folder with its own languages and settings; a repo can have several. |
| Unfinished work | Any difference from snapshots, any `null`, or any blocking problem (§10.6). |

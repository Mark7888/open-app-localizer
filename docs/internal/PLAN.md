# Open App Localizer — Implementation plan

**Status:** done. All five phases are merged (2026-12-17), and `SPEC.md` was
checked against the code afterwards. Based on `docs/internal/SPEC.md` as agreed
on 2026-12-16.

v1 is built in **five phases, one PR each**. Every phase leaves `master`
building, tested and usable to the extent of what it adds, and (from phase 1 on)
every merge to `master` publishes a Beta build that can be installed and tried.

| Phase | PR | Outcome |
|---|---|---|
| 1 | Foundation | App shell, dependency check, settings, repo list, CI, release and update pipeline, docs skeleton |
| 2 | Git and projects | Clone, fetch, branches, pull/force pull, repo screen top bar, `.openapplocalizer.json` and project setup |
| 3 | File model, snapshots and editor | i18next parsing/writing, snapshots and baseline, problems, file watching, the two-pane editor |
| 4 | Resolve flow, apply and push | The four-step stepper, renames, undo/redo, shortcuts, commit and push: **fully usable without AI** |
| 5 | AI translation and review | OpenRouter, models, translate → review loop, costs, history, AI in every step |

Order follows the dependency chain: nothing in phase *n* needs anything from a
later phase. After phase 4 the app does its whole job by hand; phase 5 adds AI
on top of finished manual flows, which keeps AI out of the critical path.

---

## Conventions for every phase

- Each PR updates `docs/internal/SPEC.md` where implementation settles a detail
  the spec left open, and adds or updates the docs-site pages listed for that
  phase (CLAUDE.md: "Keep the documentation site up to date").
- Each PR adds the Go unit tests and Vitest tests SPEC §22 lists for the
  packages it introduces. Command execution is always behind a runner interface
  with a fake in tests.
- Each new Go module or npm dependency is named in the PR description with its
  license and why it is needed.
- Every UI string goes into `frontend/src/locales/en.json` from the first
  component on.
- Local checks before pushing: `go test -race ./...`, `golangci-lint run`,
  `npm run lint && npm run typecheck && npm test`, docs build.

---

## Phase 1 — Foundation

**SPEC:** §2, §3, §4, §5 (without the API key step), §6.1–6.2, §6.5 (entry
only), §18.1 (Appearance, Updates, About), §19, §20, §21, §23 (skeleton).

### Go

| Package | Contents |
|---|---|
| `main.go`, `internal/app` | Wails v2 entry point, window (min 1024 × 640), bound services (`System`, `Settings`, `Repos`), event names. |
| `internal/buildinfo` | Version and channel stamped via `-ldflags`. |
| `internal/tools` | `Runner` interface; exec implementation with per-call timeout, `GIT_TERMINAL_PROMPT=0`, no stdin, captured stderr with secret scrubbing. `git --version` / `gh --version` parsing and minimum checks (git ≥ 2.20, gh ≥ 2.48.0), `gh auth status --hostname github.com`. Auth-failure classification of git stderr and the one-shot retry with `-c credential.helper= -c credential.helper=!gh auth git-credential` (§3.4), ready for phase 2 to use. `gh auth token` helper that never caches. |
| `internal/config` | App dir per OS (§4.1), `settings.json`, `repos.json` (atomic writes), branch-name path escaping, keychain wrapper (`zalando/go-keyring`) with an "unavailable" error. |
| `internal/github` | Repo-link parsing (`https://github.com/o/r`, `github.com/o/r`, `o/r`, `.git`), `gh api --paginate --slurp /user/repos?...`, split into Own / Collaborator / Organizations (grouped by org). |
| `internal/update` | Copied from two-place-paste and adapted for Wails/Linux: channels (Stable, Beta, Nightly via fresh `gh auth token`), signed manifest verification with the compiled-in ed25519 key, download, swap, relaunch; Linux falls back to a download link when the binary is not writable. Copied tests. |
| logging (in `main`) | `slog` to rotating files in `<app dir>/logs/`. |

### Frontend

- Vite + React 19 + TS (`strict`), Chakra UI v3, Zustand, i18next with `en.json`,
  one wrapper module around the generated Wails bindings.
- Theme System / Light / Dark (toolbar toggle + Settings).
- **Dependency checklist screen** (§3.2): ✓/✗ per item, detected version,
  reason, per-OS install/login instructions, Check again. Blocks the app.
- **First-run screen** (§5) with steps 1–2 and Continue. The API key step is
  added in phase 5.
- **Repository list** (§6.1): added repos, add by link, Own / Collaborator /
  Organizations sections, search, refresh. Remove deletes the `repos.json`
  entry (no clone exists yet; phase 2 extends it).
- **Settings:** Appearance, Updates (channel picker, Check for updates,
  Download and install), About (version, channel, license, notices, links,
  Open logs folder).

### Repo, CI and release

- `LICENSE` (official MPL-2.0 text), `.gitattributes` (LF), `.golangci.yml`,
  `wails.json`, `package.json` files with `"license": "MPL-2.0"`, `~` pins.
- Workflows: `go.yml`, `node.yml`, `desktop.yml` (platform matrix, manifest
  signing, Beta publish on `master`), `release.yml`, `docs.yml`, `scripts.yml`,
  CodeQL.
- `scripts/`: `version.sh`, `manifest.sh`, `publish-beta.sh`, `notices`, each
  with `*_test.sh`. `build/`: icons, `Info.plist`, Windows resources, NSIS,
  `install-macos.sh`.

### Docs site

Starlight skeleton with the full sidebar from §23 (stub pages are fine where a
later phase fills them). Written in this phase: Getting started, Install
(Windows, macOS, Linux incl. WebKitGTK per distro), Requirements, Updates and
channels, Uninstall, Add a repository, Settings (partial), Contributing.

### Done when

The app starts on all three OSes, blocks on missing/old/logged-out tools,
lists and adds repositories, persists settings and theme, and a `master` merge
produces an installable, self-updating Beta build.

---

## Phase 2 — Git and projects

**SPEC:** §6.3–6.5, §7, §8, §9.2 (language codes only), §11.7 (fetch/branch
parts), §17.4–17.5 (push primitives), §18.2 (Projects, Clone).

### Go

| Package | Contents |
|---|---|
| `internal/gitx` | `clone` (progress events, cancellable via ctx), `fetch --prune origin`, ahead/behind via `rev-list --left-right --count HEAD...@{u}`, no-upstream detection, branch list (local + remote, deduplicated), checkout with tracking branch, create branch, `status --porcelain=v2` parsing, `reset --hard` + `clean -fd`, `pull --rebase --autostash` with abort/restore on failure, force pull (`reset --hard @{u}` + `clean -fd`), "what will be lost" listing (unpushed commits, modified/deleted, untracked), unpushed-commit list with files, `push` / `push -u origin <branch>` with rejected detection, `commit --only` + `add --` (used in phase 4), `user.name`/`user.email` lookup. All networked calls go through the phase-1 credential retry. |
| `internal/project` | `.openapplocalizer.json` load/save/validate (version, unique and non-nested paths, parse errors never overwritten), project ID generation, name derivation from path, candidate-folder detection, flat/namespaced/mixed layout detection. |
| `internal/i18n` (codes only) | BCP 47 validation with `golang.org/x/text/language`, underscore rejection, English display names. Needed here for folder detection and the primary-language picker. |
| `internal/app` | Repo session lifecycle: open → clone if missing → fetch → checkout remembered branch → load config. 5-minute fetch ticker driven by an injected clock; stops when the repo closes. |

### Frontend

- **Repo screen top bar:** back to repos, owner/repo, project dropdown, branch
  picker (choose, create), fetch status with spinner and time, Fetch now,
  behind/ahead bar with Pull / Push, "Not published".
- Clone progress with Cancel and Retry on failure.
- Dialogs: branch switch with local changes (lists what is lost), conflict
  dialog (Force pull with loss list / Cancel with clone path, Open folder,
  Copy path), unpushed commits list.
- **Project setup wizard** (§8.3 steps 1–6): in-app folder tree with
  suggestions and multi-select, detected layout confirmation, primary picker,
  name, key separator. Baseline (step 7) is wired in phase 3.
- **Repo settings:** Projects (add / edit / remove with optional snapshot-folder
  deletion / relocate, broken-project state), Clone (path, Open folder, Copy
  path, Remove repository with the full loss confirmation from §6.5).

### Docs site

Set up a project (incl. multiple projects), Branches and pulling, Reference:
`.openapplocalizer.json`, Troubleshooting (git/gh auth).

### Done when

A user can open any accessible repo, switch and create branches, see remote
status, pull (and recover from a conflict), and create/edit projects whose
config lands in the working tree.

---

## Phase 3 — File model, snapshots and editor

**SPEC:** §9, §10 (except §10.9 beyond UI state), §11, §13, §8.3 step 7, §8.5
(primary change rebuild), §9.4 collision prompt.

### Go

| Package | Contents |
|---|---|
| `internal/i18n` | Order-preserving JSON parse into a token tree (strings, objects, arrays, `null`; numbers/booleans as errors), key separator handling and dotted/nested collision detection, flat and namespaced file discovery (ignoring `.openapplocalizer/`), plural groups with embedded CLDR cardinal + ordinal rules and example numbers, placeholder/`$t()`/tag extraction and set comparison, writer that follows the primary's indentation, trailing newline and key order, writes non-ASCII and `<>&` literally, atomic temp-file + rename. |
| `internal/snapshot` | Snapshot read/write mirroring the layout, per-token state (unchanged / added / changed / deleted / missing), approve and revert at token / file / all level, deletion restore at the primary's position, baseline for first setup, new primary and a language without snapshot (§10.5), add language (all keys `null` + empty snapshot) and remove language, unfinished-work computation (§10.6). |
| `internal/validate` | The full problems table from §13 with levels and the "blocks Apply" flag, stable IDs for jumping to tokens. |
| `internal/watch` | fsnotify on project folders (recursive for namespaced) and `.openapplocalizer.json`, ~200 ms debounce on an injected clock, own-write suppression by path + content hash, change events to the UI. Owned by the repo session; stopped on close/branch switch. |
| `internal/app` | `Project` service returning a row model ready for the editor (both panes aligned, placeholder rows) so alignment logic lives in Go and is unit-tested once. |

### Frontend

- **File list:** languages by English name + file, primary first, git-style
  counts, unknown files with warning icon, Add language (searchable BCP 47
  list), Remove language (context menu, confirmation).
- **Two-pane editor** on a virtualised list library (e.g. TanStack Virtual):
  namespaces as top-level nodes, shared row model so both panes scroll and
  expand together, placeholder rows, state colours, primary-selected mode,
  read-only for invalid files.
- Inline cells: Enter / Esc / Shift+Enter, auto-grow multi-line with toolbar
  toggle, auto-save on blur and after 2 s idle, previous-value line (§11.5),
  character diff with `diff-match-patch` or `jsdiff`.
- Per-token Approve / Revert (the operations the stepper builds on).
- Search (key paths and values) and combinable filters that keep ancestors.
- **Problems panel** with counts, toggle, click to jump.
- Concurrent-edit dialog (§10.7) and the literal-dots prompt (§9.4).

### Docs site

The editor, Languages (add/remove, codes, plurals), How it works (snapshots),
Reference: Supported i18next features, Snapshot files, Problems list.

### Done when

Opening a project builds the baseline, shows every language aligned against the
primary with correct states and problems, edits save to disk with the primary's
formatting and order, outside edits appear live, and SPEC §22's parse/write,
token, diff/baseline, plural, placeholder and language-code tests pass.

---

## Phase 4 — Resolve flow, apply and push

**SPEC:** §10.9, §12, §15, §16, §17, §7.4 (unfinished-work warning), §7.6.

### Go

| Package | Contents |
|---|---|
| `internal/resolve` | Stepper state computed purely from disk per project (current step, completed/skipped steps, fall back when new changes arrive). Step 1: approve/revert all per language, delete unknown key, deletion approve → `null`. Step 2: rename candidates (exact value, ≥ 90 % normalised edit-distance similarity as "rename + change", cross-namespace moves, restructures), matching table with best-match preselection, confirm across every language file and snapshot, decline. Step 3: accept / restore. Step 4: mode choice per token and per language (approve primary token, null the others), bulk choices. "Automatic" is present but disabled until phase 5. |
| `internal/config` (session) | `state/<repo>/session/<branch>/<project-id>.json`: declined renames, UI state (AI history added in phase 5), cleared on Apply except UI state. |
| `internal/undo` | Per-file undo/redo stacks, multi-file entries undone as a whole, clearing on outside change, branch switch, Apply, commit, restart. Every write path from phase 3 and this phase records an entry. |
| Apply | Commit-message summary (`i18n(web): add 12 keys, rename 3, delete 1; update de, fr, ja`, project name only with several projects), file list, author check, `git add --` for untracked + `git commit --only -- <project path> .openapplocalizer.json`, then clear session and undo. Push with rejected → auto-fetch. |

### Frontend

- **Stepper** and **step bar** with step-specific actions; only the current
  step clickable; ✓ / "nothing to do".
- Rename matching table (dropdown per removed key, Confirm / Decline / Confirm
  all suggestions, "moved from common → settings" and "rename + change" marks).
- Deletions list (Accept / Accept all / Restore). Step 4 mode grid with bulk
  actions; manual filling via the "missing" filter.
- Commit dialog, Apply button state, pull warning when any project has
  unfinished work.
- Undo/redo wired to the active file. All shortcuts from §16 (platform-aware)
  and the `?` help overlay; F8 / Shift+F8 navigation over changes and problems.

### Docs site

How it works (the stepper), Reviewing language changes, Renames, Deletions,
Translations (manual part), Apply, commit and push, Keyboard shortcuts.

### Done when

A full manual round works end to end on a real repo: change the primary and a
translation, walk all four steps, Apply produces a commit containing only the
project folder and config while other staged changes stay staged, and Push
publishes it. This is the first release candidate tag (`v0.1.0-rc.1`).

---

## Phase 5 — AI translation and review

**SPEC:** §14, §5 step 3, §4.3, §18.1 (AI), §18.2 (AI overrides, context,
glossary), §12.2 / §12.5 AI parts, §13 "Reviewer rejected", §21 (prompt
logging rules).

### Go

| Package | Contents |
|---|---|
| `internal/ai` | OpenRouter client over `github.com/OpenRouterTeam/go-sdk` pinned to an exact version, behind an interface so the loop is tested with a fake. Key validation call. Model list with price, context size and structured-output filter. Global defaults + repo-wide `ai` overrides + Advanced options. Prompts and JSON schemas for translate (`{key → value}`) and review (`{key → verdict}`), context building (key path, siblings, old primary/translation, project context, glossary, plural forms with example numbers). Code checks before review (placeholder set, non-empty, shape). Translate → review loop with N rounds, minor-fail stops, "Reviewer rejected" marking. Chunks of 50, languages in sequence, each chunk written to disk at once, cancellation keeps finished work. Retries 1 s / 2 s / 4 s on an injected clock; per-token failed state and Retry; model-level errors stop the run. Cost estimate range, actual cost from usage, 3 × cap with pause. History per token into the session file. |
| `internal/config` | Key set/replace/remove in the keychain; `local.json` (project context, glossary). |

### Frontend

- First-run API key step (validate before saving, Skip).
- Settings → AI: key, model pickers (searchable, price, context), Advanced,
  max rounds. Repo settings → AI overrides with Reset to global, project
  context and glossary editors.
- Cost estimate confirmation, progress panel (overall + per language, model,
  running cost, Cancel), spending-cap pause dialog.
- AI in every place from §14.11: step 1 AI review + Fix with AI, step 4
  Automatic, per-cell Translate / Review with AI, Add language translate-all.
- Verdict badges, history modal, "Reviewer rejected" in the problems panel,
  failed-token Retry / Retry all failed, disabled state with tooltip when there
  is no key.

### Docs site

Translations (AI part), AI settings (models, context, glossary, costs),
Privacy (what is sent to OpenRouter), FAQ.

### Done when

AI translation and review run end to end against OpenRouter with costs shown
and capped, results need approval like manual edits, and no key or prompt body
reaches the logs. Tag `v1.0.0`.

---

## Prerequisites and open questions

1. **two-place-paste access.** Phase 1 copies its workflows, scripts,
   `install-macos.sh` and `internal/update`. That repository has to be
   attached to the session (or its files provided) before phase 1 starts. The
   ed25519 signing key and GitHub secrets for manifest signing must be set up
   on this repo for Beta builds to be updatable.
2. **"Shared contracts in a small dedicated PR."** CLAUDE.md asks for CI
   workflows, `.golangci.yml`, `wails.json` and licensing files to change in
   small dedicated PRs. Phase 1 has to create all of them. Either accept that
   for the bootstrap, or split phase 1 into **1a** (repo scaffolding, licence,
   CI, release pipeline) and **1b** (app foundation), making six PRs.
3. **Phase size.** Phases 3 and 4 are the largest. If either grows past what
   is reviewable, the natural split is Go engine first (with tests) and UI
   second.
4. **Origin of `null`s in step 1 (§12.2).** The spec excludes "`null`s that
   came from step 4" from step 1, but disk state does not record where a `null`
   came from. Plan: every `null` is step-4 work, and step 1 only shows non-null
   differences and deletions. Settled in phase 4 and written into SPEC §12.2
   (values filled in from `null` are remembered in the session, §10.9).
5. **Key validation call (§5).** Settled in phase 5: `GET /api/v1/key`,
   which costs nothing, recorded in SPEC §5.
6. **Integration and E2E tests** stay out of v1 (§24). The fake-runner unit
   tests in phases 1–2 and 4 are the safety net for git behaviour until then.

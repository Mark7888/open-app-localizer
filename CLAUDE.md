# CLAUDE.md

Open App Localizer (OAL) is a Wails v2 desktop app (Go backend, React frontend)
that keeps a GitHub repository's **i18next JSON** translation files in sync with
a primary language. It finds what changed since the last approved state
(snapshot files committed next to the translations), walks the user through a
four-step review (language changes → renames → deletions → translations),
translates with LLMs through OpenRouter or by hand, then commits and pushes with
the system `git`. GitHub access goes through the `gh` CLI; the app stores no
GitHub token.

Default branch: `master`. License: MPL-2.0.

`docs/internal/SPEC.md` is the source of truth for behaviour. Code and comments
cite it as `SPEC §n`. **Read the relevant SPEC sections before changing
behaviour, and update SPEC.md in the same PR when behaviour changes.**

## Repository layout

| Path | What it is |
|---|---|
| `main.go`, `wails.json` | Wails v2 entry point and project config. |
| `internal/app/` | The Wails-bound services exposed to the frontend (thin; no logic beyond wiring) and the event names pushed to the UI. |
| `internal/tools/` | Running `git` and `gh`: version checks, timeouts, `GIT_TERMINAL_PROMPT=0`, the gh credential-helper retry (SPEC §3). |
| `internal/gitx/` | The git operations OAL needs: clone, fetch, ahead/behind, checkout/create branch, `pull --rebase --autostash` + abort, force pull, `commit --only`, push (SPEC §7, §17). |
| `internal/github/` | Repo listing through `gh api` (SPEC §6). |
| `internal/config/` | App dir, `settings.json`, `repos.json`, local repo state, keychain (SPEC §4). |
| `internal/project/` | `.openapplocalizer.json`, project detection and setup (SPEC §8). |
| `internal/i18n/` | i18next file model: parse, token tree, layouts, language codes, plurals (embedded CLDR data), placeholders, ordered/indent-preserving writer (SPEC §9). |
| `internal/snapshot/` | Snapshots, diff/state classification, baseline, approve/revert/rename (SPEC §10). |
| `internal/resolve/` | Stepper state and step logic, rename detection (SPEC §12). |
| `internal/validate/` | Problems list (SPEC §13). |
| `internal/watch/` | fsnotify watcher, own-write suppression (SPEC §10.7). |
| `internal/editor/` | The editor's view model built from a snapshot model: file-list overview and the aligned two-pane rows (SPEC §11). |
| `internal/fsx/` | Atomic file writes shared by every package that writes user files (SPEC §9.7). |
| `internal/undo/` | Per-file undo/redo with multi-file entries (SPEC §15). |
| `internal/ai/` | OpenRouter client wrapper, translate → review loop, prompts, schemas, cost estimate/cap, history (SPEC §14). |
| `internal/update/` | Self-updater, copied from two-place-paste and adapted (SPEC §20). |
| `internal/buildinfo/` | Version/channel stamped at build time. |
| `frontend/` | React 19 + TypeScript + Vite, Chakra UI v3, Zustand. `src/locales/en.json` holds every UI string (SPEC §19). Wails bindings in `frontend/wailsjs/` are generated; never hand-edit. |
| `build/` | Wails build assets: icons, macOS `Info.plist`, Windows resources, NSIS installer, `install-macos.sh`. |
| `scripts/` | CI shell scripts (version, manifest, beta publish, notices), each with a `*_test.sh`. |
| `docs/site/` | User docs (Starlight), published to GitHub Pages. |
| `docs/internal/SPEC.md` | The specification. |

## Build, test, lint

Go 1.26 (`GOTOOLCHAIN=auto`), Node 24+, Wails CLI v2, golangci-lint v2.
At runtime the app needs `git` ≥ 2.20 and `gh` ≥ 2.48.0 (logged in).

```sh
cd frontend && npm ci && npm run build     # build the UI first: the binary embeds it
wails dev                                  # dev loop with hot reload
wails build                                # release build for the current OS
go test -race ./...                        # Go unit tests
golangci-lint run
cd frontend && npm run lint && npm run typecheck && npm test   # Vitest
```

Linux builds need WebKitGTK and the `webkit2_41` tag (`wails build -tags webkit2_41`).

CI (`.github/workflows/`): `go.yml`, `node.yml`, `desktop.yml`, `release.yml`,
`docs.yml`, `scripts.yml`, CodeQL. Run the matching local checks before pushing.

Tests in v1 are Go unit tests and Vitest component tests. Integration tests
against real git repos and Playwright E2E are listed as later work (SPEC §24).

## Code conventions

**Go**
- Wrap errors with one lowercase clause naming the operation and `%w`
  (`fmt.Errorf("approve %s in %s: %w", key, lang, err)`). Use `errors.Is/As`;
  sentinel errors live in the owning package; aggregate with `errors.Join`.
- Logging is `log/slog` only, structured key/values. Only `main` configures it.
- `ctx context.Context` is the first parameter of anything doing I/O (git, gh,
  network, files); never stored in a struct.
- Every external command runs with a timeout and no interactive input.
- Every goroutine has an owner and a stop path; queues are bounded.
- No panics on user data. Invalid files are problems (SPEC §13), not crashes.
- Time-dependent code takes a clock or `now` (fetch interval, auto-save, backoff).
- Everything under `internal/`. Define interfaces at the consumer (e.g. a
  command runner interface so git/gh code is testable without the binaries).
- Exported identifiers get doc comments; package docs cite the SPEC.
- Prefer the standard library. No HTTP framework (the UI talks to Go through
  Wails bindings and events). Call out any new module dependency in the PR with
  a reason.
- Tests: table-driven, `t.Parallel()`, standard library only (no testify),
  `got = %v, want %v` messages, `t.TempDir`/`t.Cleanup`, never `time.Sleep` to
  wait for a condition.

**TypeScript / React**
- `strict: true`; no `any` without a justifying comment; wrap errors with
  `{ cause }`.
- Chakra UI v3 components; app state in Zustand stores; Go calls only through
  the generated Wails bindings, wrapped in one place.
- **No hard-coded UI strings**: every string goes through i18next
  (`src/locales/en.json`).
- Use established libraries instead of hand-writing complex widgets (diffing,
  virtualised tree).
- npm dependencies pinned with `~<version>` (never `^`); lockfiles committed.

**Comments and docs** are plain prose that explains *why*. Line endings are LF
everywhere (`.gitattributes`).

## Rules that must not be weakened in a refactor

- **Never log or show secrets:** the OpenRouter key, `gh auth token` output,
  credential helper output. Strip them from captured stderr.
- **The OpenRouter key lives only in the OS keychain.** No GitHub token is ever
  stored or cached: call `gh auth token` fresh each time (SPEC §3.3).
- **Never modify the user's git config.** The gh credential helper is passed per
  command with `-c` (SPEC §3.4).
- **Commits contain only the project folder and `.openapplocalizer.json`**,
  using `git commit --only` so the user's own staged changes stay staged
  (SPEC §17.3).
- **Nothing unfinished is committed:** Apply stays blocked while any blocking
  problem, `null` or snapshot difference exists (SPEC §10.6, §13).
- **All work in progress is on disk.** No resolve state that matters lives only
  in memory (SPEC §10).
- **Writes are atomic** and follow the primary's key order and formatting
  (SPEC §9.7). OAL's own writes are suppressed in the watcher.
- **Destructive git operations** (`reset --hard`, `clean -fd`, force pull,
  discard on branch switch, removing a repo) always come after a confirmation
  that lists what will be lost (SPEC §7).
- **No telemetry.** Network calls only to GitHub (git/gh), OpenRouter on user
  action, and update checks on user action.
- Update manifests are signed. Don't change `internal/update` trust checks
  casually.

## Licensing

Copyright (C) 2026 Mark Licsauer. Everything is MPL-2.0 (root `LICENSE`, the
official text, unmodified). The name, logo and app icon are not licensed.

- Every `package.json` says `"license": "MPL-2.0"`.
- A dependency that ships in the app must have a license compatible with
  MPL-2.0: MIT, BSD, ISC, Apache-2.0, MPL-2.0 and similar. No GPL, LGPL or AGPL.
  Build-only tools don't count.
- Third-party notices are generated at build time (`scripts/notices`), never
  hand-maintained, and shown in Settings → About.
- Contributions are accepted under MPL-2.0; no CLA.

## Versioning and releases

Versions come from git tags; nothing is written back (`scripts/version.sh`).
Pushing `vX.Y.Z` (or `vX.Y.Z-rc.N`) runs `release.yml`, which builds macOS
arm64/x64, Windows x64 (portable + NSIS) and Linux amd64/arm64 (`.tar.gz`) and
publishes a GitHub Release with a signed update manifest. Builds on `master`
publish the rolling Beta channel; other branches are Nightly. Updates are manual
only (Settings → Check for updates). See SPEC §20.

## Commits and PRs

- Commit subjects are short, imperative, sentence case, no prefix
  (`Add rename matching table`). The body explains what changed and why,
  wrapped at ~72 columns.
- Keep PRs focused. CI workflows, `.golangci.yml`, `wails.json`, the licensing
  files and the `.openapplocalizer.json` schema are shared contracts: change
  them in a small, dedicated PR.
- Behaviour or UI changes update `docs/internal/SPEC.md` **and** the docs site
  in the same PR.

## Keep the documentation site up to date

User documentation lives in `docs/site/` (Starlight, published to
https://mark7888.github.io/open-app-localizer/). **Every change that adds a
feature or changes behaviour must update it in the same PR**: new or renamed
settings, buttons, steps or other UI text; install, update or uninstall steps;
the `.openapplocalizer.json` schema; supported i18next features; anything a user
would notice.

Pages are in `docs/site/src/content/docs/`; the sidebar is in
`docs/site/astro.config.mjs`. When the UI changes visibly, retake the affected
screenshots in `docs/site/src/assets/screenshots/`. Check that the site builds
(this also validates every internal link):

```sh
cd docs/site && npm ci && npm run build
```

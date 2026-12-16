---
title: Development
description: Build Open App Localizer from source and run its checks.
---

Open App Localizer is a [Wails v2](https://wails.io/) app: a Go backend and a
React frontend in one native window. Contributions are welcome under the
Mozilla Public License 2.0; there is no CLA.

## What you need

- Go 1.26 (with `GOTOOLCHAIN=auto` an older Go fetches it)
- Node.js 24 or newer
- The Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3`
- On Linux, the GTK 3 and WebKitGTK 4.1 development packages, for example
  `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`
- [golangci-lint](https://golangci-lint.run/) v2, built with Go 1.26
- To run the app: `git` 2.20 or newer and `gh` 2.48.0 or newer, logged in

## Build and run

```sh
cd frontend && npm ci && npm run build && cd ..   # the binary embeds the UI
wails dev                                         # hot-reloading dev build
wails build                                       # a release build in build/bin
```

On Linux add `-tags webkit2_41` to `wails dev` and `wails build`.

A build made this way is a development build: it reports the `local` channel
and never replaces itself with a downloaded update. Set
`OAL_UPDATE_ALLOW_LOCAL=1` to test the updater with it, and `OAL_DEBUG=1` for
debug logging.

## Checks

These are what CI runs:

```sh
go test -race ./...
golangci-lint run
cd frontend && npm run lint && npm run typecheck && npm test
cd docs/site && npm ci && npm run build   # also checks every internal link
```

Release scripts have their own tests: `scripts/*_test.sh`.

## Conventions

The full conventions are in
[`CLAUDE.md`](https://github.com/Mark7888/open-app-localizer/blob/master/CLAUDE.md),
and the behaviour of the app is specified in
[`docs/internal/SPEC.md`](https://github.com/Mark7888/open-app-localizer/blob/master/docs/internal/SPEC.md).
In short:

- A change to behaviour updates the SPEC and these docs in the same pull
  request.
- Every UI string goes in `frontend/src/locales/en.json`.
- Go errors are wrapped with `%w`; tests are table-driven and use only the
  standard library.
- Commit subjects are short, imperative and in sentence case.

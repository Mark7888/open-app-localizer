---
title: Privacy
description: What Open App Localizer sends where, and what it keeps.
---

Open App Localizer has **no telemetry**. It sends nothing about you or your
use of it anywhere.

## Network traffic

The app only reaches the network:

- **GitHub, through `git` and `gh`:** to check your login, list and look up
  repositories, and to clone, fetch, pull and push the repositories you
  open. The open repository is fetched every five minutes; no other
  repository is fetched in the background.
- **GitHub, for updates, and only when you press Check for updates:** the
  releases of this project, or for the Nightly channel the GitHub Actions
  build of the commit you chose.
- **OpenRouter, in later versions, and only when you run an AI action:** the
  texts to translate, with the context and glossary you set. A page on exactly
  what is sent comes with that feature.

## Tokens and keys

- **No GitHub token is stored.** When the app needs one (only to download a
  Nightly build), it asks `gh auth token` for a fresh one each time.
- **Your git configuration is never changed.** When `git` has no credentials
  for GitHub, the app passes `gh` to that one command as its credential
  helper.
- Tokens, keys and credential helper output are never written to the logs;
  they are removed from the error messages of `git` and `gh` before those are
  logged or shown.

## What stays on your computer

Settings, the list of added repositories and the logs are kept in the app's
folder (see [Uninstall](/open-app-localizer/install/uninstall/#remove-its-data)).

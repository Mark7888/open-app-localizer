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
- **OpenRouter, only when you run an AI action or open a model list:** see
  [below](#what-is-sent-to-openrouter). Saving a key also checks it with
  OpenRouter, with a call that costs nothing.

## What is sent to OpenRouter

When you run an [AI action](/open-app-localizer/guides/ai/), the app sends
[OpenRouter](https://openrouter.ai/) requests in batches of up to 50 values.
OpenRouter passes them to the model provider it routes to. A request holds:

- the instructions for the model, and the source and target language names;
- for every value: its key (with its namespace), the primary language's text,
  up to eight neighbouring keys with their primary texts, and for a plural
  form every source form and example numbers;
- for a changed value, the old primary text and the old translation;
- for a review or a fix, the current translation, and for a fix the
  reviewer's earlier verdict;
- your **project context**, and the **glossary** terms that appear in the
  batch's text.

Nothing else is sent: not your file names or paths, not other files of the
repository, not your GitHub login. Requests carry the app's name and website
as OpenRouter's app attribution, never anything about you.

OpenRouter's and the providers' own policies apply to what they receive.
In a model's Advanced options you can choose **Only use providers that do not
store or train on prompts**, and pick the providers to use.

The app keeps each value's exchanges with the models (what was sent for it,
the answers and the costs) in its own folder, so you can read them in the
value's AI history, until Apply clears them. They are never logged: the logs
only say that a run started and ended, with counts and the cost.

## Tokens and keys

- **Your OpenRouter API key is kept in the system keychain** (Keychain on
  macOS, Credential Manager on Windows, the Secret Service on Linux), never
  in a file, and it is never logged or shown again once saved.
- **No GitHub token is stored.** When the app needs one (only to download a
  Nightly build), it asks `gh auth token` for a fresh one each time.
- **Your git configuration is never changed.** When `git` has no credentials
  for GitHub, the app passes `gh` to that one command as its credential
  helper.
- Tokens, keys and credential helper output are never written to the logs;
  they are removed from the error messages of `git` and `gh` before those are
  logged or shown.

## What stays on your computer

Settings, the list of added repositories, each repository's project context
and glossary, the AI history until Apply, and the logs are kept in the app's
folder (see [Uninstall](/open-app-localizer/install/uninstall/#remove-its-data)).

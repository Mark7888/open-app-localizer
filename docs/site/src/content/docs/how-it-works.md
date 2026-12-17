---
title: How it works
description: Snapshots, the primary language and the four review steps.
---

This page describes the workflow Open App Localizer is built around. The
current version clones repositories, sets up projects, handles branches,
pulling and pushing, and has the editor with snapshots, approve and revert;
the review steps, AI translation and Apply arrive over the next versions.

## The primary language

Every project has one **primary language**, usually English. You change the
primary language's files the way you always do: in your editor, in a pull
request, or in OAL itself. The other languages follow it.

## Snapshots

OAL keeps a **snapshot** of the last approved state of every language in a
`.openapplocalizer/` folder next to your translation files, and commits it
with them. Comparing the files with their snapshots shows exactly what changed
since the last time everything was in sync: new keys, changed text, removed
keys and renamed keys.

Because the snapshots live in the repository, everyone who works on it sees
the same state, and the history of your translations is in git like
everything else. See [Snapshot files](/open-app-localizer/reference/snapshot-files/)
for what is in them, and [The editor](/open-app-localizer/guides/the-editor/)
for approving and reverting changes.

## The review steps

When something has changed since the snapshots, OAL walks you through four
steps:

1. **Language changes:** someone edited a language other than the primary
   one directly, for example a native speaker fixing a translation. Approve
   or revert each change.
2. **Renames:** confirm which keys removed from the primary language and keys
   added to it are really one key that was renamed or moved, so its
   translations go with it.
3. **Deletions:** accept the keys removed from the primary language, which
   are then removed from every language.
4. **Translations:** fill in every new or changed text in each language, by
   hand or with AI.

Nothing is committed while any step is unfinished. When everything is done,
**Apply** commits the translation files and snapshots, and you push.

## Git and GitHub

OAL clones the repository into its own folder and uses your installed `git`
and GitHub CLI for everything. It never changes your git configuration and
stores no GitHub token. See [Privacy](/open-app-localizer/reference/privacy/).

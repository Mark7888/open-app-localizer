---
title: Snapshot files
description: The .openapplocalizer folder next to your translation files, and what is in it.
---

Open App Localizer remembers the last approved value of every translation in
**snapshot files**. They live in a `.openapplocalizer/` folder inside the
project folder and are committed with your translations:

```text
locales/                          locales/
├── en.json                       ├── en/
├── de.json                       │   ├── common.json
└── .openapplocalizer/            │   └── home.json
    ├── en.json                   ├── de/
    └── de.json                   │   └── …
                                  └── .openapplocalizer/
     flat project                     ├── en/
                                      │   ├── common.json
                                      │   └── home.json
                                      └── de/ …

                                       namespaced project
```

Each snapshot has the same shape as its language file and holds the approved
value of every key. It never holds `null`: a missing value has no approved
value yet. Snapshots are written with the same indentation as your primary
language file, and their keys follow its order.

## How they are used

Comparing a language file with its snapshot gives each key its state: added
(not in the snapshot), changed (different), deleted (only in the snapshot),
or missing (`null` in the file). **Approve** copies the current value into
the snapshot; **Revert** copies the snapshot back into the file. See
[The editor](/open-app-localizer/guides/the-editor/).

## First setup

The first time a project opens without snapshots, the app creates them from
the files as they are:

- The primary language's values are approved.
- In every other language, values for keys the primary language has are
  approved. Keys the primary has but the language lacks are written as
  `null`, to translate. Keys only the language has show as added, to delete.

The same happens for a language that has no snapshot at all, such as one
added outside the app, and for every language when you
[change the primary language](/open-app-localizer/guides/set-up-a-project/#change-projects-later).

## Editing snapshots by hand

You don't need to. If a snapshot file is deleted, the next approval writes it
again; if a whole language's snapshot folder is deleted, that language is set
up again as above. Don't add the `.openapplocalizer/` folder to `.gitignore`:
everyone working on the repository needs the same snapshots.

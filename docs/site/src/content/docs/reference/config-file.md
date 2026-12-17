---
title: .openapplocalizer.json
description: The file at the root of your repository that lists its translation projects.
---

Open App Localizer stores a repository's projects in `.openapplocalizer.json`
at the root of the repository. It is created by
[project setup](/open-app-localizer/guides/set-up-a-project/) and committed
with your translations, so everyone who opens the repository gets the same
projects. The app reads it from the checked-out branch.

```json
{
  "version": 1,
  "projects": [
    {
      "id": "7f3c2a9d41be06c8",
      "name": "web",
      "path": "apps/web/public/locales",
      "layout": "namespaced",
      "primary": "en",
      "keySeparator": "."
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `version` | The version of this file's format. Currently `1`. |
| `projects[].id` | A random ID that never changes. The app keys its local state by it, so keep it when you edit the file by hand. |
| `projects[].name` | The name shown in the app. |
| `projects[].path` | The project's folder, relative to the repository root, with `/` between folders. |
| `projects[].layout` | `flat`: one file per language, `<path>/<code>.json`. `namespaced`: one folder per language, `<path>/<code>/<namespace>.json`. |
| `projects[].primary` | The primary language's code, for example `en`. |
| `projects[].keySeparator` | `"."` when a dot in a key nests it (the i18next default), or `false` when dots are part of the key. |
| `ai` | Optional AI overrides for the whole repository, see [below](#ai-overrides). |

## AI overrides

The `ai` object overrides the global [AI settings](/open-app-localizer/guides/ai/)
for every project of the repository. The app writes it from the repository's
settings; it is there only while something is overridden, and **Reset to
global** removes it. Every field is optional:

```json
"ai": {
  "translatorModel": "anthropic/claude-sonnet-4",
  "reviewerModel": "openai/gpt-5",
  "translatorAdvanced": { "temperature": 0.2, "provider": { "order": ["anthropic"] } },
  "reviewerAdvanced": { "reasoningEffort": "low", "provider": {} },
  "maxRounds": 2
}
```

| Field | Meaning |
|---|---|
| `translatorModel`, `reviewerModel` | OpenRouter model IDs. Missing: the global model. |
| `translatorAdvanced`, `reviewerAdvanced` | Replace that role's global Advanced options as a whole: `temperature` (0–2), `maxTokens`, `reasoningEffort` (`none`, `minimal`, `low`, `medium`, `high`), and `provider` with `order` (provider names), `allowFallbacks` (`false` to use only those), `sort` (`price`, `throughput`, `latency`) and `denyDataCollection`. |
| `maxRounds` | Translate → review rounds per value, 1–10. |

Fields the app does not know are kept as they are.

## Rules

- Project folders must be different, and one must not be inside another.
- The folder must be inside the repository and cannot be the repository root.
- The primary language must be a language code with hyphens (`pt-BR`, not
  `pt_BR`).

When a rule is broken, the repository screen lists the problem.

If the file is not valid JSON, or has a `version` this version of the app
does not know, the app shows the error and never overwrites the file. Fix it
by hand, or on GitHub and pull.

## What is not in this file

Settings that are yours alone stay on your computer: the last branch and
project you opened, your OpenRouter API key (in the system keychain), and
the repository's AI project context and glossary.

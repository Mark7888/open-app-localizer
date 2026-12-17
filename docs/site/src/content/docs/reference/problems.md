---
title: Problems list
description: Every error and warning the problems panel shows, and which ones block Apply.
---

The problems panel at the bottom of the editor lists everything wrong with
the open project. Most problems **block Apply**: nothing is committed while
they remain, so an unfinished translation never reaches your repository.

| Problem | Level | Blocks Apply | What to do |
|---|---|---|---|
| A file is not valid JSON | error | yes | Fix the file in a text editor; the panel shows the line and column. Until then the file is read-only in the app. |
| A value is a number or `true`/`false` | error | yes | i18next values are strings. Change it to a string. |
| A dotted key and a nested key are the same key | error | yes | `"home.title"` and `{"home": {"title"}}` in one file. Rename one, or answer **Yes** if your project uses literal dots (`keySeparator: false`). |
| Placeholders or tags differ from the primary | error | yes | The translation must use the same `{{variables}}`, `$t()` references and `<tags>` as the primary value, in any order. |
| `$t(key)` points at a key that does not exist | warning | yes | Fix the reference or add the key. |
| An array has a different length than the primary's | warning | yes | Add or remove elements to match. |
| A value is missing | warning | yes | Translate it. This covers `null` values and keys the primary language has but the language lacks. |
| A key is not in the primary language | warning | yes | Delete it from the language, or add it to the primary. |
| A plural form the language does not use | warning | yes | For example `_few` in German. Delete it. |
| A namespace file the primary language does not have | warning | yes | Delete the file, or add the namespace to the primary. |
| A file name that is not a language code | warning | no | `pt_BR.json` and similar are ignored. Rename it (`pt-BR.json`) to use it. |
| A file that does not match the project's layout | warning | no | Ignored. |
| Reviewer rejected | warning | no | The [AI reviewer](/open-app-localizer/guides/ai/#results) still failed this value after the last round, or failed it in a review. Read its reasons in the value's AI history, then edit, approve or translate it again. It goes away when the value changes. |

Click a problem to jump to its key. The counts in the panel's header and in
the file list update as you fix them.

Two problems show on the repository screen instead of the panel:

- **The project folder is missing**, or holds no language files: the project
  is broken and shows **Relocate…** and **Remove** instead of the editor.
  See [When a project's folder is gone](/open-app-localizer/guides/set-up-a-project/#when-a-projects-folder-is-gone).
- **`.openapplocalizer.json` breaks a rule**, for example two projects in the
  same folder: a red banner above the editor lists what is wrong.

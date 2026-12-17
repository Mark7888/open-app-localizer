---
title: Supported i18next features
description: Which parts of the i18next JSON format Open App Localizer understands.
---

Open App Localizer reads and writes i18next JSON (v4 format) files.

## Files and layouts

- **Flat:** one file per language, `<folder>/<code>.json`.
- **Namespaced:** one folder per language, one file per namespace,
  `<folder>/<code>/<namespace>.json`.

File and folder names are BCP 47 language codes with hyphens: `en`, `de`,
`pt-BR`, `zh-Hant`.

## Values

| Value | Treated as |
|---|---|
| a string | a translation; `""` is a valid one |
| an object | a group of keys |
| an array | a list: each element is translated on its own (`steps.0`, `steps.1`, …) |
| `null` | missing: needs a translation (i18next falls back to another language at runtime) |
| a number or boolean | an error: not part of the format |

## Keys and dots

By default a dot in a key nests it, as in i18next: `"home.title"` and
`{"home": {"title": …}}` are the same key, and having both in one file is an
error. When a project sets `keySeparator: false` in its i18next options, dots
are part of the key; choose **Dots are part of the key** when you set up the
project, or answer **Yes** when the app asks after finding such a collision.

## Placeholders and markup

The app recognises, and checks that every translation keeps:

- interpolation: `{{name}}`, also with a format, `{{price, currency}}`;
- nesting: `$t(key)`, `$t(namespace:key)` and `$t(key, { … })`;
- `<Trans>` tags: `<1>…</1>`, `<strong>…</strong>` and self-closing `<br/>`.

Their order may differ between languages; the set must be the same.

## Plurals

Plural keys use the i18next v4 suffixes: `_zero`, `_one`, `_two`, `_few`,
`_many`, `_other`, and for ordinals `_ordinal_one` … `_ordinal_other`. The
forms each language needs come from the Unicode CLDR plural rules built into
the app, so a German file is expected to have `_one` and `_other`, and a
Polish file `_one`, `_few`, `_many` and `_other`, whatever forms English
uses. `_zero` is expected where the primary language has it, and always in
languages whose rules have a zero form, such as Arabic and Latvian. A plural
form may leave out `{{count}}`, as in "one item".

## Formatting

Every file the app writes uses the indentation and final newline of your
primary language file, keeps the primary's key order, and writes non-ASCII
characters and `<`, `>`, `&` as they are.

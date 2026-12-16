---
title: FAQ
description: Common questions about Open App Localizer.
---

## Which translation formats are supported?

i18next JSON files, in the usual layouts: one file per language, or one
folder per language with a file per namespace. Other formats are not planned
for the first version.

## Does it work with GitLab, Bitbucket or GitHub Enterprise?

Not yet. Only repositories on github.com are supported.

## Why does it need the GitHub CLI?

To list your repositories and to give `git` a GitHub login when it has none,
without the app ever storing a token. See
[Privacy](/open-app-localizer/reference/privacy/).

## Does it change my git configuration?

No. See [Privacy](/open-app-localizer/reference/privacy/#tokens-and-keys).

## Is it free?

Yes. It is open source under the
[Mozilla Public License 2.0](https://github.com/Mark7888/open-app-localizer/blob/master/LICENSE).
AI translation, when it arrives, uses your own OpenRouter account.

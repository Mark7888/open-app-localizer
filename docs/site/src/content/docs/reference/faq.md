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
AI translation is optional and uses your own OpenRouter account, so you pay
OpenRouter for what you use.

## Which AI models can I use?

Any model on [OpenRouter](https://openrouter.ai/models) that supports
structured output (JSON schema). Settings lists them with their prices. You
can use different models to translate and to review, and override them per
repository. See [AI translation and review](/open-app-localizer/guides/ai/).

## What does AI translation cost?

It depends on the models and how much text there is. Every run shows an
estimate first and pauses if it reaches three times that estimate's high end.
See [Costs](/open-app-localizer/guides/ai/#costs).

## Is AI output committed without me seeing it?

No. Everything AI writes is a change that needs your approval, and Apply is
blocked until every change is approved.

## Can I use AI without sending my texts to a provider that keeps them?

Turn on **Only use providers that do not store or train on prompts** in the
models' Advanced options. See also
[Privacy](/open-app-localizer/reference/privacy/#what-is-sent-to-openrouter).

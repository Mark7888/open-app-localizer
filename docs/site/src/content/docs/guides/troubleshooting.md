---
title: Troubleshooting
description: What to do when the checklist will not pass, repositories do not load or clone, git reports a conflict, or an update fails.
---

## The checklist says git or gh is not found

The app looks for `git` and `gh` on your `PATH`, plus the usual install
folders (Homebrew's `/opt/homebrew/bin` and `/usr/local/bin` on macOS). If you
installed one of them while the app was open, press **Check again**. On
Windows, a program installed after you logged in may only be on the `PATH`
of newly started programs: quit the app and start it again.

## gh is not logged in

Run `gh auth login` in a terminal, choose **GitHub.com**, and follow the
steps. Then press **Check again**. `gh auth status --hostname github.com`
shows what the app sees.

## The repository list does not load

The lists come from `gh api`. The error shown above the list is what `gh`
said. Common causes are no network connection, an expired `gh` login (run
`gh auth status`), or an organization that requires single sign-on: run
`gh auth refresh` and authorize the organization when asked.

Only repositories your account can see are listed. You can still add any
repository you have access to by its link.

## A repository cannot be cloned or fetched

The error shown is what `git` said, with any token removed. Common causes:

- **Authentication failed** or **Repository not found:** `git` uses its own
  login first and, when that fails, `gh`'s. Check `gh auth status`; for an
  organization with single sign-on, run `gh auth refresh` and authorize it.
  If you use SSH or a credential manager of your own, make sure it works in
  a terminal with `git ls-remote https://github.com/<owner>/<repo>`.
- **No network:** opening still works for a repository that is already
  cloned; only the fetch fails, shown by a warning next to **Fetched …**.
- **A large repository** can take a while to clone; the progress bar shows
  that it is moving. **Cancel** leaves nothing behind.

Press **Try again** once the cause is fixed.

## The folder exists but is not a git clone

The app keeps its clones in `repos/<owner>/<repo>` in the app folder. If
that folder exists but is not a git clone (for example it was copied there
by hand, or a clone was interrupted outside the app), the app will not touch
it. Remove the repository from the list (this deletes the folder) and add it
again, or delete the folder yourself.

## A pull conflicts, or a push is rejected

See [Branches and pulling](/open-app-localizer/guides/branches-and-pulling/#when-a-pull-conflicts).
A rejected push means GitHub has commits you do not have: pull, then push
again.

## An update fails

The message under **Check for updates** says why. A checksum or signature
error means the download did not match the signed manifest, and nothing was
installed; try again later. If the app says it cannot update itself, use
**Open the download page** and install by hand (see
[Updates and channels](/open-app-localizer/install/updates/#when-the-app-cannot-update-itself)).

## Logs

**Settings → About → Open logs folder** opens the folder with the app's log
files. They never contain tokens or keys. To log more detail, start the app
with the environment variable `OAL_DEBUG=1` set.

When you [report a problem](https://github.com/Mark7888/open-app-localizer/issues),
include the version from **Settings → About** and the relevant part of the
newest log file.

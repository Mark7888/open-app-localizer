// Package gitx holds the git operations Open App Localizer needs on a clone:
// clone, fetch, branches, remote status, pull and force pull, the lists of
// what a destructive operation would lose, push and commit (SPEC §6.3, §7,
// §17).
//
// Every command goes through tools.Git, so it runs with a timeout and no
// input, and every networked one (clone, fetch, pull, push) retries once with
// gh as the credential helper when git could not authenticate (SPEC §3.4).
// Nothing here changes the user's git configuration.
//
// Commands are built so that their behaviour does not depend on the user's
// git config: pull is always `pull --rebase --autostash`, never a merge.
// Destructive operations (Discard, ForcePull) never ask for confirmation
// themselves; callers list what will be lost with LocalChanges, Unpushed and
// LossForForcePull first and confirm with the user (SPEC §7).
package gitx

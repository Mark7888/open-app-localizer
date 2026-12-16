// Package update installs newer builds of Open App Localizer (SPEC §20).
// Copied from two-place-paste's desktop updater and adapted: the UI is a Wails
// window rather than a local web page, updates are only ever checked for and
// installed when the user asks (no schedule), Linux is supported, and the
// Nightly channel's GitHub token comes from `gh auth token`, fresh each time,
// instead of being stored.
//
// It finds the newest build on the user's channel, downloads it, refuses it
// unless its checksum is in a manifest signed by the key compiled into this
// binary, and swaps it in place of the running one:
//
//   - Stable reads the latest GitHub Release, Beta the rolling channel-beta
//     prerelease. Both are plain release-download URLs: no API, no token.
//   - Nightly installs the build of one commit the user names, through the
//     Actions API.
//
// Nothing here runs on import or on a timer.
package update

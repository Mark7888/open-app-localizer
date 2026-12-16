// Package config owns Open App Localizer's own files (SPEC §4): where the app
// folder is, global settings (settings.json), the list of added repositories
// (repos.json), the per-repo folders, and the OpenRouter key in the OS
// keychain.
//
// Everything is JSON and written atomically. The app folder's location is
// fixed per OS and cannot be changed.
package config

package app

// Event names Go pushes to the frontend with Wails events.
const (
	// EventUpdateChanged carries an update.View whenever the updater's state
	// changes (checking, downloading progress, restarting, …).
	EventUpdateChanged = "update:changed"
	// EventRepoChanged carries a RepoState whenever the open repository's
	// state changes: clone progress, fetching, ahead/behind, branch,
	// projects.
	EventRepoChanged = "repo:changed"
	// EventEditorChanged carries an EditorChange when the selected
	// project's files changed (outside OAL, or after a branch switch, pull
	// or config change): the editor re-reads its overview and rows.
	EventEditorChanged = "editor:changed"
	// EventAIChanged carries an AIRunState whenever an AI run's progress
	// changes (SPEC §14.8).
	EventAIChanged = "ai:changed"
)

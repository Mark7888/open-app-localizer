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
)

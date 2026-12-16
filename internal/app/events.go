package app

// Event names Go pushes to the frontend with Wails events.
const (
	// EventUpdateChanged carries an update.View whenever the updater's state
	// changes (checking, downloading progress, restarting, …).
	EventUpdateChanged = "update:changed"
)

package app

import (
	"fmt"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/update"
)

// checkTimeout bounds a check: a few small requests, or for Nightly a
// handful of API calls and a manifest download.
const checkTimeout = 2 * time.Minute

// installTimeout bounds downloading and installing a build. The download
// itself is guarded against stalls; this only stops a hung install for good.
const installTimeout = 30 * time.Minute

// Updates is Settings → Updates (SPEC §20.4). Nothing here runs unless the
// user asks.
type Updates struct {
	app *App
	mgr *update.Manager
	rt  Runtime
}

// Status returns the updater's state.
func (u *Updates) Status() update.View { return u.mgr.Status() }

// Check looks for a newer build on the chosen channel.
func (u *Updates) Check() (update.View, error) {
	ctx, cancel := u.app.call(checkTimeout)
	defer cancel()
	v, err := u.mgr.Check(ctx)
	if err != nil {
		return v, fmt.Errorf("%w", err)
	}
	return v, nil
}

// Install downloads, verifies and installs the offered build, then restarts
// into it.
func (u *Updates) Install(req update.InstallRequest) (update.View, error) {
	ctx, cancel := u.app.call(installTimeout)
	defer cancel()
	v, err := u.mgr.Install(ctx, req)
	if err != nil {
		return v, fmt.Errorf("%w", err)
	}
	return v, nil
}

// changed pushes the updater's state to the UI.
func (u *Updates) changed() {
	if u.rt != nil && u.mgr != nil {
		u.rt.Emit(EventUpdateChanged, u.mgr.Status())
	}
}

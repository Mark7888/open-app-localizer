package app

import (
	"errors"
	"fmt"

	"github.com/Mark7888/open-app-localizer/internal/gitx"
)

// Branches lists local and remote branches together (SPEC §7.2).
func (s *Session) Branches() ([]gitx.Branch, error) {
	var out []gitx.Branch
	err := s.withRepo(func(rs *repoSession) error {
		var err error
		out, err = rs.repo.Branches(rs.ctx)
		return wrap("list the branches", err)
	})
	return out, err
}

// LocalChanges lists the uncommitted changes in the whole working tree: what
// switching branch would throw away (SPEC §7.2).
func (s *Session) LocalChanges() ([]gitx.Change, error) {
	var out []gitx.Change
	err := s.withRepo(func(rs *repoSession) error {
		var err error
		out, err = rs.repo.LocalChanges(rs.ctx)
		return wrap("list the local changes", err)
	})
	return out, err
}

// SwitchResult is the outcome of SwitchBranch.
type SwitchResult struct {
	// Switched is false when the working tree has changes and the switch
	// was not confirmed; Changes then lists them.
	Switched bool          `json:"switched"`
	Changes  []gitx.Change `json:"changes"`
	State    RepoState     `json:"state"`
}

// SwitchBranch checks out name (SPEC §7.2). With uncommitted changes in the
// working tree it switches only when discard is true, after throwing them
// away (`reset --hard` + `clean -fd`); otherwise it returns the changes for
// the confirmation dialog. Unpushed commits stay on their branch.
func (s *Session) SwitchBranch(name string, discard bool) (SwitchResult, error) {
	res := SwitchResult{Changes: []gitx.Change{}}
	err := s.withTree(func(rs *repoSession) error {
		changes, err := rs.repo.LocalChanges(rs.ctx)
		if err != nil {
			return wrap("list the local changes", err)
		}
		if len(changes) > 0 && !discard {
			res.Changes, res.State = changes, rs.snapshot()
			return nil
		}
		if len(changes) > 0 {
			s.d.Logger.Info("discarding local changes to switch branch", "repo", rs.owner+"/"+rs.name, "files", len(changes))
			if err := rs.repo.Discard(rs.ctx); err != nil {
				return fmt.Errorf("discard the local changes: %w", err)
			}
		}
		if err := rs.repo.Checkout(rs.ctx, name); err != nil {
			return wrap("switch branch", err)
		}
		rs.ed.history.ClearAll()
		if err := s.rememberBranch(rs, name); err != nil {
			s.d.Logger.Warn("could not remember the branch", "error", err)
		}
		res.Switched, res.State = true, s.refresh(rs, "")
		return nil
	})
	return res, err
}

// CreateBranch creates name from the current HEAD and checks it out
// (SPEC §7.2). Uncommitted changes come along to the new branch. It is not
// pushed until the first push.
func (s *Session) CreateBranch(name string) (RepoState, error) {
	var st RepoState
	err := s.withRepo(func(rs *repoSession) error {
		if err := rs.repo.CreateBranch(rs.ctx, name); err != nil {
			return wrap("create the branch", err)
		}
		if err := s.rememberBranch(rs, name); err != nil {
			s.d.Logger.Warn("could not remember the branch", "error", err)
		}
		st = s.refresh(rs, "")
		return nil
	})
	return st, err
}

// PullResult is the outcome of Pull.
type PullResult struct {
	// Conflict is a pull git could not do cleanly; the clone is back where
	// it was and the conflict dialog follows (SPEC §7.5).
	Conflict bool `json:"conflict"`
	// Message is git's explanation of the conflict.
	Message string    `json:"message"`
	State   RepoState `json:"state"`
}

// Pull runs `git pull --rebase --autostash` (SPEC §7.4).
func (s *Session) Pull() (PullResult, error) {
	var res PullResult
	err := s.withTree(func(rs *repoSession) error {
		err := rs.repo.Pull(rs.ctx)
		rs.ed.history.ClearAll()
		if errors.Is(err, gitx.ErrConflict) {
			s.d.Logger.Info("pull stopped by a conflict and was undone", "repo", rs.owner+"/"+rs.name)
			res.Conflict, res.Message = true, err.Error()
		} else if err != nil {
			return wrap("pull", err)
		}
		res.State = s.refresh(rs, "")
		return nil
	})
	return res, err
}

// ForcePullLoss lists what a force pull would throw away: unpushed commits,
// modified and deleted files, untracked files (SPEC §7.5).
func (s *Session) ForcePullLoss() (gitx.Loss, error) {
	var loss gitx.Loss
	err := s.withRepo(func(rs *repoSession) error {
		var err error
		loss, err = rs.repo.LossForForcePull(rs.ctx)
		return wrap("list what a force pull would lose", err)
	})
	return loss, err
}

// ForcePull makes the branch exactly its upstream (`reset --hard @{u}` +
// `clean -fd`). The frontend confirms with ForcePullLoss first.
func (s *Session) ForcePull() (RepoState, error) {
	var st RepoState
	err := s.withTree(func(rs *repoSession) error {
		s.d.Logger.Info("force pull", "repo", rs.owner+"/"+rs.name)
		rs.ed.history.ClearAll()
		if err := rs.repo.ForcePull(rs.ctx); err != nil {
			return wrap("force pull", err)
		}
		st = s.refresh(rs, "")
		return nil
	})
	return st, err
}

// PushResult is the outcome of Push.
type PushResult struct {
	// Rejected is a push the remote refused because it has new commits.
	// OAL has fetched, so State shows them; the user pulls next
	// (SPEC §17.4).
	Rejected bool      `json:"rejected"`
	State    RepoState `json:"state"`
}

// Push pushes the current branch, publishing it with -u when it has no
// upstream yet (SPEC §17.4).
func (s *Session) Push() (PushResult, error) {
	var res PushResult
	err := s.withRepo(func(rs *repoSession) error {
		err := rs.repo.Push(rs.ctx)
		switch {
		case errors.Is(err, gitx.ErrPushRejected):
			res.Rejected = true
			s.fetch(rs)
		case err != nil:
			return wrap("push", err)
		}
		res.State = s.refresh(rs, "")
		return nil
	})
	return res, err
}

// Unpushed lists the current branch's commits that are not on its upstream
// (SPEC §17.5).
func (s *Session) Unpushed() ([]gitx.Commit, error) {
	var out []gitx.Commit
	err := s.withRepo(func(rs *repoSession) error {
		var err error
		out, err = rs.repo.Unpushed(rs.ctx)
		return wrap("list the unpushed commits", err)
	})
	return out, err
}

// wrap names the operation an error came from; nil stays nil.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", op, err)
}

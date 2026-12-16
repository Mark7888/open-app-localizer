package app

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/github"
	"github.com/Mark7888/open-app-localizer/internal/gitx"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// listTimeout bounds listing every repository the account can reach, which
// may be several pages.
const listTimeout = 2 * time.Minute

// Repos is the repository list screen (SPEC §6).
type Repos struct {
	app *App
	d   Deps
	gh  *github.Client
	// mu serialises read-modify-write of repos.json.
	mu *sync.Mutex
}

// ListAdded returns the added repositories, in the order they were added.
func (r *Repos) ListAdded() ([]config.Repo, error) {
	l, err := config.LoadRepos(r.d.Paths.Repos())
	if err != nil {
		return nil, fmt.Errorf("read the repository list: %w", err)
	}
	return l.Repos, nil
}

// ListAvailable lists the repositories the gh account can reach, for adding.
func (r *Repos) ListAvailable() (github.RepoList, error) {
	ctx, cancel := r.app.call(listTimeout)
	defer cancel()
	l, err := r.gh.ListRepos(ctx)
	if err != nil {
		return github.RepoList{}, fmt.Errorf("list your GitHub repositories: %w", err)
	}
	return l, nil
}

// Add adds a repository given as a link or owner/name (SPEC §6.2). It checks
// with GitHub that the repository exists and is reachable, and stores the
// name as GitHub spells it. Cloning happens when it is first opened.
func (r *Repos) Add(input string) (config.Repo, error) {
	ref, err := github.ParseRef(input)
	if err != nil {
		return config.Repo{}, fmt.Errorf("add %q: %w", input, err)
	}
	ctx, cancel := r.app.call(listTimeout)
	defer cancel()
	found, err := r.gh.Lookup(ctx, ref)
	if err != nil {
		return config.Repo{}, fmt.Errorf("add %s: %w", ref, err)
	}
	repo := config.Repo{Owner: found.Owner, Name: found.Name, AddedAt: r.d.Now().UTC()}

	r.mu.Lock()
	defer r.mu.Unlock()
	l, err := config.LoadRepos(r.d.Paths.Repos())
	if err != nil {
		return config.Repo{}, fmt.Errorf("read the repository list: %w", err)
	}
	l, err = l.Add(repo)
	if err != nil {
		return config.Repo{}, fmt.Errorf("add %s: %w", repo.FullName(), err)
	}
	if err := config.SaveRepos(r.d.Paths.Repos(), l); err != nil {
		return config.Repo{}, fmt.Errorf("add %s: %w", repo.FullName(), err)
	}
	r.d.Logger.Info("repository added", "repo", repo.FullName())
	return repo, nil
}

// RemovalInfo is what removing a repository would delete (SPEC §6.5).
type RemovalInfo struct {
	ClonePath string `json:"clonePath"`
	HasClone  bool   `json:"hasClone"`
	// Loss lists unpushed commits (on every branch) and uncommitted
	// changes in the clone.
	Loss gitx.Loss `json:"loss"`
}

// RemovalInfo lists what Remove would delete, for the confirmation.
func (r *Repos) RemovalInfo(owner, name string) (RemovalInfo, error) {
	clone, err := r.d.Paths.Clone(owner, name)
	if err != nil {
		return RemovalInfo{}, fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	info := RemovalInfo{ClonePath: clone, Loss: gitx.Loss{Commits: []gitx.Commit{}, Changes: []gitx.Change{}}}
	if _, err := os.Stat(clone); err != nil {
		return info, nil
	}
	info.HasClone = true
	if !gitx.IsClone(clone) {
		return info, nil
	}
	ctx, cancel := r.app.call(listTimeout)
	defer cancel()
	loss, err := gitx.Open(tools.NewGit(r.d.Runner), clone).LossForRemoval(ctx)
	if err != nil {
		return info, fmt.Errorf("list what removing %s/%s would lose: %w", owner, name, err)
	}
	info.Loss = loss
	return info, nil
}

// Remove takes a repository off the list and deletes its clone and its
// local state folder (SPEC §6.5). The frontend confirms with RemovalInfo
// first. An open repository is closed first.
func (r *Repos) Remove(owner, name string) error {
	clone, err := r.d.Paths.Clone(owner, name)
	if err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	state, err := r.d.Paths.State(owner, name)
	if err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	r.app.Session.closeIf(owner, name)

	r.mu.Lock()
	defer r.mu.Unlock()
	l, err := config.LoadRepos(r.d.Paths.Repos())
	if err != nil {
		return fmt.Errorf("read the repository list: %w", err)
	}
	l, err = l.Remove(owner, name)
	if err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	// The clone goes first: if it cannot be deleted (a file open in
	// another program on Windows), the repository stays on the list and
	// the user can try again.
	if err := fsx.RemoveAll(clone); err != nil {
		return fmt.Errorf("delete the clone of %s/%s: %w", owner, name, err)
	}
	if err := config.SaveRepos(r.d.Paths.Repos(), l); err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	if err := fsx.RemoveAll(state); err != nil {
		return fmt.Errorf("delete %s: %w", state, err)
	}
	r.d.Logger.Info("repository removed", "repo", owner+"/"+name)
	return nil
}

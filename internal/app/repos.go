package app

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/github"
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

// ErrHasClone reports a repository whose clone exists on disk. Removing it
// must list what would be lost first (SPEC §6.5), which arrives with cloning
// in a later version; until then such a repository is not removed.
var ErrHasClone = errors.New("this repository has a local clone; remove it from disk with care")

// Remove takes a repository off the list and deletes its local state folder.
func (r *Repos) Remove(owner, name string) error {
	clone, err := r.d.Paths.Clone(owner, name)
	if err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	if _, err := os.Stat(clone); err == nil {
		return fmt.Errorf("%w: %s", ErrHasClone, clone)
	}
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
	if err := config.SaveRepos(r.d.Paths.Repos(), l); err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	state, err := r.d.Paths.State(owner, name)
	if err != nil {
		return fmt.Errorf("remove %s/%s: %w", owner, name, err)
	}
	if err := os.RemoveAll(state); err != nil {
		return fmt.Errorf("delete %s: %w", state, err)
	}
	r.d.Logger.Info("repository removed", "repo", owner+"/"+name)
	return nil
}

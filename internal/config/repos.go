package config

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
)

// reposVersion is the schema version repos.json is written with.
const reposVersion = 1

// ErrRepoExists reports adding a repository that is already in the list.
var ErrRepoExists = errors.New("repository already added")

// ErrRepoNotAdded reports a repository that is not in the list.
var ErrRepoNotAdded = errors.New("repository not added")

// Repo is one added repository and its remembered UI state (SPEC §4.4).
type Repo struct {
	Owner   string    `json:"owner"`
	Name    string    `json:"name"`
	AddedAt time.Time `json:"addedAt"`
	// LastBranch is the branch last checked out, restored on open (SPEC §7.2).
	LastBranch string `json:"lastBranch,omitempty"`
	// LastProject is the ID of the project last selected (SPEC §8.4).
	LastProject string `json:"lastProject,omitempty"`
}

// FullName is owner/name.
func (r Repo) FullName() string { return r.Owner + "/" + r.Name }

// same reports whether r is owner/name; GitHub names are case-insensitive.
func (r Repo) same(owner, name string) bool {
	return strings.EqualFold(r.Owner, owner) && strings.EqualFold(r.Name, name)
}

// RepoList is repos.json.
type RepoList struct {
	Version int    `json:"version"`
	Repos   []Repo `json:"repos"`
}

// LoadRepos reads repos.json; a missing file is an empty list.
func LoadRepos(path string) (RepoList, error) {
	l := RepoList{Version: reposVersion}
	err := readJSON(path, &l)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return RepoList{Version: reposVersion, Repos: []Repo{}}, nil
	case err != nil:
		return RepoList{}, err
	}
	if l.Version != reposVersion {
		return RepoList{}, fmt.Errorf("%s has version %d, which this build cannot read", path, l.Version)
	}
	if l.Repos == nil {
		l.Repos = []Repo{}
	}
	return l, nil
}

// SaveRepos writes repos.json.
func SaveRepos(path string, l RepoList) error {
	l.Version = reposVersion
	return writeJSON(path, l)
}

// Find returns the added repository owner/name.
func (l RepoList) Find(owner, name string) (Repo, bool) {
	i := slices.IndexFunc(l.Repos, func(r Repo) bool { return r.same(owner, name) })
	if i < 0 {
		return Repo{}, false
	}
	return l.Repos[i], true
}

// Add appends r, or reports ErrRepoExists.
func (l RepoList) Add(r Repo) (RepoList, error) {
	if err := ValidateRepoName(r.Owner, r.Name); err != nil {
		return l, err
	}
	if _, ok := l.Find(r.Owner, r.Name); ok {
		return l, fmt.Errorf("%w: %s", ErrRepoExists, r.FullName())
	}
	l.Repos = append(slices.Clone(l.Repos), r)
	return l, nil
}

// Remove drops owner/name, or reports ErrRepoNotAdded.
func (l RepoList) Remove(owner, name string) (RepoList, error) {
	i := slices.IndexFunc(l.Repos, func(r Repo) bool { return r.same(owner, name) })
	if i < 0 {
		return l, fmt.Errorf("%w: %s/%s", ErrRepoNotAdded, owner, name)
	}
	l.Repos = slices.Delete(slices.Clone(l.Repos), i, i+1)
	return l, nil
}

// Update applies fn to the added repository owner/name, or reports
// ErrRepoNotAdded.
func (l RepoList) Update(owner, name string, fn func(*Repo)) (RepoList, error) {
	i := slices.IndexFunc(l.Repos, func(r Repo) bool { return r.same(owner, name) })
	if i < 0 {
		return l, fmt.Errorf("%w: %s/%s", ErrRepoNotAdded, owner, name)
	}
	l.Repos = slices.Clone(l.Repos)
	fn(&l.Repos[i])
	return l, nil
}

// SameRepo reports whether owner1/name1 and owner2/name2 name the same
// repository; GitHub names are case-insensitive.
func SameRepo(owner1, name1, owner2, name2 string) bool {
	return Repo{Owner: owner1, Name: name1}.same(owner2, name2)
}

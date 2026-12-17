package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
)

// Input is a project as the setup wizard and repo settings edit it.
type Input struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Layout  Layout `json:"layout"`
	Primary string `json:"primary"`
	// LiteralDots is keySeparator: false (SPEC §9.4).
	LiteralDots bool `json:"literalDots"`
}

// apply checks in and copies it onto p.
func (in Input) apply(p Project) (Project, error) {
	clean, err := CleanPath(in.Path)
	if err != nil {
		return p, err
	}
	if in.Layout != LayoutFlat && in.Layout != LayoutNamespaced {
		return p, fmt.Errorf("%w: unknown layout %q", ErrInvalid, in.Layout)
	}
	if !i18n.ValidCode(in.Primary) {
		return p, fmt.Errorf("%w: %q is not a language code", ErrInvalid, in.Primary)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = DeriveName(clean)
	}
	p.Name, p.Path, p.Layout, p.Primary = name, clean, in.Layout, in.Primary
	p.KeySeparator = KeySeparator{Literal: in.LiteralDots}
	return p, nil
}

// Add returns c with a new project made from in, and that project. The new
// config is checked as a whole (unique, non-nested folders).
func (c Config) Add(in Input) (Config, Project, error) {
	p, err := in.apply(Project{ID: NewID()})
	if err != nil {
		return c, Project{}, err
	}
	next := c
	next.Projects = append(slices.Clone(c.Projects), p)
	if err := Validate(next); err != nil {
		return c, Project{}, err
	}
	return next, p, nil
}

// Update returns c with project id changed to in.
func (c Config) Update(id string, in Input) (Config, Project, error) {
	i := slices.IndexFunc(c.Projects, func(p Project) bool { return p.ID == id })
	if i < 0 {
		return c, Project{}, fmt.Errorf("%w: %s", ErrNoProject, id)
	}
	p, err := in.apply(c.Projects[i])
	if err != nil {
		return c, Project{}, err
	}
	next := c
	next.Projects = slices.Clone(c.Projects)
	next.Projects[i] = p
	if err := Validate(next); err != nil {
		return c, Project{}, err
	}
	return next, p, nil
}

// Remove returns c without project id.
func (c Config) Remove(id string) (Config, Project, error) {
	i := slices.IndexFunc(c.Projects, func(p Project) bool { return p.ID == id })
	if i < 0 {
		return c, Project{}, fmt.Errorf("%w: %s", ErrNoProject, id)
	}
	removed := c.Projects[i]
	next := c
	next.Projects = slices.Delete(slices.Clone(c.Projects), i, i+1)
	return next, removed, nil
}

// SnapshotPath is a project folder's snapshot folder on disk.
func SnapshotPath(repoDir, projectPath string) string {
	return filepath.Join(repoDir, filepath.FromSlash(projectPath), SnapshotDir)
}

// RemoveSnapshots deletes a project's snapshot folder (SPEC §8.5). Language
// files are never touched.
func RemoveSnapshots(repoDir string, p Project) error {
	if _, err := CleanPath(p.Path); err != nil {
		return err
	}
	return fsx.RemoveAll(SnapshotPath(repoDir, p.Path)) //nolint:wrapcheck // fsx names the path.
}

// MoveSnapshots moves the snapshot folder from the project folder from to
// the project folder to, when it exists at from and not at to (relocating a
// project, SPEC §8.6). It reports whether it moved anything.
func MoveSnapshots(repoDir, from, to string) (bool, error) {
	src, dst := SnapshotPath(repoDir, from), SnapshotPath(repoDir, to)
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if _, err := os.Stat(dst); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, fmt.Errorf("create %s: %w", filepath.Dir(dst), err)
	}
	if err := os.Rename(src, dst); err != nil {
		return false, fmt.Errorf("move the snapshots from %s to %s: %w", from, to, err)
	}
	// The old folder held only the snapshots; drop it when it is now empty.
	_ = os.Remove(filepath.Dir(src))
	return true, nil
}

package app

import (
	"errors"
	"fmt"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/project"
)

// SelectProject makes id the selected project and remembers it for the
// repository (SPEC §8.4).
func (s *Session) SelectProject(id string) (RepoState, error) {
	rs, err := s.current()
	if err != nil {
		return RepoState{}, err
	}
	st := rs.snapshot()
	if pickProject(st.Config, id) != id {
		return st, fmt.Errorf("select project %s: %w", id, project.ErrNoProject)
	}
	st = rs.update(func(st *RepoState) { st.ProjectID = id })
	if err := s.updateEntry(rs, func(r *config.Repo) { r.LastProject = id }); err != nil {
		s.d.Logger.Warn("could not remember the project", "error", err)
	}
	return st, nil
}

// FolderChildren lists the folders inside rel ("" for the root) of the
// clone, for the setup wizard's folder tree (SPEC §8.3).
func (s *Session) FolderChildren(rel string) ([]project.Dir, error) {
	var out []project.Dir
	err := s.withRepo(func(rs *repoSession) error {
		var err error
		out, err = project.ListDirs(rs.dir, rel)
		return wrap("list folders", err)
	})
	return out, err
}

// Suggestions lists the folders that look like i18n folders and are not
// used by a project yet (SPEC §8.3).
func (s *Session) Suggestions() ([]project.Folder, error) {
	var out []project.Folder
	err := s.withRepo(func(rs *repoSession) error {
		var used []string
		for _, p := range rs.snapshot().Config.Projects {
			used = append(used, p.Path)
		}
		var err error
		out, err = project.Suggest(rs.dir, used)
		return wrap("suggest folders", err)
	})
	return out, err
}

// InspectFolder detects the layout and languages of a folder (SPEC §8.3).
func (s *Session) InspectFolder(rel string) (project.Folder, error) {
	var out project.Folder
	err := s.withRepo(func(rs *repoSession) error {
		var err error
		out, err = project.Inspect(rs.dir, rel)
		return wrap("inspect the folder", err)
	})
	return out, err
}

// editConfig loads the config (or starts an empty one when the repository
// has none), applies fn, saves it to the working tree, and refreshes the
// state. An unreadable config is never overwritten (SPEC §8.2).
// after, when set, runs once the new config is saved and loaded, with the
// lock still held.
func (s *Session) editConfig(prefer func() string, fn func(rs *repoSession, c project.Config) (project.Config, error), after func(rs *repoSession) error) (RepoState, error) {
	var st RepoState
	err := s.withTree(func(rs *repoSession) error {
		c, err := project.Load(rs.dir)
		if errors.Is(err, project.ErrNoConfig) {
			c, err = project.Config{Version: project.Version, Projects: []project.Project{}}, nil
		}
		if err != nil {
			return wrap("read the project settings", err)
		}
		next, err := fn(rs, c)
		if err != nil {
			return err
		}
		if err := project.SaveWith(rs.dir, next, ownWriter{rs.ed.own}.WriteFile); err != nil {
			return wrap("save the project settings", err)
		}
		// Projects may have moved or been rebuilt: no file history fits.
		rs.ed.history.ClearAll()
		id := prefer()
		st = s.refresh(rs, id)
		if id != "" {
			if err := s.updateEntry(rs, func(r *config.Repo) { r.LastProject = id }); err != nil {
				s.d.Logger.Warn("could not remember the project", "error", err)
			}
		}
		if after != nil {
			return after(rs)
		}
		return nil
	})
	return st, err
}

// AddProjects adds projects to .openapplocalizer.json, creating it when the
// repository has none (SPEC §8.3 step 6). The first new project is
// selected. The file is committed by the first Apply.
func (s *Session) AddProjects(inputs []project.Input) (RepoState, error) {
	if len(inputs) == 0 {
		return RepoState{}, errors.New("add projects: none given")
	}
	var first string
	return s.editConfig(func() string { return first }, func(rs *repoSession, c project.Config) (project.Config, error) {
		for _, in := range inputs {
			next, p, err := c.Add(in)
			if err != nil {
				return c, fmt.Errorf("add the project at %s: %w", in.Path, err)
			}
			if first == "" {
				first = p.ID
			}
			c = next
			s.d.Logger.Info("project added", "repo", rs.owner+"/"+rs.name, "project", p.ID, "path", p.Path)
		}
		return c, nil
	}, nil)
}

// UpdateProject changes a project's name, folder, layout, primary language
// or key separator (SPEC §8.5). Snapshots are expected under a new folder;
// they are not moved (see RelocateProject). A new primary language
// rebuilds the snapshots the way first setup does.
func (s *Session) UpdateProject(id string, in project.Input) (RepoState, error) {
	primaryChanged := false
	return s.editConfig(func() string { return id }, func(_ *repoSession, c project.Config) (project.Config, error) {
		old, _ := c.Find(id)
		next, p, err := c.Update(id, in)
		primaryChanged = err == nil && old.Primary != p.Primary
		return next, wrap("change the project", err)
	}, func(rs *repoSession) error {
		if !primaryChanged || project.Broken(rs.dir, mustFind(rs, id)) {
			return nil
		}
		return s.rebuildBaseline(rs)
	})
}

// mustFind returns the project id of the repository's config, or a zero
// project (which Broken reports as broken) when it cannot be read.
func mustFind(rs *repoSession, id string) project.Project {
	c, err := project.Load(rs.dir)
	if err != nil {
		return project.Project{}
	}
	p, _ := c.Find(id)
	return p
}

// RelocateProject points a broken project at its new folder (SPEC §8.6).
// Its snapshot folder moves along when it is still at the old location and
// the new folder has none.
func (s *Session) RelocateProject(id, newPath string) (RepoState, error) {
	return s.editConfig(func() string { return id }, func(rs *repoSession, c project.Config) (project.Config, error) {
		old, ok := c.Find(id)
		if !ok {
			return c, fmt.Errorf("relocate %s: %w", id, project.ErrNoProject)
		}
		f, err := project.Inspect(rs.dir, newPath)
		if err != nil {
			return c, wrap("relocate the project", err)
		}
		layout := old.Layout
		if f.Layout != "" {
			layout = f.Layout
		}
		next, p, err := c.Update(id, project.Input{
			Name: old.Name, Path: newPath, Layout: layout, Primary: old.Primary, LiteralDots: old.KeySeparator.Literal,
		})
		if err != nil {
			return c, wrap("relocate the project", err)
		}
		if _, err := project.MoveSnapshots(rs.dir, old.Path, p.Path); err != nil {
			return c, wrap("relocate the project", err)
		}
		return next, nil
	}, nil)
}

// RemoveProject takes a project out of .openapplocalizer.json (SPEC §8.5)
// and, when deleteSnapshots is set, deletes its .openapplocalizer/ snapshot
// folder. Language files are never deleted.
func (s *Session) RemoveProject(id string, deleteSnapshots bool) (RepoState, error) {
	return s.editConfig(func() string { return "" }, func(rs *repoSession, c project.Config) (project.Config, error) {
		next, removed, err := c.Remove(id)
		if err != nil {
			return c, wrap("remove the project", err)
		}
		if deleteSnapshots {
			if err := project.RemoveSnapshots(rs.dir, removed); err != nil {
				return c, wrap("remove the project", err)
			}
		}
		s.d.Logger.Info("project removed", "repo", rs.owner+"/"+rs.name, "project", id, "snapshotsDeleted", deleteSnapshots)
		return next, nil
	}, nil)
}

// ProjectLanguages lists the languages found in a project's folder, for the
// primary-language picker in repo settings.
func (s *Session) ProjectLanguages(id string) ([]project.Language, error) {
	var out []project.Language
	err := s.withRepo(func(rs *repoSession) error {
		c, err := project.Load(rs.dir)
		if err != nil {
			return wrap("read the project settings", err)
		}
		p, ok := c.Find(id)
		if !ok {
			return fmt.Errorf("%w: %s", project.ErrNoProject, id)
		}
		out = project.LanguageCodes(rs.dir, p)
		return nil
	})
	return out, err
}

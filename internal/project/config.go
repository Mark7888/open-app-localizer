// Package project reads and writes .openapplocalizer.json, the committed
// list of a repository's i18n projects, and finds i18n folders in a clone
// for project setup (SPEC §8).
//
// Whatever the file holds, OAL never overwrites one it cannot read: a file
// that is not valid JSON, or that has an unknown version, is reported and
// left alone (SPEC §8.2).
package project

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
)

// FileName is the config file at the repository root.
const FileName = ".openapplocalizer.json"

// SnapshotDir is the snapshot folder inside every project folder (SPEC §10.1).
const SnapshotDir = ".openapplocalizer"

// Version is the schema version this build reads and writes.
const Version = 1

// Errors from loading and saving.
var (
	// ErrNoConfig is a repository without .openapplocalizer.json: project
	// setup runs (SPEC §8.3).
	ErrNoConfig = errors.New("the repository has no " + FileName)
	// ErrUnreadable is a config file that is not valid JSON or has an
	// unknown version. It is shown with the reason and never overwritten.
	ErrUnreadable = errors.New(FileName + " cannot be read")
	// ErrInvalid is a config that breaks a rule (SPEC §8.2).
	ErrInvalid = errors.New("invalid project settings")
	// ErrNoProject is a project ID that is not in the config.
	ErrNoProject = errors.New("no such project")
)

// Layout is how a project's language files are arranged (SPEC §9.1).
type Layout string

// The layouts.
const (
	// LayoutFlat is <path>/<code>.json.
	LayoutFlat Layout = "flat"
	// LayoutNamespaced is <path>/<code>/<namespace>.json.
	LayoutNamespaced Layout = "namespaced"
)

// KeySeparator is the i18next keySeparator: "." (nested keys) or false
// (literal dots, SPEC §9.4). In JSON it is the string "." or false.
type KeySeparator struct {
	// Literal is keySeparator: false.
	Literal bool `json:"literal"`
}

// MarshalJSON writes "." or false.
func (k KeySeparator) MarshalJSON() ([]byte, error) {
	if k.Literal {
		return []byte("false"), nil
	}
	return []byte(`"."`), nil
}

// UnmarshalJSON reads "." or false; a missing value means ".".
func (k *KeySeparator) UnmarshalJSON(b []byte) error {
	switch string(bytes.TrimSpace(b)) {
	case `"."`, "null":
		k.Literal = false
	case "false":
		k.Literal = true
	default:
		return fmt.Errorf(`keySeparator must be "." or false, not %s`, b)
	}
	return nil
}

// Project is one i18n folder with its languages and snapshots (SPEC §8.1).
type Project struct {
	// ID is stable and random; local state is keyed by it.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Path is the folder relative to the repository root, '/'-separated.
	Path    string `json:"path"`
	Layout  Layout `json:"layout"`
	Primary string `json:"primary"`
	// KeySeparator defaults to ".".
	KeySeparator KeySeparator `json:"keySeparator"`
}

// Config is .openapplocalizer.json (SPEC §8.2).
type Config struct {
	Version  int       `json:"version"`
	Projects []Project `json:"projects"`
	// AI holds the repo-wide AI overrides (SPEC §14.2), kept raw so keys
	// OAL does not know survive a save; the app reads and merges the ones
	// it knows.
	AI json.RawMessage `json:"ai,omitempty"`
}

// Find returns the project with id.
func (c Config) Find(id string) (Project, bool) {
	for _, p := range c.Projects {
		if p.ID == id {
			return p, true
		}
	}
	return Project{}, false
}

// Load reads <repoDir>/.openapplocalizer.json. A missing file is
// ErrNoConfig; one that is not valid JSON or has an unknown version is
// ErrUnreadable with the reason. Load does not check the rules; see
// Validate.
func Load(repoDir string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(repoDir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, ErrNoConfig
	}
	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", FileName, err)
	}
	return Parse(b)
}

// Parse reads the content of a config file.
func Parse(b []byte) (Config, error) {
	var head struct {
		Version *int `json:"version"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if head.Version == nil {
		return Config{}, fmt.Errorf("%w: it has no version", ErrUnreadable)
	}
	if *head.Version != Version {
		return Config{}, fmt.Errorf("%w: version %d is not supported by this version of Open App Localizer (it reads version %d)", ErrUnreadable, *head.Version, Version)
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if c.Projects == nil {
		c.Projects = []Project{}
	}
	return c, nil
}

// Save validates c and writes it to <repoDir>/.openapplocalizer.json,
// atomically, indented with two spaces. It refuses to replace a file that
// Load cannot read (SPEC §8.2).
func Save(repoDir string, c Config) error {
	return SaveWith(repoDir, c, func(path string, data []byte) error {
		return fsx.WriteFileAtomic(path, data, 0o644) //nolint:wrapcheck // SaveWith wraps it.
	})
}

// SaveWith is Save writing through write, which must write atomically.
// The app passes its own writer so the file watcher knows the write is
// OAL's (SPEC §10.7).
func SaveWith(repoDir string, c Config, write func(path string, data []byte) error) error {
	if _, err := Load(repoDir); err != nil && !errors.Is(err, ErrNoConfig) {
		return fmt.Errorf("refusing to overwrite %s: %w", FileName, err)
	}
	c.Version = Version
	if c.Projects == nil {
		c.Projects = []Project{}
	}
	if err := Validate(c); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return fmt.Errorf("encode %s: %w", FileName, err)
	}
	if err := write(filepath.Join(repoDir, FileName), buf.Bytes()); err != nil {
		return fmt.Errorf("save %s: %w", FileName, err)
	}
	return nil
}

var idRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// NewID returns a random project ID: 16 hex digits.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails (Go 1.24+).
	return hex.EncodeToString(b[:])
}

// CleanPath normalises a project folder as the user or the folder picker
// gives it: '/'-separated, relative, without "." segments or a trailing
// slash. It rejects paths that leave the repository, the repository root
// itself, and paths into .git or a snapshot folder.
func CleanPath(p string) (string, error) {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" || strings.HasPrefix(p, "/") || (len(p) >= 2 && p[1] == ':') {
		return "", fmt.Errorf("%w: the folder %q must be a folder inside the repository", ErrInvalid, p)
	}
	p = path.Clean(p)
	if p == "." {
		return "", fmt.Errorf("%w: the project folder cannot be the repository root", ErrInvalid)
	}
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "..":
			return "", fmt.Errorf("%w: the folder %q leaves the repository", ErrInvalid, p)
		case ".git", SnapshotDir:
			return "", fmt.Errorf("%w: the folder %q is inside %s", ErrInvalid, p, seg)
		}
	}
	return p, nil
}

// Problem is one broken rule in a config.
type Problem struct {
	// ProjectID is the project it concerns, or "" for the whole file.
	ProjectID string `json:"projectId"`
	Message   string `json:"message"`
}

// Problems lists every rule c breaks (SPEC §8.2): IDs, names, paths
// (unique, not nested in each other), layouts and primary languages.
func Problems(c Config) []Problem {
	var out []Problem
	add := func(id, format string, args ...any) {
		out = append(out, Problem{ProjectID: id, Message: fmt.Sprintf(format, args...)})
	}
	ids := map[string]bool{}
	for _, p := range c.Projects {
		label := p.Name
		if label == "" {
			label = p.Path
		}
		switch {
		case !idRE.MatchString(p.ID):
			add(p.ID, "Project %q has an invalid ID %q.", label, p.ID)
		case ids[p.ID]:
			add(p.ID, "Project ID %q is used twice.", p.ID)
		}
		ids[p.ID] = true
		if strings.TrimSpace(p.Name) == "" {
			add(p.ID, "Project at %q has no name.", p.Path)
		}
		if clean, err := CleanPath(p.Path); err != nil || clean != p.Path {
			add(p.ID, "Project %q has an invalid folder %q.", label, p.Path)
		}
		if p.Layout != LayoutFlat && p.Layout != LayoutNamespaced {
			add(p.ID, "Project %q has an unknown layout %q (use \"flat\" or \"namespaced\").", label, p.Layout)
		}
		if !i18n.ValidCode(p.Primary) {
			add(p.ID, "Project %q has an invalid primary language %q.", label, p.Primary)
		}
	}
	for i, a := range c.Projects {
		for _, b := range c.Projects[i+1:] {
			switch {
			case a.Path == b.Path:
				add(b.ID, "Projects %q and %q use the same folder %q.", a.Name, b.Name, a.Path)
			case nested(a.Path, b.Path):
				add(b.ID, "Project %q (%s) is inside project %q (%s); project folders cannot be nested.", b.Name, b.Path, a.Name, a.Path)
			case nested(b.Path, a.Path):
				add(a.ID, "Project %q (%s) is inside project %q (%s); project folders cannot be nested.", a.Name, a.Path, b.Name, b.Path)
			}
		}
	}
	return out
}

// nested reports whether inner lies inside outer.
func nested(outer, inner string) bool {
	return strings.HasPrefix(inner, outer+"/")
}

// Validate returns ErrInvalid listing every problem, or nil.
func Validate(c Config) error {
	ps := Problems(c)
	if len(ps) == 0 {
		return nil
	}
	msgs := make([]string, len(ps))
	for i, p := range ps {
		msgs[i] = p.Message
	}
	return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(msgs, " "))
}

// genericNames are folder names that say nothing about which app a project
// belongs to, skipped when deriving a name from the path (SPEC §8.2).
var genericNames = map[string]bool{
	"locales": true, "locale": true, "i18n": true, "l10n": true, "public": true,
	"src": true, "lang": true, "langs": true, "languages": true, "translations": true,
	"translation": true, "assets": true, "static": true, "res": true, "resources": true,
	"messages": true,
}

// DeriveName is the default project name for a folder: the nearest path
// segment that is not a generic name ("apps/web/public/locales" → "web"),
// or the last segment when all are generic.
func DeriveName(p string) string {
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i := len(segs) - 1; i >= 0; i-- {
		if s := segs[i]; s != "" && !genericNames[strings.ToLower(s)] {
			return s
		}
	}
	return segs[len(segs)-1]
}

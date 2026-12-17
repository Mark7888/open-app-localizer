package gitx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/fsx"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// Timeouts for the commands this package runs.
const (
	localTimeout   = 30 * time.Second
	networkTimeout = 10 * time.Minute
	// A first clone of a large repository on a slow line can take long; the
	// user can cancel it at any time.
	cloneTimeout = 2 * time.Hour
)

// Errors callers act on.
var (
	// ErrConflict is a pull git could not do cleanly. The clone has been put
	// back where it was; the conflict dialog follows (SPEC §7.5).
	ErrConflict = errors.New("the pull could not be done cleanly")
	// ErrPushRejected is a push the remote refused because it has commits
	// the local branch lacks (SPEC §17.4).
	ErrPushRejected = errors.New("the remote has changes you do not have yet")
	// ErrNoUpstream is an operation that needs the branch's upstream on a
	// branch that has none (not published yet).
	ErrNoUpstream = errors.New("the branch has no upstream")
	// ErrDetached is a working tree whose HEAD is not on a branch.
	ErrDetached = errors.New("HEAD is not on a branch")
	// ErrBranchExists is creating a branch whose name is taken.
	ErrBranchExists = errors.New("a branch with this name already exists")
	// ErrInvalidBranch is a name git does not accept as a branch name.
	ErrInvalidBranch = errors.New("not a valid branch name")
	// ErrUnknownBranch is a branch that is neither local nor on origin.
	ErrUnknownBranch = errors.New("no such branch")
)

// Repo is a clone on disk.
type Repo struct {
	git *tools.Git
	dir string
}

// Open returns the clone at dir. It does not check that one is there; see
// IsClone.
func Open(git *tools.Git, dir string) *Repo { return &Repo{git: git, dir: dir} }

// Dir is the clone's folder.
func (r *Repo) Dir() string { return r.dir }

// IsClone reports whether dir holds a git clone (has a .git folder).
func IsClone(dir string) bool {
	fi, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && fi.IsDir()
}

// run runs a local git command in the clone and returns its trimmed stdout.
func (r *Repo) run(ctx context.Context, args ...string) (string, error) {
	res, err := r.git.Run(ctx, r.dir, localTimeout, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", firstArg(args), err)
	}
	return strings.TrimRight(string(res.Stdout), "\r\n"), nil
}

// network runs a networked git command in the clone.
func (r *Repo) network(ctx context.Context, args ...string) (tools.Result, error) {
	res, err := r.git.RunNetwork(ctx, r.dir, networkTimeout, args...)
	if err != nil {
		return res, fmt.Errorf("git %s: %w", firstArg(args), err)
	}
	return res, nil
}

func firstArg(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

// ---------------------------------------------------------------- clone

// CloneProgress is one step of a clone, parsed from git's progress meter.
type CloneProgress struct {
	// Phase is git's name for the step: "Receiving objects", "Resolving
	// deltas", …
	Phase string `json:"phase"`
	// Percent is 0–100 within the phase.
	Percent int `json:"percent"`
}

var progressRE = regexp.MustCompile(`^(?:remote:\s*)?([A-Za-z][A-Za-z ]*?):\s+(\d{1,3})%`)

// ParseProgress reads one line of git's progress output.
func ParseProgress(line string) (CloneProgress, bool) {
	m := progressRE.FindStringSubmatch(line)
	if m == nil {
		return CloneProgress{}, false
	}
	n, _ := strconv.Atoi(m[2])
	return CloneProgress{Phase: m[1], Percent: min(n, 100)}, true
}

// Clone clones url into dir (SPEC §6.3). It clones into a temporary folder
// next to dir and renames it into place when done, so a cancelled or failed
// clone never leaves a half-cloned dir behind. Cancel it through ctx.
// onProgress (may be nil) is called as git reports progress.
func Clone(ctx context.Context, git *tools.Git, url, dir string, onProgress func(CloneProgress)) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", parent, err)
	}
	tmp := filepath.Join(parent, "."+filepath.Base(dir)+".cloning")
	if err := fsx.RemoveAll(tmp); err != nil {
		return fmt.Errorf("clear an earlier unfinished clone: %w", err)
	}
	var progress func(string)
	if onProgress != nil {
		progress = func(line string) {
			if p, ok := ParseProgress(line); ok {
				onProgress(p)
			}
		}
	}
	_, err := git.RunNetworkProgress(ctx, parent, cloneTimeout, progress, "clone", "--progress", "--", url, tmp)
	if err != nil {
		_ = fsx.RemoveAll(tmp)
		return fmt.Errorf("clone %s: %w", url, withoutProgress(err))
	}
	if err := os.Rename(tmp, dir); err != nil {
		_ = fsx.RemoveAll(tmp)
		return fmt.Errorf("move the clone into place: %w", err)
	}
	return nil
}

// withoutProgress drops git's progress-meter lines from an ExitError's
// stderr, which otherwise buries the one line that says what went wrong.
func withoutProgress(err error) error {
	var exit *tools.ExitError
	if !errors.As(err, &exit) {
		return err
	}
	var keep []string
	for _, l := range strings.FieldsFunc(exit.Stderr, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if _, ok := ParseProgress(l); ok || strings.HasPrefix(l, "Cloning into") {
			continue
		}
		keep = append(keep, strings.TrimSpace(l))
	}
	return &tools.ExitError{Cmd: exit.Cmd, Code: exit.Code, Stderr: strings.Join(keep, "\n")}
}

// ---------------------------------------------------------------- fetch and remote status

// Fetch runs `git fetch --prune origin` (SPEC §7.1).
func (r *Repo) Fetch(ctx context.Context) error {
	_, err := r.network(ctx, "fetch", "--prune", "origin")
	return err
}

// CurrentBranch is the checked-out branch, or ErrDetached.
func (r *Repo) CurrentBranch(ctx context.Context) (string, error) {
	res, err := r.git.Run(ctx, r.dir, localTimeout, "symbolic-ref", "--short", "-q", "HEAD")
	var exit *tools.ExitError
	if errors.As(err, &exit) && exit.Code == 1 {
		return "", ErrDetached
	}
	if err != nil {
		return "", fmt.Errorf("read the current branch: %w", err)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// DefaultBranch is the remote's default branch (origin/HEAD), or "" when the
// clone does not know it.
func (r *Repo) DefaultBranch(ctx context.Context) string {
	out, err := r.run(ctx, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(out, "origin/")
}

// Upstream is the current branch's upstream ("origin/main"), and false when
// it has none: a new local branch that is not published, or one whose remote
// branch is gone.
func (r *Repo) Upstream(ctx context.Context) (string, bool, error) {
	res, err := r.git.Run(ctx, r.dir, localTimeout, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	var exit *tools.ExitError
	if errors.As(err, &exit) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read the upstream: %w", err)
	}
	return strings.TrimSpace(string(res.Stdout)), true, nil
}

// RemoteStatus is how the current branch stands against its upstream
// (SPEC §7.3).
type RemoteStatus struct {
	Branch string `json:"branch"`
	// Upstream is "origin/<branch>", or "" when not published.
	Upstream    string `json:"upstream"`
	HasUpstream bool   `json:"hasUpstream"`
	// Ahead counts local commits the upstream lacks; without an upstream,
	// the commits on no remote branch.
	Ahead int `json:"ahead"`
	// Behind counts upstream commits the local branch lacks.
	Behind int `json:"behind"`
}

// RemoteStatus computes ahead/behind with
// `git rev-list --left-right --count HEAD...@{u}`.
func (r *Repo) RemoteStatus(ctx context.Context) (RemoteStatus, error) {
	branch, err := r.CurrentBranch(ctx)
	if err != nil {
		return RemoteStatus{}, err
	}
	st := RemoteStatus{Branch: branch}
	up, ok, err := r.Upstream(ctx)
	if err != nil {
		return st, err
	}
	if !ok {
		out, err := r.run(ctx, "rev-list", "--count", "HEAD", "--not", "--remotes")
		if err != nil {
			return st, err
		}
		st.Ahead, _ = strconv.Atoi(out)
		return st, nil
	}
	st.Upstream, st.HasUpstream = up, true
	out, err := r.run(ctx, "rev-list", "--left-right", "--count", "HEAD...@{u}")
	if err != nil {
		return st, err
	}
	st.Ahead, st.Behind, err = parseLeftRight(out)
	return st, err
}

func parseLeftRight(out string) (int, int, error) {
	f := strings.Fields(out)
	if len(f) != 2 {
		return 0, 0, fmt.Errorf("unexpected rev-list output %q", out)
	}
	a, err1 := strconv.Atoi(f[0])
	b, err2 := strconv.Atoi(f[1])
	if err := errors.Join(err1, err2); err != nil {
		return 0, 0, fmt.Errorf("unexpected rev-list output %q: %w", out, err)
	}
	return a, b, nil
}

// ---------------------------------------------------------------- branches

// Branch is one entry of the branch picker: local, on origin, or both
// (SPEC §7.2).
type Branch struct {
	Name    string `json:"name"`
	Local   bool   `json:"local"`
	Remote  bool   `json:"remote"`
	Current bool   `json:"current"`
}

// Branches lists local and origin branches together, one entry per name,
// sorted by name.
func (r *Repo) Branches(ctx context.Context) ([]Branch, error) {
	out, err := r.run(ctx, "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes/origin")
	if err != nil {
		return nil, err
	}
	current, err := r.CurrentBranch(ctx)
	if err != nil && !errors.Is(err, ErrDetached) {
		return nil, err
	}
	return parseBranches(out, current), nil
}

func parseBranches(out, current string) []Branch {
	byName := map[string]*Branch{}
	get := func(name string) *Branch {
		if b, ok := byName[name]; ok {
			return b
		}
		b := &Branch{Name: name, Current: name == current}
		byName[name] = b
		return b
	}
	for _, ref := range strings.Split(out, "\n") {
		ref = strings.TrimSpace(ref)
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			get(strings.TrimPrefix(ref, "refs/heads/")).Local = true
		case strings.HasPrefix(ref, "refs/remotes/origin/"):
			name := strings.TrimPrefix(ref, "refs/remotes/origin/")
			if name != "HEAD" {
				get(name).Remote = true
			}
		}
	}
	list := make([]Branch, 0, len(byName))
	for _, b := range byName {
		list = append(list, *b)
	}
	slices.SortFunc(list, func(a, b Branch) int { return strings.Compare(a.Name, b.Name) })
	return list
}

// Checkout checks out name like `git checkout <name>`: a branch only on
// origin gets a local branch tracking it (SPEC §7.2). The working tree must
// be clean or git refuses; callers Discard first after confirming.
func (r *Repo) Checkout(ctx context.Context, name string) error {
	branches, err := r.Branches(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(branches, func(b Branch) bool { return b.Name == name })
	switch {
	case i < 0:
		return fmt.Errorf("%w: %s", ErrUnknownBranch, name)
	case branches[i].Local:
		_, err = r.run(ctx, "checkout", name, "--")
	default:
		_, err = r.run(ctx, "checkout", "-b", name, "--track", "origin/"+name)
	}
	if err != nil {
		return fmt.Errorf("check out %s: %w", name, err)
	}
	return nil
}

// ValidateBranchName checks name with `git check-ref-format --branch`.
func (r *Repo) ValidateBranchName(ctx context.Context, name string) error {
	if name == "" || strings.HasPrefix(name, "-") || strings.Contains(name, "@{") || name == "HEAD" {
		return fmt.Errorf("%w: %q", ErrInvalidBranch, name)
	}
	if _, err := r.git.Run(ctx, r.dir, localTimeout, "check-ref-format", "--branch", name); err != nil {
		return fmt.Errorf("%w: %q", ErrInvalidBranch, name)
	}
	return nil
}

// CreateBranch creates name from the current HEAD and checks it out. It is
// not pushed; the first push sets its upstream (SPEC §7.2, §17.4).
func (r *Repo) CreateBranch(ctx context.Context, name string) error {
	if err := r.ValidateBranchName(ctx, name); err != nil {
		return err
	}
	branches, err := r.Branches(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(branches, func(b Branch) bool { return b.Name == name }) {
		return fmt.Errorf("%w: %s", ErrBranchExists, name)
	}
	if _, err := r.run(ctx, "checkout", "-b", name); err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	return nil
}

// ---------------------------------------------------------------- working tree

// ChangeKind is what happened to a file in the working tree or index.
type ChangeKind string

// The kinds of change.
const (
	ChangeModified   ChangeKind = "modified"
	ChangeAdded      ChangeKind = "added"
	ChangeDeleted    ChangeKind = "deleted"
	ChangeRenamed    ChangeKind = "renamed"
	ChangeUntracked  ChangeKind = "untracked"
	ChangeConflicted ChangeKind = "conflicted"
)

// Change is one changed file.
type Change struct {
	Path string `json:"path"`
	// OrigPath is the old path of a rename.
	OrigPath string     `json:"origPath,omitempty"`
	Kind     ChangeKind `json:"kind"`
}

// LocalChanges lists uncommitted changes, staged or not, and untracked files
// (`git status --porcelain=v2 -z --untracked-files=all`). Ignored files are
// not listed: `clean -fd` keeps them too.
func (r *Repo) LocalChanges(ctx context.Context) ([]Change, error) {
	res, err := r.git.Run(ctx, r.dir, localTimeout, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if err != nil {
		return nil, fmt.Errorf("read the working tree status: %w", err)
	}
	return ParseStatus(string(res.Stdout))
}

// ChangesIn is LocalChanges limited to paths: what a commit of those paths
// would contain (SPEC §17.2).
func (r *Repo) ChangesIn(ctx context.Context, paths ...string) ([]Change, error) {
	args := append([]string{"status", "--porcelain=v2", "-z", "--untracked-files=all", "--"}, paths...)
	res, err := r.git.Run(ctx, r.dir, localTimeout, args...)
	if err != nil {
		return nil, fmt.Errorf("read the working tree status: %w", err)
	}
	return ParseStatus(string(res.Stdout))
}

// ShowFile reads a file as it is in rev ("HEAD"); path is relative to the
// repository root, '/'-separated. A file rev does not have (or a rev that
// does not exist yet, as in a repository without commits) is reported as
// absent, not as an error.
func (r *Repo) ShowFile(ctx context.Context, rev, path string) ([]byte, bool, error) {
	res, err := r.git.Run(ctx, r.dir, localTimeout, "show", rev+":"+path)
	var exit *tools.ExitError
	if errors.As(err, &exit) && exit.Code == 128 {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s at %s: %w", path, rev, err)
	}
	return res.Stdout, true, nil
}

// ParseStatus parses `git status --porcelain=v2 -z` output.
func ParseStatus(out string) ([]Change, error) {
	recs := strings.Split(out, "\x00")
	changes := []Change{}
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if rec == "" || rec[0] == '#' || rec[0] == '!' {
			continue
		}
		switch rec[0] {
		case '?':
			changes = append(changes, Change{Path: strings.TrimPrefix(rec, "? "), Kind: ChangeUntracked})
		case '1':
			f := strings.SplitN(rec, " ", 9)
			if len(f) != 9 {
				return nil, fmt.Errorf("unexpected status line %q", rec)
			}
			changes = append(changes, Change{Path: f[8], Kind: kindOf(f[1])})
		case '2':
			f := strings.SplitN(rec, " ", 10)
			if len(f) != 10 || i+1 >= len(recs) {
				return nil, fmt.Errorf("unexpected status line %q", rec)
			}
			i++
			c := Change{Path: f[9], OrigPath: recs[i], Kind: ChangeRenamed}
			if strings.Contains(f[1], "D") {
				c.Kind = ChangeDeleted
			}
			changes = append(changes, c)
		case 'u':
			f := strings.SplitN(rec, " ", 11)
			if len(f) != 11 {
				return nil, fmt.Errorf("unexpected status line %q", rec)
			}
			changes = append(changes, Change{Path: f[10], Kind: ChangeConflicted})
		default:
			return nil, fmt.Errorf("unexpected status line %q", rec)
		}
	}
	return changes, nil
}

// kindOf reads a porcelain v2 XY field (index, then working tree).
func kindOf(xy string) ChangeKind {
	switch {
	case strings.Contains(xy, "D"):
		return ChangeDeleted
	case strings.Contains(xy, "A"):
		return ChangeAdded
	case strings.ContainsAny(xy, "RC"):
		return ChangeRenamed
	default:
		return ChangeModified
	}
}

// Discard throws away every uncommitted change in the whole working tree:
// `git reset --hard` and `git clean -fd`. Confirm with the user first,
// listing LocalChanges (SPEC §7.2).
func (r *Repo) Discard(ctx context.Context) error {
	if _, err := r.run(ctx, "reset", "--hard"); err != nil {
		return err
	}
	_, err := r.run(ctx, "clean", "-fd")
	return err
}

// ---------------------------------------------------------------- pull

// conflictSignals are what git prints when a pull stopped for a reason the
// conflict dialog handles, as opposed to a network or auth failure.
var conflictSignals = []string{
	"conflict",
	"would be overwritten",
	"could not apply",
	"cannot pull with rebase",
	"cannot rebase",
	"resolve all conflicts",
	"needs merge",
	"untracked working tree files",
	"applying autostash",
}

// Pull runs `git pull --rebase --autostash`, explicitly, so the result does
// not depend on the user's pull.rebase or pull.ff (SPEC §7.4). When git
// cannot finish cleanly it puts the clone back where it was (aborting the
// rebase, or restoring the autostash) and returns ErrConflict with git's
// message.
func (r *Repo) Pull(ctx context.Context) error {
	if _, ok, err := r.Upstream(ctx); err != nil {
		return err
	} else if !ok {
		return ErrNoUpstream
	}
	head, err := r.run(ctx, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	res, err := r.network(ctx, "pull", "--rebase", "--autostash")
	output := strings.ToLower(string(res.Stdout) + "\n" + string(res.Stderr))
	if err != nil && r.rebaseInProgress() {
		if _, aerr := r.run(ctx, "rebase", "--abort"); aerr != nil {
			return errors.Join(fmt.Errorf("%w: %w", ErrConflict, err), fmt.Errorf("undo the stopped rebase: %w", aerr))
		}
		return fmt.Errorf("%w: %w", ErrConflict, err)
	}
	// A rebase that went through but whose autostash did not re-apply
	// cleanly leaves conflict markers; some git versions still exit 0.
	stashConflict := strings.Contains(output, "applying autostash resulted in conflicts")
	if !stashConflict {
		if changes, serr := r.LocalChanges(ctx); serr == nil {
			stashConflict = slices.ContainsFunc(changes, func(c Change) bool { return c.Kind == ChangeConflicted })
		}
	}
	if stashConflict {
		if rerr := r.restoreAutostash(ctx, head); rerr != nil {
			return errors.Join(ErrConflict, rerr)
		}
		return fmt.Errorf("%w: your local changes conflict with the new commits", ErrConflict)
	}
	if err == nil {
		return nil
	}
	if isConflictOutput(output) {
		return fmt.Errorf("%w: %w", ErrConflict, err)
	}
	return err
}

func isConflictOutput(output string) bool {
	for _, s := range conflictSignals {
		if strings.Contains(output, s) {
			return true
		}
	}
	return false
}

// rebaseInProgress reports whether a rebase stopped half-way.
func (r *Repo) rebaseInProgress() bool {
	for _, d := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(r.dir, ".git", d)); err == nil {
			return true
		}
	}
	return false
}

// restoreAutostash puts the clone back to head with the local changes the
// autostash saved, after they failed to apply on top of the pulled commits.
func (r *Repo) restoreAutostash(ctx context.Context, head string) error {
	top, err := r.run(ctx, "stash", "list", "-1", "--format=%gs")
	if err != nil {
		return err
	}
	if _, err := r.run(ctx, "reset", "--hard", head); err != nil {
		return err
	}
	if !strings.Contains(strings.ToLower(top), "autostash") {
		return fmt.Errorf("the autostash entry was not found; check `git stash list` in %s", r.dir)
	}
	if _, err := r.run(ctx, "stash", "pop"); err != nil {
		return fmt.Errorf("re-apply your local changes (they are kept in `git stash list`): %w", err)
	}
	return nil
}

// ForcePull makes the branch exactly its upstream: `git reset --hard @{u}`
// and `git clean -fd` (SPEC §7.5). Confirm with the user first, listing
// LossForForcePull.
func (r *Repo) ForcePull(ctx context.Context) error {
	if _, ok, err := r.Upstream(ctx); err != nil {
		return err
	} else if !ok {
		return ErrNoUpstream
	}
	if _, err := r.run(ctx, "reset", "--hard", "@{u}"); err != nil {
		return err
	}
	_, err := r.run(ctx, "clean", "-fd")
	return err
}

// ---------------------------------------------------------------- commits and loss lists

// Commit is one commit in a list of unpushed commits (SPEC §17.5).
type Commit struct {
	Hash    string    `json:"hash"`
	Subject string    `json:"subject"`
	Author  string    `json:"author"`
	Time    time.Time `json:"time"`
	Files   []string  `json:"files"`
}

// Unpushed lists the current branch's commits its upstream lacks; without an
// upstream, the commits on no remote branch. Newest first.
func (r *Repo) Unpushed(ctx context.Context) ([]Commit, error) {
	_, ok, err := r.Upstream(ctx)
	if err != nil {
		return nil, err
	}
	if ok {
		return r.log(ctx, "@{u}..HEAD")
	}
	return r.log(ctx, "HEAD", "--not", "--remotes")
}

// UnpushedAll lists the commits of every local branch that are on no remote
// branch: what deleting the clone would lose (SPEC §6.5).
func (r *Repo) UnpushedAll(ctx context.Context) ([]Commit, error) {
	return r.log(ctx, "--branches", "--not", "--remotes")
}

const (
	recSep   = "\x1e"
	fieldSep = "\x1f"
)

func (r *Repo) log(ctx context.Context, revs ...string) ([]Commit, error) {
	args := append([]string{"-c", "core.quotePath=false", "log", "--format=" + recSep + "%H" + fieldSep + "%an" + fieldSep + "%aI" + fieldSep + "%s", "--name-only"}, revs...)
	out, err := r.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("list unpushed commits: %w", err)
	}
	return ParseLog(out)
}

// ParseLog parses the output of the log format used by Unpushed.
func ParseLog(out string) ([]Commit, error) {
	commits := []Commit{}
	for _, rec := range strings.Split(out, recSep) {
		if strings.TrimSpace(rec) == "" {
			continue
		}
		header, rest, _ := strings.Cut(rec, "\n")
		f := strings.SplitN(header, fieldSep, 4)
		if len(f) != 4 {
			return nil, fmt.Errorf("unexpected log record %q", header)
		}
		when, err := time.Parse(time.RFC3339, f[2])
		if err != nil {
			return nil, fmt.Errorf("unexpected commit time %q: %w", f[2], err)
		}
		c := Commit{Hash: f[0], Author: f[1], Time: when, Subject: f[3], Files: []string{}}
		for _, l := range strings.Split(rest, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				c.Files = append(c.Files, l)
			}
		}
		commits = append(commits, c)
	}
	return commits, nil
}

// Loss is what a destructive operation would throw away.
type Loss struct {
	Commits []Commit `json:"commits"`
	Changes []Change `json:"changes"`
}

// Empty reports whether nothing would be lost.
func (l Loss) Empty() bool { return len(l.Commits) == 0 && len(l.Changes) == 0 }

// LossForForcePull is what ForcePull would lose: unpushed commits and every
// uncommitted change (SPEC §7.5).
func (r *Repo) LossForForcePull(ctx context.Context) (Loss, error) {
	commits, err := r.Unpushed(ctx)
	if err != nil {
		return Loss{}, err
	}
	changes, err := r.LocalChanges(ctx)
	if err != nil {
		return Loss{}, err
	}
	return Loss{Commits: commits, Changes: changes}, nil
}

// LossForRemoval is what deleting the clone would lose: unpushed commits on
// every branch and every uncommitted change (SPEC §6.5).
func (r *Repo) LossForRemoval(ctx context.Context) (Loss, error) {
	commits, err := r.UnpushedAll(ctx)
	if err != nil {
		return Loss{}, err
	}
	changes, err := r.LocalChanges(ctx)
	if err != nil {
		return Loss{}, err
	}
	return Loss{Commits: commits, Changes: changes}, nil
}

// ---------------------------------------------------------------- push

// Push pushes the current branch to origin (SPEC §17.4): to its upstream, or,
// with none yet, as `push -u origin <branch>`, which sets it. A push the
// remote refuses as non-fast-forward returns ErrPushRejected.
func (r *Repo) Push(ctx context.Context) error {
	branch, err := r.CurrentBranch(ctx)
	if err != nil {
		return err
	}
	up, ok, err := r.Upstream(ctx)
	if err != nil {
		return err
	}
	args := []string{"push", "-u", "origin", branch}
	if ok {
		target := strings.TrimPrefix(up, "origin/")
		args = []string{"push", "origin", "refs/heads/" + branch + ":refs/heads/" + target}
	}
	_, err = r.network(ctx, args...)
	var exit *tools.ExitError
	if errors.As(err, &exit) && isRejected(exit.Stderr) {
		return fmt.Errorf("%w: %w", ErrPushRejected, err)
	}
	return err
}

func isRejected(stderr string) bool {
	s := strings.ToLower(stderr)
	return strings.Contains(s, "[rejected]") || strings.Contains(s, "non-fast-forward") || strings.Contains(s, "fetch first")
}

// ---------------------------------------------------------------- commit

// Author is the commit author from the user's git config (SPEC §3.4).
type Author struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Complete reports whether both name and email are set.
func (a Author) Complete() bool { return a.Name != "" && a.Email != "" }

// Author reads user.name and user.email as git would use them in this
// clone; an unset one is "".
func (r *Repo) Author(ctx context.Context) (Author, error) {
	get := func(key string) (string, error) {
		res, err := r.git.Run(ctx, r.dir, localTimeout, "config", "--get", key)
		var exit *tools.ExitError
		if errors.As(err, &exit) && exit.Code == 1 {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("read %s: %w", key, err)
		}
		return strings.TrimSpace(string(res.Stdout)), nil
	}
	name, err := get("user.name")
	if err != nil {
		return Author{}, err
	}
	email, err := get("user.email")
	return Author{Name: name, Email: email}, err
}

// CommitOnly commits exactly the working-tree state of paths with message,
// leaving anything else the user staged staged and out of the commit
// (SPEC §17.3). Untracked files under paths are added first.
func (r *Repo) CommitOnly(ctx context.Context, message string, paths ...string) error {
	if len(paths) == 0 {
		return errors.New("commit: no paths given")
	}
	if _, err := r.run(ctx, append([]string{"add", "--"}, paths...)...); err != nil {
		return err
	}
	_, err := r.run(ctx, append([]string{"commit", "--only", "-m", message, "--"}, paths...)...)
	return err
}

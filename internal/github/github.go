// Package github lists and looks up GitHub repositories through the gh CLI
// (SPEC §6). Open App Localizer stores no GitHub token: every call goes
// through gh, which holds the user's login.
package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/tools"
)

// ErrInvalidRef reports input that is not a GitHub repository link or
// owner/name.
var ErrInvalidRef = errors.New("not a GitHub repository")

// ErrNotFound reports a repository that does not exist or that the logged-in
// account cannot see.
var ErrNotFound = errors.New("repository not found, or this account has no access to it")

// Ref names a repository.
type Ref struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

// String is owner/name.
func (r Ref) String() string { return r.Owner + "/" + r.Name }

// hostPrefix matches the optional scheme and host in front of owner/name.
var hostPrefix = regexp.MustCompile(`(?i)^(?:https?://)?(?:www\.)?github\.com/`)

// ParseRef reads a repository from what a user pastes (SPEC §6.1):
// https://github.com/owner/repo, github.com/owner/repo or owner/repo, with an
// optional .git suffix or trailing slash. A browser link to a page inside the
// repository (…/tree/main/src) names the repository too. Other hosts are
// refused: only github.com is supported (SPEC §3.1).
func ParseRef(input string) (Ref, error) {
	s := strings.TrimSpace(input)
	if strings.HasPrefix(strings.ToLower(s), "git@github.com:") {
		s = s[len("git@github.com:"):]
	} else if strings.Contains(s, "://") || strings.HasPrefix(strings.ToLower(s), "github.com/") || strings.HasPrefix(strings.ToLower(s), "www.github.com/") {
		rest := hostPrefix.ReplaceAllString(s, "")
		if rest == s {
			return Ref{}, fmt.Errorf("%w: %q (only github.com is supported)", ErrInvalidRef, input)
		}
		s = rest
	}
	s, _, _ = strings.Cut(s, "?")
	s, _, _ = strings.Cut(s, "#")
	parts := strings.Split(strings.Trim(s, "/"), "/")
	if len(parts) < 2 {
		return Ref{}, fmt.Errorf("%w: %q", ErrInvalidRef, input)
	}
	r := Ref{Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git")}
	if err := config.ValidateRepoName(r.Owner, r.Name); err != nil {
		return Ref{}, fmt.Errorf("%w: %q", ErrInvalidRef, input)
	}
	return r, nil
}

// Repo is a repository as the lists show it.
type Repo struct {
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	FullName      string `json:"fullName"`
	Description   string `json:"description"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"defaultBranch"`
	// PushedAt is when the repository was last pushed to (RFC 3339).
	PushedAt string `json:"pushedAt"`
}

// OrgRepos is one organisation's repositories.
type OrgRepos struct {
	Org   string `json:"org"`
	Repos []Repo `json:"repos"`
}

// RepoList is the "Add a repository" lists, in three sections (SPEC §6.1).
type RepoList struct {
	Login         string     `json:"login"`
	Own           []Repo     `json:"own"`
	Collaborator  []Repo     `json:"collaborator"`
	Organizations []OrgRepos `json:"organizations"`
}

// apiRepo is the part of GitHub's repository object OAL reads.
type apiRepo struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	Private       bool   `json:"private"`
	DefaultBranch string `json:"default_branch"`
	PushedAt      string `json:"pushed_at"`
	Owner         struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"owner"`
}

func (a apiRepo) repo() Repo {
	return Repo{
		Owner: a.Owner.Login, Name: a.Name, FullName: a.FullName, Description: a.Description,
		Private: a.Private, DefaultBranch: a.DefaultBranch, PushedAt: a.PushedAt,
	}
}

// API is the gh call this package needs; *tools.GH is one.
type API interface {
	API(ctx context.Context, args ...string) ([]byte, error)
}

// Client looks repositories up through gh.
type Client struct {
	gh API
}

// NewClient returns a Client that calls gh through api.
func NewClient(api API) *Client { return &Client{gh: api} }

// reposPath is every repository the user can reach, in one paginated listing
// (SPEC §6.1).
const reposPath = "/user/repos?affiliation=owner,collaborator,organization_member&per_page=100"

// ListRepos lists the repositories the logged-in account can reach, split
// into Own, Collaborator and Organizations.
func (c *Client) ListRepos(ctx context.Context) (RepoList, error) {
	userJSON, err := c.gh.API(ctx, "/user")
	if err != nil {
		return RepoList{}, fmt.Errorf("look up the logged-in GitHub account: %w", err)
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(userJSON, &user); err != nil {
		return RepoList{}, fmt.Errorf("read the logged-in GitHub account: %w", err)
	}
	// --slurp wraps every page in one outer array: [[page 1], [page 2], …].
	out, err := c.gh.API(ctx, "--paginate", "--slurp", reposPath)
	if err != nil {
		return RepoList{}, fmt.Errorf("list repositories: %w", err)
	}
	var pages [][]apiRepo
	if err := json.Unmarshal(out, &pages); err != nil {
		return RepoList{}, fmt.Errorf("read the repository list: %w", err)
	}
	return classify(user.Login, slices.Concat(pages...)), nil
}

// classify splits repos into the three sections. A repository owned by an
// organisation is listed under it even when the user is also a direct
// collaborator; everything owned by another user is Collaborator.
func classify(login string, repos []apiRepo) RepoList {
	l := RepoList{Login: login, Own: []Repo{}, Collaborator: []Repo{}, Organizations: []OrgRepos{}}
	orgs := map[string][]Repo{}
	seen := map[string]bool{}
	for _, a := range repos {
		key := strings.ToLower(a.FullName)
		if seen[key] {
			continue
		}
		seen[key] = true
		r := a.repo()
		switch {
		case strings.EqualFold(a.Owner.Login, login):
			l.Own = append(l.Own, r)
		case a.Owner.Type == "Organization":
			orgs[a.Owner.Login] = append(orgs[a.Owner.Login], r)
		default:
			l.Collaborator = append(l.Collaborator, r)
		}
	}
	byName := func(a, b Repo) int { return cmp.Compare(strings.ToLower(a.FullName), strings.ToLower(b.FullName)) }
	slices.SortFunc(l.Own, byName)
	slices.SortFunc(l.Collaborator, byName)
	for org, rs := range orgs {
		slices.SortFunc(rs, byName)
		l.Organizations = append(l.Organizations, OrgRepos{Org: org, Repos: rs})
	}
	slices.SortFunc(l.Organizations, func(a, b OrgRepos) int {
		return cmp.Compare(strings.ToLower(a.Org), strings.ToLower(b.Org))
	})
	return l
}

// Lookup returns the repository ref names, with its name spelled as GitHub
// spells it. It is how adding by link checks the repository exists and the
// account can reach it.
func (c *Client) Lookup(ctx context.Context, ref Ref) (Repo, error) {
	out, err := c.gh.API(ctx, "/repos/"+ref.String())
	if errors.Is(err, tools.ErrHTTPNotFound) {
		return Repo{}, fmt.Errorf("%w: %s", ErrNotFound, ref)
	}
	if err != nil {
		return Repo{}, fmt.Errorf("look up %s: %w", ref, err)
	}
	var a apiRepo
	if err := json.Unmarshal(out, &a); err != nil {
		return Repo{}, fmt.Errorf("read %s: %w", ref, err)
	}
	return a.repo(), nil
}

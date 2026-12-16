package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Mark7888/open-app-localizer/internal/tools"
)

func TestParseRef(t *testing.T) {
	t.Parallel()
	want := Ref{Owner: "Mark7888", Name: "open-app-localizer"}
	for _, in := range []string{
		"https://github.com/Mark7888/open-app-localizer",
		"https://github.com/Mark7888/open-app-localizer.git",
		"https://github.com/Mark7888/open-app-localizer/",
		"http://www.github.com/Mark7888/open-app-localizer",
		"github.com/Mark7888/open-app-localizer",
		"Mark7888/open-app-localizer",
		"  Mark7888/open-app-localizer.git  ",
		"https://github.com/Mark7888/open-app-localizer/tree/master/docs",
		"https://github.com/Mark7888/open-app-localizer?tab=readme",
		"git@github.com:Mark7888/open-app-localizer.git",
	} {
		got, err := ParseRef(in)
		if err != nil || got != want {
			t.Errorf("ParseRef(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{
		"", "open-app-localizer", "https://gitlab.com/o/r", "https://github.com/o",
		"o/..", "../r", "https://example.com/github.com/o/r", "o r/x",
	} {
		if _, err := ParseRef(in); !errors.Is(err, ErrInvalidRef) {
			t.Errorf("ParseRef(%q): err = %v, want ErrInvalidRef", in, err)
		}
	}
}

// fakeAPI answers gh api calls from a table keyed by the joined arguments.
type fakeAPI map[string]string

func (f fakeAPI) API(_ context.Context, args ...string) ([]byte, error) {
	key := strings.Join(args, " ")
	out, ok := f[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", tools.ErrHTTPNotFound, key)
	}
	return []byte(out), nil
}

func repoJSON(owner, ownerType, name string) string {
	return fmt.Sprintf(`{"name":%q,"full_name":"%s/%s","owner":{"login":%q,"type":%q},"default_branch":"main"}`,
		name, owner, name, owner, ownerType)
}

func TestListRepos(t *testing.T) {
	t.Parallel()
	page1 := "[" + strings.Join([]string{
		repoJSON("me", "User", "zeta"),
		repoJSON("me", "User", "Alpha"),
		repoJSON("friend", "User", "shared"),
		repoJSON("acme", "Organization", "web"),
	}, ",") + "]"
	page2 := "[" + strings.Join([]string{
		repoJSON("acme", "Organization", "api"),
		repoJSON("beta-org", "Organization", "site"),
		repoJSON("me", "User", "zeta"), // listed twice across pages
	}, ",") + "]"
	c := NewClient(fakeAPI{
		"/user":                           `{"login":"me"}`,
		"--paginate --slurp " + reposPath: "[" + page1 + "," + page2 + "]",
	})
	l, err := c.ListRepos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := func(rs []Repo) string {
		var s []string
		for _, r := range rs {
			s = append(s, r.FullName)
		}
		return strings.Join(s, ",")
	}
	if got, want := names(l.Own), "me/Alpha,me/zeta"; got != want {
		t.Errorf("Own = %s, want %s", got, want)
	}
	if got, want := names(l.Collaborator), "friend/shared"; got != want {
		t.Errorf("Collaborator = %s, want %s", got, want)
	}
	if len(l.Organizations) != 2 || l.Organizations[0].Org != "acme" || names(l.Organizations[0].Repos) != "acme/api,acme/web" {
		t.Errorf("Organizations = %+v", l.Organizations)
	}
}

func TestLookup(t *testing.T) {
	t.Parallel()
	c := NewClient(fakeAPI{"/repos/mark7888/APP": repoJSON("Mark7888", "User", "app")})
	r, err := c.Lookup(context.Background(), Ref{Owner: "mark7888", Name: "APP"})
	if err != nil || r.Owner != "Mark7888" || r.Name != "app" {
		t.Errorf("Lookup = %+v, %v; want GitHub's spelling Mark7888/app", r, err)
	}
	if _, err := c.Lookup(context.Background(), Ref{Owner: "o", Name: "missing"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
}

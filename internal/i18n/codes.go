package i18n

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// ErrInvalidCode is a file or folder name that is not a language code OAL
// accepts.
var ErrInvalidCode = errors.New("not a language code")

// ParseCode checks that s is a BCP 47 language tag as OAL accepts them in
// file and folder names (SPEC §9.2): hyphen-separated (underscores are
// rejected), with a primary language subtag of two letters, or of three
// letters that name a known language. The last rule keeps names like
// "app.json" or "res" from passing as obscure ISO 639-3 languages. The tag
// is parsed as written, without replacing deprecated codes.
func ParseCode(s string) (language.Tag, error) {
	if s == "" || strings.Contains(s, "_") || strings.TrimSpace(s) != s {
		return language.Und, fmt.Errorf("%w: %q", ErrInvalidCode, s)
	}
	tag, err := language.Raw.Parse(s)
	if err != nil {
		return language.Und, fmt.Errorf("%w: %q", ErrInvalidCode, s)
	}
	base, conf := tag.Base()
	if conf == language.No || tag == language.Und {
		return language.Und, fmt.Errorf("%w: %q", ErrInvalidCode, s)
	}
	primary, _, _ := strings.Cut(s, "-")
	switch {
	case len(primary) == 2:
	case len(primary) == 3 && display.English.Languages().Name(base) != "":
	default:
		return language.Und, fmt.Errorf("%w: %q", ErrInvalidCode, s)
	}
	if !strings.EqualFold(tag.String(), s) {
		return language.Und, fmt.Errorf("%w: %q", ErrInvalidCode, s)
	}
	return tag, nil
}

// ValidCode reports whether ParseCode accepts s.
func ValidCode(s string) bool {
	_, err := ParseCode(s)
	return err == nil
}

// EnglishName is the language's English name in the form the file list uses
// (SPEC §9.2): "German", "Portuguese (Brazil)", "Chinese (Traditional)",
// "Serbian (Latin, Serbia)". An invalid code is returned unchanged.
func EnglishName(code string) string {
	tag, err := ParseCode(code)
	if err != nil {
		return code
	}
	base, _ := tag.Base()
	name := display.English.Languages().Name(base)
	if name == "" {
		return code
	}
	var extra []string
	if script, conf := tag.Script(); conf == language.Exact {
		if n := display.English.Scripts().Name(script); n != "" {
			extra = append(extra, strings.TrimSuffix(n, " Han"))
		}
	}
	if region, conf := tag.Region(); conf == language.Exact {
		if n := display.English.Regions().Name(region); n != "" {
			extra = append(extra, n)
		}
	}
	if len(extra) > 0 {
		name += " (" + strings.Join(extra, ", ") + ")"
	}
	return name
}

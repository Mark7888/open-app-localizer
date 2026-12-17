package i18n

import (
	"errors"
	"fmt"
	"slices"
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

// commonVariants are regional and script variants offered in the Add
// language list on top of the languages CLDR has plural rules for.
var commonVariants = []string{
	"ar-EG", "ar-SA", "de-AT", "de-CH", "en-AU", "en-CA", "en-GB", "en-IE", "en-IN", "en-NZ", "en-US",
	"es-419", "es-AR", "es-ES", "es-MX", "es-US", "fr-BE", "fr-CA", "fr-CH", "fr-FR", "it-CH", "nl-BE",
	"pt-BR", "pt-PT", "sr-Cyrl", "sr-Latn", "zh-CN", "zh-HK", "zh-Hans", "zh-Hant", "zh-TW",
}

// KnownLanguage is a language code with its English name.
type KnownLanguage struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// KnownLanguages lists the language codes offered when adding a language
// (SPEC §10.8): every language CLDR has plural rules for and common
// regional variants, sorted by English name. Any other valid code can be
// typed in.
func KnownLanguages() []KnownLanguage {
	loadPlurals()
	seen := map[string]bool{}
	var out []KnownLanguage
	for _, c := range append(slices.Clone(cardinalRules.locales), commonVariants...) {
		if seen[strings.ToLower(c)] || !ValidCode(c) {
			continue
		}
		seen[strings.ToLower(c)] = true
		name := EnglishName(c)
		if name == c {
			continue
		}
		out = append(out, KnownLanguage{Code: c, Name: name})
	}
	slices.SortFunc(out, func(a, b KnownLanguage) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Code, b.Code)
	})
	return out
}

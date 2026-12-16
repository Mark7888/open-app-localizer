package i18n

import (
	"errors"
	"testing"
)

func TestParseCode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code string
		ok   bool
	}{
		{"en", true},
		{"de", true},
		{"en-US", true},
		{"pt-BR", true},
		{"pt-br", true},
		{"zh-Hant", true},
		{"sr-Latn", true},
		{"sr-Latn-RS", true},
		{"es-419", true},
		{"fil", true},
		{"yue", true},
		{"pt_BR", false},
		{"en_US", false},
		{"", false},
		{" en", false},
		{"app", false},
		{"res", false},
		{"common", false},
		{"index", false},
		{"locales", false},
		{"package", false},
		{"x", false},
		{"en-", false},
		{"und", false},
	} {
		_, err := ParseCode(tc.code)
		if (err == nil) != tc.ok {
			t.Errorf("ParseCode(%q): err = %v, want ok %v", tc.code, err, tc.ok)
		}
		if err != nil && !errors.Is(err, ErrInvalidCode) {
			t.Errorf("ParseCode(%q): err = %v, want ErrInvalidCode", tc.code, err)
		}
		if got := ValidCode(tc.code); got != tc.ok {
			t.Errorf("ValidCode(%q) = %v, want %v", tc.code, got, tc.ok)
		}
	}
}

func TestEnglishName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ code, want string }{
		{"en", "English"},
		{"de", "German"},
		{"pt-BR", "Portuguese (Brazil)"},
		{"en-US", "English (United States)"},
		{"zh-Hant", "Chinese (Traditional)"},
		{"sr-Latn", "Serbian (Latin)"},
		{"ja", "Japanese"},
		{"pt_BR", "pt_BR"},
	} {
		if got := EnglishName(tc.code); got != tc.want {
			t.Errorf("EnglishName(%q) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

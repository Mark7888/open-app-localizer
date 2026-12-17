package ai

import (
	"fmt"
	"strings"

	"github.com/Mark7888/open-app-localizer/internal/i18n"
)

// Check runs the code checks every translation passes before review (SPEC
// §14.3): not empty, and the same placeholders as the source. For a plural
// form {{count}} is left out, as validation does. It returns "" when the
// translation passes, otherwise what is wrong, phrased as feedback for the
// translator.
func Check(it Item, translation string) string {
	if strings.TrimSpace(translation) == "" && strings.TrimSpace(it.Source) != "" {
		return "The translation is empty."
	}
	d := i18n.ComparePlaceholders(it.Source, translation)
	if it.Plural != nil {
		d = d.Without("{{count}}")
	}
	var parts []string
	if len(d.Missing) > 0 {
		parts = append(parts, "it lacks "+strings.Join(d.Missing, ", "))
	}
	if len(d.Extra) > 0 {
		parts = append(parts, "it adds "+strings.Join(d.Extra, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("The placeholders do not match the source: %s. Keep every placeholder exactly as in the source.", strings.Join(parts, "; "))
}

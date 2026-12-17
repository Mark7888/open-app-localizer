package ai

import "strings"

// DefaultMaxRounds is how many translate → review rounds a token gets when
// nothing says otherwise (SPEC §14.3).
const DefaultMaxRounds = 3

// MaxRoundsLimit is the most rounds a setting may ask for: more only burns
// money on a reviewer that will not be satisfied.
const MaxRoundsLimit = 10

// Reasoning efforts a model may be asked for (SPEC §14.2, Advanced).
const (
	EffortNone    = "none"
	EffortMinimal = "minimal"
	EffortLow     = "low"
	EffortMedium  = "medium"
	EffortHigh    = "high"
)

// Provider sorts OpenRouter's routing understands.
const (
	SortPrice      = "price"
	SortThroughput = "throughput"
	SortLatency    = "latency"
)

// Provider holds OpenRouter's provider routing preferences (SPEC §14.2).
// Empty fields leave OpenRouter's defaults.
type Provider struct {
	// Order lists provider slugs to try first ("openai", "anthropic").
	Order []string `json:"order,omitempty"`
	// AllowFallbacks false keeps requests on the providers in Order.
	AllowFallbacks *bool `json:"allowFallbacks,omitempty"`
	// Sort is price, throughput or latency.
	Sort string `json:"sort,omitempty"`
	// DenyDataCollection keeps requests off providers that store or train
	// on prompts.
	DenyDataCollection bool `json:"denyDataCollection,omitempty"`
}

// Advanced are a role's optional request settings (SPEC §14.2). Nil and
// empty fields leave the model's defaults.
type Advanced struct {
	Temperature *float64 `json:"temperature,omitempty"`
	// MaxTokens caps the output of one request.
	MaxTokens *int `json:"maxTokens,omitempty"`
	// ReasoningEffort is sent only to models that support reasoning.
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	Provider        Provider `json:"provider"`
}

// Normalize drops values OpenRouter would reject.
func (a Advanced) Normalize() Advanced {
	if a.Temperature != nil && (*a.Temperature < 0 || *a.Temperature > 2) {
		a.Temperature = nil
	}
	if a.MaxTokens != nil && *a.MaxTokens <= 0 {
		a.MaxTokens = nil
	}
	switch a.ReasoningEffort {
	case EffortNone, EffortMinimal, EffortLow, EffortMedium, EffortHigh:
	default:
		a.ReasoningEffort = ""
	}
	switch a.Provider.Sort {
	case SortPrice, SortThroughput, SortLatency:
	default:
		a.Provider.Sort = ""
	}
	order := a.Provider.Order[:0:0]
	for _, p := range a.Provider.Order {
		if p = strings.TrimSpace(p); p != "" {
			order = append(order, p)
		}
	}
	a.Provider.Order = order
	return a
}

// Role is the model a role uses and its Advanced settings.
type Role struct {
	Model    string   `json:"model"`
	Advanced Advanced `json:"advanced"`
}

// Config is the AI setup a run uses: the global defaults with the
// repository's overrides applied (SPEC §14.2).
type Config struct {
	Translator Role `json:"translator"`
	Reviewer   Role `json:"reviewer"`
	MaxRounds  int  `json:"maxRounds"`
}

// Normalize fills in defaults and drops invalid values.
func (c Config) Normalize() Config {
	c.Translator.Model = strings.TrimSpace(c.Translator.Model)
	c.Reviewer.Model = strings.TrimSpace(c.Reviewer.Model)
	c.Translator.Advanced = c.Translator.Advanced.Normalize()
	c.Reviewer.Advanced = c.Reviewer.Advanced.Normalize()
	c.MaxRounds = clampRounds(c.MaxRounds)
	return c
}

func clampRounds(n int) int {
	switch {
	case n <= 0:
		return DefaultMaxRounds
	case n > MaxRoundsLimit:
		return MaxRoundsLimit
	}
	return n
}

// Override is the repo-wide "ai" block of .openapplocalizer.json (SPEC
// §8.2). Every field is optional: an empty model, a nil Advanced or a zero
// MaxRounds keeps the global setting.
type Override struct {
	TranslatorModel    string    `json:"translatorModel,omitempty"`
	ReviewerModel      string    `json:"reviewerModel,omitempty"`
	TranslatorAdvanced *Advanced `json:"translatorAdvanced,omitempty"`
	ReviewerAdvanced   *Advanced `json:"reviewerAdvanced,omitempty"`
	MaxRounds          int       `json:"maxRounds,omitempty"`
}

// Empty reports whether o overrides nothing.
func (o Override) Empty() bool {
	return o.TranslatorModel == "" && o.ReviewerModel == "" && o.TranslatorAdvanced == nil &&
		o.ReviewerAdvanced == nil && o.MaxRounds == 0
}

// Normalize trims the models and drops invalid values.
func (o Override) Normalize() Override {
	o.TranslatorModel = strings.TrimSpace(o.TranslatorModel)
	o.ReviewerModel = strings.TrimSpace(o.ReviewerModel)
	if o.TranslatorAdvanced != nil {
		a := o.TranslatorAdvanced.Normalize()
		o.TranslatorAdvanced = &a
	}
	if o.ReviewerAdvanced != nil {
		a := o.ReviewerAdvanced.Normalize()
		o.ReviewerAdvanced = &a
	}
	if o.MaxRounds < 0 {
		o.MaxRounds = 0
	}
	if o.MaxRounds > MaxRoundsLimit {
		o.MaxRounds = MaxRoundsLimit
	}
	return o
}

// Apply returns global with o's overrides in place (SPEC §14.2).
func (o Override) Apply(global Config) Config {
	c := global
	if o.TranslatorModel != "" {
		c.Translator.Model = o.TranslatorModel
	}
	if o.ReviewerModel != "" {
		c.Reviewer.Model = o.ReviewerModel
	}
	if o.TranslatorAdvanced != nil {
		c.Translator.Advanced = *o.TranslatorAdvanced
	}
	if o.ReviewerAdvanced != nil {
		c.Reviewer.Advanced = *o.ReviewerAdvanced
	}
	if o.MaxRounds > 0 {
		c.MaxRounds = o.MaxRounds
	}
	return c.Normalize()
}

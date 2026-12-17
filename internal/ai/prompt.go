package ai

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ChunkSize is how many keys go into one request (SPEC §14.7).
const ChunkSize = 50

// Sibling is a neighbouring key and its primary value, for meaning (SPEC
// §14.6).
type Sibling struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Plural describes a plural form to produce (SPEC §14.6).
type Plural struct {
	// Form is the form to produce: zero, one, two, few, many or other.
	Form    string `json:"form"`
	Ordinal bool   `json:"ordinal,omitempty"`
	// Examples are numbers that select Form in the target language.
	Examples []string `json:"examples,omitempty"`
	// SourceForms are every form of the primary value, by form.
	SourceForms map[string]string `json:"sourceForms"`
}

// Item is one token to translate or review, with its context.
type Item struct {
	Ref Ref `json:"-"`
	// Key is the token's key for the models: "namespace:path.to.key".
	Key string `json:"key"`
	// Source is the primary value it translates.
	Source string `json:"source"`
	// PreviousSource and PreviousTranslation are the approved values of a
	// changed token, so existing wording is kept where possible.
	PreviousSource      *string `json:"previousSource,omitempty"`
	PreviousTranslation *string `json:"previousTranslation,omitempty"`
	// Current is the value under review, or the attempt Fix improves.
	Current  *string   `json:"current,omitempty"`
	Siblings []Sibling `json:"siblings,omitempty"`
	Plural   *Plural   `json:"plural,omitempty"`
	// Feedback is the reviewer's verdict on Current, for Fix.
	Feedback *Verdict `json:"-"`
}

// GlossaryEntry is a term with a fixed translation per language, or one
// that is never translated (SPEC §14.6).
type GlossaryEntry struct {
	Term string `json:"term"`
	// NeverTranslate keeps the term as it is in every language.
	NeverTranslate bool `json:"neverTranslate"`
	// Translations are fixed translations by language code.
	Translations map[string]string `json:"translations"`
	Note         string            `json:"note,omitempty"`
}

// Language is a language's code and English name.
type Language struct {
	Code string
	Name string
}

// Batch is the items of one language.
type Batch struct {
	Lang  Language
	Items []Item
}

// Job is one run: its kind, its batches in order, and the shared context.
type Job struct {
	Kind    Kind
	Config  Config
	Source  Language
	Batches []Batch
	// Context is the project context: what the app is, audience, tone,
	// style rules per language.
	Context  string
	Glossary []GlossaryEntry
}

// Tokens counts the job's items.
func (j Job) Tokens() int {
	n := 0
	for _, b := range j.Batches {
		n += len(b.Items)
	}
	return n
}

// chunks splits items into requests of at most ChunkSize.
func chunks(items []Item) [][]Item {
	var out [][]Item
	for len(items) > ChunkSize {
		out = append(out, items[:ChunkSize])
		items = items[ChunkSize:]
	}
	if len(items) > 0 {
		out = append(out, items)
	}
	return out
}

// itemID is the key an item has in a request and its schema. Short IDs
// keep the schema valid whatever characters the real keys contain.
func itemID(i int) string { return "t" + strconv.Itoa(i+1) }

const translateSystem = `You are a professional software localizer. You translate the user interface strings of an app from %[1]s (%[2]s) into %[3]s (%[4]s).

Rules:
- Translate the meaning naturally for an app's interface, in the tone the project context describes. Keep translations about as long as the source where you can.
- Keep every placeholder exactly as it is, character for character, and do not translate inside it: interpolations like {{name}} or {{count, number}}, nested keys like $t(common:key), and tags like <1>, </1>, <strong>, <br/>. You may move them where the target grammar needs them.
- Keep leading and trailing spaces, line breaks and punctuation style.
- Follow the glossary: terms marked "never translate" stay as they are; terms with a fixed translation use it.
- "key" and "siblings" show where the string is used; use them for meaning.
- When "previousSource" and "previousTranslation" are given, the source changed: keep the previous wording where it still fits and change only what the new source needs.
- For a plural form, produce the %[3]s form named in "plural.form", which is used for the numbers in "plural.examples"; "plural.sourceForms" are the source's forms.
- When "attempt" and "review" are given, your earlier translation was rejected: fix what the review says.
- Return a JSON object mapping every item's id to its translation, and nothing else.`

const reviewSystem = `You are a meticulous reviewer of software translations from %[1]s (%[2]s) into %[3]s (%[4]s).

For each item, judge whether "translation" is a correct, natural and fluent %[3]s translation of "source" for an app's interface, consistent with the project context and glossary, and keeps every placeholder ({{name}}, $t(key), tags like <1></1> or <br/>) exactly.

- verdict: "pass" if it is good to ship, otherwise "fail".
- severity: "major" for wrong meaning, wrong language, broken or missing placeholders, grammar errors, glossary violations or text that would confuse users; "minor" for small style preferences where the translation is still acceptable. Use "minor" for a pass.
- reason: one or two short sentences in English explaining the verdict.
- suggestedFix: the full corrected translation for a fail, or "" for a pass.

Return a JSON object mapping every item's id to its verdict, and nothing else.`

// promptItem is an item as the models see it.
type promptItem struct {
	ID string `json:"id"`
	Item
	Translation string   `json:"translation,omitempty"`
	Attempt     string   `json:"attempt,omitempty"`
	Review      *Verdict `json:"review,omitempty"`
}

type promptBody struct {
	ProjectContext string         `json:"projectContext,omitempty"`
	Glossary       []glossaryTerm `json:"glossary,omitempty"`
	Items          []promptItem   `json:"items"`
}

type glossaryTerm struct {
	Term           string `json:"term"`
	NeverTranslate bool   `json:"neverTranslate,omitempty"`
	Translation    string `json:"translation,omitempty"`
	Note           string `json:"note,omitempty"`
}

// glossaryFor keeps the entries that matter for lang and appear in the
// items' source text, so a long glossary does not ride along with every
// request.
func glossaryFor(entries []GlossaryEntry, lang string, items []Item) []glossaryTerm {
	var text strings.Builder
	for _, it := range items {
		text.WriteString(strings.ToLower(it.Source))
		text.WriteByte('\n')
		if it.Plural != nil {
			for _, v := range it.Plural.SourceForms {
				text.WriteString(strings.ToLower(v))
				text.WriteByte('\n')
			}
		}
	}
	src := text.String()
	var out []glossaryTerm
	for _, e := range entries {
		term := strings.TrimSpace(e.Term)
		if term == "" || !strings.Contains(src, strings.ToLower(term)) {
			continue
		}
		t := glossaryTerm{Term: term, NeverTranslate: e.NeverTranslate, Note: e.Note}
		if !e.NeverTranslate {
			t.Translation = e.Translations[lang]
			if t.Translation == "" && t.Note == "" {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

// pending is an item in the loop: its latest attempt and verdict.
type pending struct {
	item    Item
	attempt string
	verdict *Verdict
}

func marshal(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		// Only strings, bools, maps and slices of them are marshalled
		// here, which cannot fail.
		return "{}"
	}
	return string(b)
}

// translateRequest builds the translator's request for ps.
func translateRequest(j Job, lang Language, ps []*pending) (Request, []string) {
	items := make([]Item, len(ps))
	body := promptBody{ProjectContext: strings.TrimSpace(j.Context)}
	ids := make([]string, len(ps))
	for i, p := range ps {
		items[i] = p.item
		ids[i] = itemID(i)
		pi := promptItem{ID: ids[i], Item: p.item}
		if p.verdict != nil {
			pi.Attempt, pi.Review = p.attempt, p.verdict
		}
		body.Items = append(body.Items, pi)
	}
	body.Glossary = glossaryFor(j.Glossary, lang.Code, items)
	return Request{
		Model: j.Config.Translator.Model, Advanced: j.Config.Translator.Advanced,
		System: fmt.Sprintf(translateSystem, j.Source.Name, j.Source.Code, lang.Name, lang.Code),
		User:   marshal(body),
		Schema: Schema{Name: "translations", Body: stringsSchema(ids)},
	}, ids
}

// reviewRequest builds the reviewer's request for ps, each with its
// attempt as the translation.
func reviewRequest(j Job, lang Language, ps []*pending) (Request, []string) {
	items := make([]Item, len(ps))
	body := promptBody{ProjectContext: strings.TrimSpace(j.Context)}
	ids := make([]string, len(ps))
	for i, p := range ps {
		items[i] = p.item
		ids[i] = itemID(i)
		it := p.item
		it.Current = nil
		body.Items = append(body.Items, promptItem{ID: ids[i], Item: it, Translation: p.attempt})
	}
	body.Glossary = glossaryFor(j.Glossary, lang.Code, items)
	return Request{
		Model: j.Config.Reviewer.Model, Advanced: j.Config.Reviewer.Advanced,
		System: fmt.Sprintf(reviewSystem, j.Source.Name, j.Source.Code, lang.Name, lang.Code),
		User:   marshal(body),
		Schema: Schema{Name: "verdicts", Body: verdictsSchema(ids)},
	}, ids
}

// itemInput is what an item contributed to a request, for its history.
func itemInput(p *pending, review bool) string {
	pi := promptItem{Item: p.item}
	switch {
	case review:
		pi.Current, pi.Translation = nil, p.attempt
	case p.verdict != nil:
		pi.Attempt, pi.Review = p.attempt, p.verdict
	}
	return marshal(pi)
}

func object(props map[string]any, ids []string) map[string]any {
	return map[string]any{
		"type": "object", "properties": props, "required": slices.Clone(ids), "additionalProperties": false,
	}
}

// stringsSchema is { id → translation } (SPEC §14.7).
func stringsSchema(ids []string) map[string]any {
	props := map[string]any{}
	for _, id := range ids {
		props[id] = map[string]any{"type": "string"}
	}
	return object(props, ids)
}

// verdictsSchema is { id → verdict } (SPEC §14.7).
func verdictsSchema(ids []string) map[string]any {
	verdict := object(map[string]any{
		"verdict":      map[string]any{"type": "string", "enum": []string{"pass", "fail"}},
		"severity":     map[string]any{"type": "string", "enum": []string{Minor, Major}},
		"reason":       map[string]any{"type": "string"},
		"suggestedFix": map[string]any{"type": "string"},
	}, []string{"verdict", "severity", "reason", "suggestedFix"})
	props := map[string]any{}
	for _, id := range ids {
		props[id] = verdict
	}
	return object(props, ids)
}

// decode parses a response's JSON object, tolerating a Markdown code fence
// some models put around it.
func decode(content string) (map[string]json.RawMessage, error) {
	s := strings.TrimSpace(content)
	if rest, ok := strings.CutPrefix(s, "```"); ok {
		s = strings.TrimPrefix(rest, "json")
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, fmt.Errorf("%w: not a JSON object: %v", ErrInvalidResponse, err) //nolint:errorlint // One %w is enough.
	}
	return m, nil
}

// parseTranslations reads { id → translation }. Missing or malformed
// entries are listed in missing.
func parseTranslations(content string, ids []string) (map[string]string, []string, error) {
	m, err := decode(content)
	if err != nil {
		return nil, ids, err
	}
	out := map[string]string{}
	var missing []string
	for _, id := range ids {
		var s string
		if raw, ok := m[id]; ok && json.Unmarshal(raw, &s) == nil {
			out[id] = s
			continue
		}
		missing = append(missing, id)
	}
	return out, missing, nil
}

// parseVerdicts reads { id → verdict }.
func parseVerdicts(content string, ids []string) (map[string]Verdict, []string, error) {
	m, err := decode(content)
	if err != nil {
		return nil, ids, err
	}
	out := map[string]Verdict{}
	var missing []string
	for _, id := range ids {
		var v struct {
			Verdict      string `json:"verdict"`
			Severity     string `json:"severity"`
			Reason       string `json:"reason"`
			SuggestedFix string `json:"suggestedFix"`
		}
		raw, ok := m[id]
		if !ok || json.Unmarshal(raw, &v) != nil || (v.Verdict != "pass" && v.Verdict != "fail") {
			missing = append(missing, id)
			continue
		}
		sev := v.Severity
		if sev != Minor && sev != Major {
			sev = Major
		}
		if v.Verdict == "pass" {
			sev = Minor
		}
		out[id] = Verdict{Pass: v.Verdict == "pass", Severity: sev, Reason: strings.TrimSpace(v.Reason), SuggestedFix: v.SuggestedFix}
	}
	return out, missing, nil
}

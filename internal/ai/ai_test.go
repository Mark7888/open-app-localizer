package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeClient answers requests with fn and records them.
type fakeClient struct {
	mu   sync.Mutex
	fn   func(n int, req Request, items []promptItem) (Response, error)
	reqs []Request
}

func (f *fakeClient) Complete(_ context.Context, req Request) (Response, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	n := len(f.reqs)
	f.mu.Unlock()
	var body promptBody
	if err := json.Unmarshal([]byte(req.User), &body); err != nil {
		return Response{}, fmt.Errorf("the prompt is not JSON: %w", err)
	}
	return f.fn(n, req, body.Items)
}

func (f *fakeClient) Models(context.Context) ([]Model, error) { return nil, nil }
func (f *fakeClient) CheckKey(context.Context) error          { return nil }

func (f *fakeClient) count(schema string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.reqs {
		if r.Schema.Name == schema {
			n++
		}
	}
	return n
}

func respond(v any) Response {
	b, _ := json.Marshal(v)
	return Response{Content: string(b), Usage: Usage{PromptTokens: 100, CompletionTokens: 10, Cost: 0.01, CostKnown: true}}
}

// translator answers "T(source)" for every item; reviewer answers with
// verdict(item, translation).
func scripted(translate func(it promptItem) string, verdict func(it promptItem) map[string]string) func(int, Request, []promptItem) (Response, error) {
	return func(_ int, req Request, items []promptItem) (Response, error) {
		out := map[string]any{}
		for _, it := range items {
			if req.Schema.Name == "translations" {
				out[it.ID] = translate(it)
			} else {
				out[it.ID] = verdict(it)
			}
		}
		return respond(out), nil
	}
}

func pass(promptItem) map[string]string {
	return map[string]string{"verdict": "pass", "severity": "minor", "reason": "Fine.", "suggestedFix": ""}
}

func items(lang string, n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{Ref: Ref{Lang: lang, NS: "common", Path: fmt.Sprintf("k%d", i)}, Key: fmt.Sprintf("common:k%d", i), Source: fmt.Sprintf("Hello {{name}} %d", i)}
	}
	return out
}

func job(kind Kind, batches ...Batch) Job {
	return Job{
		Kind:    kind,
		Config:  Config{Translator: Role{Model: "t/model"}, Reviewer: Role{Model: "r/model"}, MaxRounds: 3},
		Source:  Language{Code: "en", Name: "English"},
		Batches: batches,
	}
}

type recorder struct {
	mu     sync.Mutex
	writes []string
	res    map[Ref]Result
}

func (r *recorder) hooks() Hooks {
	r.res = map[Ref]Result{}
	return Hooks{Write: func(_ context.Context, lang string, results []Result) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.writes = append(r.writes, fmt.Sprintf("%s:%d", lang, len(results)))
		for _, x := range results {
			r.res[x.Ref] = x
		}
		return nil
	}}
}

func noSleep(context.Context, time.Duration) error { return nil }

func TestRunPassesFirstRound(t *testing.T) {
	t.Parallel()
	f := &fakeClient{fn: scripted(func(it promptItem) string { return "Hallo {{name}}" }, pass)}
	r := &Runner{Client: f, Sleep: noSleep}
	rec := &recorder{}
	p, err := r.Run(context.Background(), job(Translate, Batch{Lang: Language{Code: "de", Name: "German"}, Items: items("de", 120)}), rec.hooks())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := strings.Join(rec.writes, ","), "de:50,de:50,de:20"; got != want {
		t.Errorf("writes = %v, want %v", got, want)
	}
	if p.Passed != 120 || p.Done != 120 {
		t.Errorf("progress = %+v, want 120 passed", p)
	}
	if got := f.count("translations") + f.count("verdicts"); got != 6 {
		t.Errorf("requests = %d, want 6", got)
	}
	res := rec.res[Ref{Lang: "de", NS: "common", Path: "k3"}]
	if res.Value == nil || *res.Value != "Hallo {{name}}" || res.History.Status != Passed || len(res.History.Calls) != 2 {
		t.Errorf("result = %+v", res)
	}
	if math.Abs(p.Cost-0.06) > 1e-9 {
		t.Errorf("cost = %v, want 0.06", p.Cost)
	}
}

func TestRunRounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		translate func(n int) string
		verdicts  []string // per round: pass, minor, major
		want      Status
		wantValue string
		wantCalls int
	}{
		{"major then pass", func(n int) string { return fmt.Sprintf("v%d {{name}}", n) }, []string{"major", "pass"}, Passed, "v2 {{name}}", 4},
		{"minor ends the loop", func(int) string { return "v {{name}}" }, []string{"minor"}, MinorIssues, "v {{name}}", 2},
		{"rejected after every round", func(n int) string { return fmt.Sprintf("v%d {{name}}", n) }, []string{"major", "major", "major"}, Rejected, "v3 {{name}}", 6},
		{"a failed check is a round", func(n int) string {
			if n == 1 {
				return "no placeholder"
			}
			return "v {{name}}"
		}, []string{"pass"}, Passed, "v {{name}}", 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tr, rv := 0, 0
			f := &fakeClient{fn: func(_ int, req Request, its []promptItem) (Response, error) {
				out := map[string]any{}
				if req.Schema.Name == "translations" {
					tr++
					for _, it := range its {
						if tr > 1 && it.Review == nil {
							return Response{}, errors.New("a later round lacks the review")
						}
						out[it.ID] = tt.translate(tr)
					}
					return respond(out), nil
				}
				v := tt.verdicts[rv]
				rv++
				for _, it := range its {
					switch v {
					case "pass":
						out[it.ID] = pass(it)
					default:
						out[it.ID] = map[string]string{"verdict": "fail", "severity": v, "reason": "Bad.", "suggestedFix": "x"}
					}
				}
				return respond(out), nil
			}}
			rec := &recorder{}
			_, err := (&Runner{Client: f, Sleep: noSleep}).Run(context.Background(), job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 1)}), rec.hooks())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			res := rec.res[Ref{Lang: "de", NS: "common", Path: "k0"}]
			if res.History.Status != tt.want || res.Value == nil || *res.Value != tt.wantValue || len(res.History.Calls) != tt.wantCalls {
				t.Errorf("result = %v %v %d calls, want %v %v %d", res.History.Status, res.Value, len(res.History.Calls), tt.want, tt.wantValue, tt.wantCalls)
			}
		})
	}
}

func TestRunRetries(t *testing.T) {
	t.Parallel()
	var waits []time.Duration
	var mu sync.Mutex
	sleepRec := func(_ context.Context, d time.Duration) error {
		mu.Lock()
		waits = append(waits, d)
		mu.Unlock()
		return nil
	}
	t.Run("missing keys are retried", func(t *testing.T) {
		t.Parallel()
		f := &fakeClient{}
		f.fn = func(n int, req Request, its []promptItem) (Response, error) {
			if n == 1 {
				return respond(map[string]string{its[0].ID: "Hallo {{name}}"}), nil
			}
			if n == 2 {
				return Response{Content: "not json"}, nil
			}
			return scripted(func(promptItem) string { return "Hallo {{name}}" }, pass)(n, req, its)
		}
		rec := &recorder{}
		p, err := (&Runner{Client: f, Sleep: sleepRec}).Run(context.Background(), job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 2)}), rec.hooks())
		if err != nil || p.Passed != 2 {
			t.Fatalf("Run = %+v, %v; want 2 passed", p, err)
		}
	})
	t.Run("still failing marks the tokens failed", func(t *testing.T) {
		t.Parallel()
		f := &fakeClient{fn: func(int, Request, []promptItem) (Response, error) {
			return Response{}, errors.New("HTTP 503")
		}}
		var w []time.Duration
		rec := &recorder{}
		p, err := (&Runner{Client: f, Sleep: func(_ context.Context, d time.Duration) error { w = append(w, d); return nil }}).Run(
			context.Background(), job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 2)}), rec.hooks())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if p.Failed != 2 || f.count("translations") != 4 {
			t.Errorf("failed = %d, requests = %d; want 2 and 4", p.Failed, f.count("translations"))
		}
		if fmt.Sprint(w) != fmt.Sprint(Backoff) {
			t.Errorf("waits = %v, want %v", w, Backoff)
		}
		res := rec.res[Ref{Lang: "de", NS: "common", Path: "k1"}]
		if res.Value != nil || !strings.Contains(res.History.Error, "503") {
			t.Errorf("result = %+v", res)
		}
	})
	t.Run("a model error stops the run", func(t *testing.T) {
		t.Parallel()
		f := &fakeClient{fn: func(int, Request, []promptItem) (Response, error) {
			return Response{}, &ModelError{Model: "t/model", Status: 404, Reason: "not found"}
		}}
		rec := &recorder{}
		_, err := (&Runner{Client: f, Sleep: noSleep}).Run(context.Background(), job(Translate,
			Batch{Lang: Language{Code: "de"}, Items: items("de", 2)}, Batch{Lang: Language{Code: "fr"}, Items: items("fr", 2)}), rec.hooks())
		var me *ModelError
		if !errors.As(err, &me) || me.Model != "t/model" {
			t.Fatalf("err = %v, want the model error", err)
		}
		if f.count("translations") != 1 || len(rec.writes) != 0 {
			t.Errorf("requests = %d, writes = %v; want 1 and none", f.count("translations"), rec.writes)
		}
	})
}

func TestRunCap(t *testing.T) {
	t.Parallel()
	prices := Prices{"t/model": {Prompt: 1e-6, Completion: 1e-6}, "r/model": {Prompt: 1e-6, Completion: 1e-6}}
	expensive := func(n int, req Request, its []promptItem) (Response, error) {
		r, err := scripted(func(promptItem) string { return "Hallo {{name}}" }, pass)(n, req, its)
		r.Usage.Cost = 100
		return r, err
	}
	for _, goOn := range []bool{false, true} {
		t.Run(fmt.Sprint("continue=", goOn), func(t *testing.T) {
			t.Parallel()
			f := &fakeClient{fn: expensive}
			rec := &recorder{}
			h := rec.hooks()
			asked := 0
			var info CapInfo
			h.Cap = func(_ context.Context, ci CapInfo) (bool, error) {
				asked++
				info = ci
				return goOn, nil
			}
			p, err := (&Runner{Client: f, Prices: prices, Sleep: noSleep}).Run(context.Background(),
				job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 1)}, Batch{Lang: Language{Code: "fr"}, Items: items("fr", 1)}), h)
			if asked == 0 {
				t.Fatal("the cap was never reached")
			}
			if info.Spent < 100 || info.Left <= 0 || info.Left > 1 || !info.Rest.Known {
				t.Errorf("cap info = %+v", info)
			}
			if goOn && (err != nil || p.Passed != 2) {
				t.Errorf("continued: %+v, %v; want both passed", p, err)
			}
			if !goOn && !errors.Is(err, ErrStopped) {
				t.Errorf("stopped: err = %v, want %v", err, ErrStopped)
			}
		})
	}
}

func TestRunReviewAndFix(t *testing.T) {
	t.Parallel()
	cur := "Hallo {{name}}"
	it := Item{Ref: Ref{Lang: "de", Path: "a"}, Key: "a", Source: "Hello {{name}}", Current: &cur}
	f := &fakeClient{fn: scripted(func(promptItem) string { return "x" }, func(it promptItem) map[string]string {
		if it.Translation != cur {
			return map[string]string{"verdict": "pass", "severity": "minor", "reason": "", "suggestedFix": ""}
		}
		return map[string]string{"verdict": "fail", "severity": "major", "reason": "Too formal.", "suggestedFix": "Hi {{name}}"}
	})}
	rec := &recorder{}
	p, err := (&Runner{Client: f, Sleep: noSleep}).Run(context.Background(), job(Review, Batch{Lang: Language{Code: "de"}, Items: []Item{it}}), rec.hooks())
	if err != nil || p.Rejected != 1 || f.count("translations") != 0 {
		t.Fatalf("review: %+v, %v", p, err)
	}
	res := rec.res[it.Ref]
	if res.Value != nil || res.History.Verdict == nil || res.History.Verdict.Reason != "Too formal." {
		t.Fatalf("review result = %+v", res)
	}

	it.Feedback = res.History.Verdict
	f2 := &fakeClient{fn: scripted(func(pi promptItem) string {
		if pi.Review == nil || pi.Attempt != cur {
			return "lost the feedback {{name}}"
		}
		return "Hi {{name}}"
	}, pass)}
	rec2 := &recorder{}
	p, err = (&Runner{Client: f2, Sleep: noSleep}).Run(context.Background(), job(Fix, Batch{Lang: Language{Code: "de"}, Items: []Item{it}}), rec2.hooks())
	if err != nil || p.Passed != 1 {
		t.Fatalf("fix: %+v, %v", p, err)
	}
	if v := rec2.res[it.Ref].Value; v == nil || *v != "Hi {{name}}" {
		t.Errorf("fix wrote %v, want the fixed value", v)
	}
}

func TestRunCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeClient{}
	f.fn = func(n int, req Request, its []promptItem) (Response, error) {
		if n == 3 { // the second chunk's translation
			cancel()
			return Response{}, context.Canceled
		}
		return scripted(func(promptItem) string { return "Hallo {{name}}" }, pass)(n, req, its)
	}
	rec := &recorder{}
	_, err := (&Runner{Client: f, Sleep: noSleep}).Run(ctx, job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 60)}), rec.hooks())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want cancelled", err)
	}
	if got := strings.Join(rec.writes, ","); got != "de:50" {
		t.Errorf("writes = %v, want the finished chunk only", got)
	}
}

func TestEstimate(t *testing.T) {
	t.Parallel()
	prices := Prices{"t/model": {Prompt: 1e-6, Completion: 2e-6}, "r/model": {Prompt: 1e-6, Completion: 2e-6}}
	j := job(Translate, Batch{Lang: Language{Code: "de", Name: "German"}, Items: items("de", 60)})
	e := EstimateJob(j, prices)
	if !e.Known || e.Min <= 0 || math.Abs(e.Max-3*e.Min) > 1e-12 || e.Requests != 4 || e.Tokens != 60 {
		t.Errorf("estimate = %+v", e)
	}
	if math.Abs(e.Cap()-9*e.Min) > 1e-12 {
		t.Errorf("cap = %v, want 3 × max", e.Cap())
	}
	r := EstimateJob(job(Review, j.Batches...), prices)
	if r.Min != r.Max || r.Min >= e.Min || r.Requests != 2 {
		t.Errorf("review estimate = %+v", r)
	}
	if u := EstimateJob(j, Prices{}); u.Known || !math.IsInf(u.Cap(), 1) {
		t.Errorf("unknown prices: %+v", u)
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	tests := []struct {
		it   Item
		tr   string
		want string
	}{
		{Item{Source: "Hi {{name}}"}, "Hallo {{name}}", ""},
		{Item{Source: "Hi {{name}}"}, "Hallo", "lacks {{name}}"},
		{Item{Source: "Hi"}, "Hallo <1>", "adds <1>"},
		{Item{Source: "Hi"}, "  ", "empty"},
		{Item{Source: "{{count}} items", Plural: &Plural{Form: "one"}}, "ein Element", ""},
	}
	for _, tt := range tests {
		got := Check(tt.it, tt.tr)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("Check(%q, %q) = %q, want %q", tt.it.Source, tt.tr, got, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	got, missing, err := parseTranslations("```json\n{\"t1\":\"a\",\"t2\":3}\n```", []string{"t1", "t2", "t3"})
	if err != nil || got["t1"] != "a" || fmt.Sprint(missing) != "[t2 t3]" {
		t.Errorf("parseTranslations = %v %v %v", got, missing, err)
	}
	if _, _, err := parseTranslations("nope", []string{"t1"}); !errors.Is(err, ErrInvalidResponse) {
		t.Errorf("err = %v, want %v", err, ErrInvalidResponse)
	}
	v, missing, err := parseVerdicts(`{"t1":{"verdict":"fail","severity":"odd","reason":" r ","suggestedFix":""},"t2":{"verdict":"maybe"}}`, []string{"t1", "t2"})
	if err != nil || v["t1"].Pass || v["t1"].Severity != Major || v["t1"].Reason != "r" || fmt.Sprint(missing) != "[t2]" {
		t.Errorf("parseVerdicts = %v %v %v", v, missing, err)
	}
}

func TestOverride(t *testing.T) {
	t.Parallel()
	temp := 0.2
	global := Config{Translator: Role{Model: "a"}, Reviewer: Role{Model: "b", Advanced: Advanced{Temperature: &temp}}, MaxRounds: 3}
	tests := []struct {
		o    Override
		want string
	}{
		{Override{}, "a b 3 0.2"},
		{Override{TranslatorModel: " x ", MaxRounds: 5}, "x b 5 0.2"},
		{Override{ReviewerAdvanced: &Advanced{}}, "a b 3 <nil>"},
		{Override{MaxRounds: 99}.Normalize(), "a b 10 0.2"},
	}
	for _, tt := range tests {
		c := tt.o.Apply(global)
		var tp any = "<nil>"
		if c.Reviewer.Advanced.Temperature != nil {
			tp = *c.Reviewer.Advanced.Temperature
		}
		if got := fmt.Sprint(c.Translator.Model, " ", c.Reviewer.Model, " ", c.MaxRounds, " ", tp); got != tt.want {
			t.Errorf("Apply(%+v) = %q, want %q", tt.o, got, tt.want)
		}
	}
	if !(Override{}).Empty() || (Override{MaxRounds: 1}).Empty() {
		t.Error("Empty is wrong")
	}
}

func TestGlossaryFor(t *testing.T) {
	t.Parallel()
	g := []GlossaryEntry{
		{Term: "Acme", NeverTranslate: true},
		{Term: "Cart", Translations: map[string]string{"de": "Warenkorb"}},
		{Term: "Unused", NeverTranslate: true},
		{Term: "Order", Translations: map[string]string{"fr": "Commande"}},
	}
	got := glossaryFor(g, "de", []Item{{Source: "Your acme cart"}, {Source: "Order now"}})
	if b, _ := json.Marshal(got); string(b) != `[{"term":"Acme","neverTranslate":true},{"term":"Cart","translation":"Warenkorb"}]` {
		t.Errorf("glossary = %s", b)
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()
	old := TokenHistory{Status: Rejected, Calls: make([]Call, maxCalls)}
	got := old.Merge(TokenHistory{Status: Passed, Calls: []Call{{Role: RoleTranslator}}})
	if got.Status != Passed || len(got.Calls) != maxCalls || got.Calls[maxCalls-1].Role != RoleTranslator {
		t.Errorf("Merge = %v with %d calls", got.Status, len(got.Calls))
	}
}

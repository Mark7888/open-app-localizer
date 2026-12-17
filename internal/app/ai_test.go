package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/ai"
	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/resolve"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

// memKeychain is a keychain in memory.
type memKeychain struct {
	mu sync.Mutex
	m  map[string]string
}

func (k *memKeychain) Get(name string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[name]
	if !ok {
		return "", config.ErrSecretNotFound
	}
	return v, nil
}

func (k *memKeychain) Set(name, value string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[name] = value
	return nil
}

func (k *memKeychain) Delete(name string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, name)
	return nil
}

// fakeAI answers translations with translate and reviews with verdict.
type fakeAI struct {
	mu        sync.Mutex
	keys      []string
	prompts   []string
	translate string
	verdict   ai.Verdict
}

func (f *fakeAI) Complete(_ context.Context, req ai.Request) (ai.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prompts = append(f.prompts, req.User)
	var body struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(req.User), &body); err != nil {
		return ai.Response{}, err
	}
	out := map[string]any{}
	for _, it := range body.Items {
		if req.Schema.Name == "translations" {
			out[it.ID] = f.translate
			continue
		}
		v := map[string]string{"verdict": "fail", "severity": f.verdict.Severity, "reason": f.verdict.Reason, "suggestedFix": ""}
		if f.verdict.Pass {
			v["verdict"] = "pass"
		}
		out[it.ID] = v
	}
	b, err := json.Marshal(out)
	return ai.Response{Content: string(b), Usage: ai.Usage{PromptTokens: 10, CompletionTokens: 5, Cost: 0.001, CostKnown: true}}, err
}

func (f *fakeAI) Models(context.Context) ([]ai.Model, error) {
	return []ai.Model{
		{ID: "t/m", Name: "T", PromptPrice: 1, CompletionPrice: 2},
		{ID: "r/m", Name: "R", PromptPrice: 1, CompletionPrice: 2},
	}, nil
}

func (f *fakeAI) CheckKey(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k := f.keys[len(f.keys)-1]; k != "sk-or-good" {
		return &ai.ModelError{Status: 401, Reason: "the API key is not valid"}
	}
	return nil
}

func (f *fakeAI) set(translate string, v ai.Verdict) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.translate, f.verdict = translate, v
}

// waitRun waits until the open repository's AI run has ended.
func waitRun(t *testing.T, a *App) AIRunState {
	t.Helper()
	rs, err := a.Session.current()
	if err != nil {
		t.Fatal(err)
	}
	rs.aiMu.Lock()
	r := rs.ai
	rs.aiMu.Unlock()
	if r == nil {
		t.Fatal("no AI run")
	}
	select {
	case <-r.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the AI run did not end")
	}
	return r.snapshot()
}

func TestAIRound(t *testing.T) {
	t.Parallel()
	r := newRemote(t)
	a, rt, paths, _ := gitApp(t, r)
	fake := &fakeAI{}
	a.AI.d.Keychain = &memKeychain{m: map[string]string{}}
	a.AI.d.NewAIClient = func(key string) ai.Client {
		fake.mu.Lock()
		fake.keys = append(fake.keys, key)
		fake.mu.Unlock()
		return fake
	}
	a.AI.d.AISleep = func(context.Context, time.Duration) error { return nil }
	st := openRepo(t, a)
	clone := st.ClonePath
	if _, err := a.Session.AddProjects([]project.Input{{Path: "web/locales", Layout: project.LayoutNamespaced, Primary: "en", Name: "web"}}); err != nil {
		t.Fatal(err)
	}

	// No key: nothing runs.
	if ks := a.AI.KeyStatus(); ks.Set {
		t.Errorf("KeyStatus = %+v before a key was saved", ks)
	}
	if _, err := a.AI.Start(AIRequest{Kind: ai.Translate, Missing: []string{"de"}}); !errors.Is(err, ErrNoKey) {
		t.Errorf("Start without a key: err = %v, want %v", err, ErrNoKey)
	}
	if _, err := a.AI.SaveKey("sk-or-bad"); err == nil || a.AI.KeyStatus().Set {
		t.Errorf("a rejected key was saved: %v", err)
	}
	if ks, err := a.AI.SaveKey(" sk-or-good "); err != nil || !ks.Set {
		t.Fatalf("SaveKey = %+v, %v", ks, err)
	}

	// Global models, a repo override, and the local context.
	set := config.DefaultSettings()
	set.AI = ai.Config{Translator: ai.Role{Model: "t/global"}, Reviewer: ai.Role{Model: "r/m"}, MaxRounds: 3}
	if _, err := a.Settings.Save(set); err != nil {
		t.Fatal(err)
	}
	rc, err := a.AI.SaveRepoOverride(ai.Override{TranslatorModel: "t/m", MaxRounds: 2})
	if err != nil || rc.Effective.Translator.Model != "t/m" || rc.Effective.Reviewer.Model != "r/m" || rc.Effective.MaxRounds != 2 {
		t.Fatalf("SaveRepoOverride = %+v, %v", rc, err)
	}
	if got := readFile(t, filepath.Join(clone, project.FileName)); !strings.Contains(got, `"translatorModel": "t/m"`) {
		t.Errorf("config = %s", got)
	}
	// OAL's own write of the config is not an outside edit (SPEC §10.7).
	if rs, _ := a.Session.current(); !rs.ed.own.IsOwn(filepath.Join(clone, project.FileName)) {
		t.Error("the saved config is not recorded as OAL's own write")
	}
	if _, err := a.AI.SaveLocal(config.Local{Context: "A shop for cats.", Glossary: []ai.GlossaryEntry{{Term: "Bye", Translations: map[string]string{"de": "Tschüss"}}}}); err != nil {
		t.Fatal(err)
	}
	if l, err := a.AI.Local(); err != nil || l.Context != "A shop for cats." || len(l.Glossary) != 1 {
		t.Errorf("Local = %+v, %v", l, err)
	}

	// The primary gains a key: step 4, translated automatically.
	editOutside(t, rt, clone, map[string]string{"web/locales/en/common.json": "{\n  \"title\": \"Hi\",\n  \"bye\": \"Bye\"\n}\n"})
	o, err := a.Editor.Overview()
	if err != nil || o.Resolve.Current != resolve.StepTranslations {
		t.Fatalf("Overview = %+v, %v", o.Resolve, err)
	}
	req := AIRequest{Kind: ai.Translate, Choices: []ModeChoice{{NS: "common", Path: id("bye"), Lang: "de", Mode: ModeAutomatic}}}
	est, err := a.AI.Estimate(req)
	if err != nil || est.Estimate.Tokens != 1 || !est.Estimate.Known || est.Cap <= est.Estimate.Max || est.MaxRounds != 2 || est.Translator != "t/m" {
		t.Fatalf("Estimate = %+v, %v", est, err)
	}
	fake.set("Tschüss", ai.Verdict{Pass: true})
	if _, err := a.AI.Start(req); err != nil {
		t.Fatal(err)
	}
	if rs := waitRun(t, a); rs.Error != "" || rs.Progress.Passed != 1 || rs.Progress.Cost <= 0 {
		t.Fatalf("run = %+v", rs)
	}
	if got := readFile(t, filepath.Join(clone, "web", "locales", "de", "common.json")); !strings.Contains(got, `"bye": "Tschüss"`) {
		t.Errorf("de = %q", got)
	}
	fake.mu.Lock()
	prompt := fake.prompts[0]
	fake.mu.Unlock()
	if !strings.Contains(prompt, "A shop for cats.") || !strings.Contains(prompt, `"translation":"Tschüss"`) {
		t.Errorf("the prompt lacks the context or glossary: %s", prompt)
	}
	o, _ = a.Editor.Overview()
	if o.Resolve.ToApprove != 1 || len(o.AI) != 1 || o.AI[0].Status != ai.Passed {
		t.Fatalf("after the run: %+v, badges %+v", o.Resolve, o.AI)
	}

	// Review with AI: the reviewer rejects it; that is a non-blocking problem.
	fake.set("", ai.Verdict{Severity: ai.Major, Reason: "Too casual."})
	if _, err := a.AI.Start(AIRequest{Kind: ai.Review, Targets: []config.TokenRef{{Lang: "de", NS: "common", Path: id("bye")}}}); err != nil {
		t.Fatal(err)
	}
	waitRun(t, a)
	o, _ = a.Editor.Overview()
	var rejected *validate.Problem
	for i, p := range o.Problems {
		if p.Kind == validate.ReviewerRejected {
			rejected = &o.Problems[i]
		}
	}
	if rejected == nil || rejected.Blocks || !strings.Contains(rejected.Message, "Too casual.") || o.AI[0].Status != ai.Rejected {
		t.Fatalf("problems = %+v, badges %+v", o.Problems, o.AI)
	}
	h, err := a.AI.History("de", "common", id("bye"))
	if err != nil || len(h.Calls) != 3 || h.Calls[2].Role != ai.RoleReviewer {
		t.Fatalf("History = %+v, %v", h, err)
	}

	// Fix with AI applies the feedback through the translator.
	fake.set("Auf Wiedersehen", ai.Verdict{Pass: true})
	if _, err := a.AI.Start(AIRequest{Kind: ai.Fix, Rejected: []string{"de"}}); err != nil {
		t.Fatal(err)
	}
	waitRun(t, a)
	if got := readFile(t, filepath.Join(clone, "web", "locales", "de", "common.json")); !strings.Contains(got, `"bye": "Auf Wiedersehen"`) {
		t.Errorf("de after Fix = %q", got)
	}

	// Approve and Apply: the AI history is cleared with the session.
	if _, err := a.Editor.Approve("de", "common", id("bye")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Editor.Apply("i18n: bye"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AI.History("de", "common", id("bye")); err == nil {
		t.Error("the AI history survived Apply")
	}
	if _, err := a.AI.Start(AIRequest{Kind: ai.Review, Changes: []string{"de"}}); !errors.Is(err, ErrNothingForAI) {
		t.Errorf("a review of nothing: err = %v", err)
	}

	if ks, err := a.AI.RemoveKey(); err != nil || ks.Set {
		t.Errorf("RemoveKey = %+v, %v", ks, err)
	}
	_ = paths
}

func TestMergeOverride(t *testing.T) {
	t.Parallel()
	tests := []struct {
		raw  string
		o    ai.Override
		want string
	}{
		{"", ai.Override{}, ""},
		{"", ai.Override{MaxRounds: 2}, `{"maxRounds":2}`},
		{`{"custom":true,"maxRounds":4,"reviewerModel":"x"}`, ai.Override{TranslatorModel: "t"}, `{"custom":true,"translatorModel":"t"}`},
		{`{"custom":true,"maxRounds":4}`, ai.Override{}, `{"custom":true}`},
		{`[1]`, ai.Override{}, ""},
	}
	for _, tt := range tests {
		got, err := mergeOverride(json.RawMessage(tt.raw), tt.o)
		if err != nil || string(got) != tt.want {
			t.Errorf("mergeOverride(%s, %+v) = %s, %v; want %s", tt.raw, tt.o, got, err, tt.want)
		}
	}
	o, err := parseOverride(json.RawMessage(`{"translatorModel":" a ","maxRounds":40,"custom":1}`))
	if err != nil || o.TranslatorModel != "a" || o.MaxRounds != ai.MaxRoundsLimit {
		t.Errorf("parseOverride = %+v, %v", o, err)
	}
}

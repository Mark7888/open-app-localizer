package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mark7888/open-app-localizer/internal/ai"
	"github.com/Mark7888/open-app-localizer/internal/config"
	"github.com/Mark7888/open-app-localizer/internal/i18n"
	"github.com/Mark7888/open-app-localizer/internal/project"
	"github.com/Mark7888/open-app-localizer/internal/resolve"
	"github.com/Mark7888/open-app-localizer/internal/snapshot"
	"github.com/Mark7888/open-app-localizer/internal/validate"
)

// Errors of the AI service.
var (
	// ErrNoKey is an AI action without an OpenRouter API key (SPEC
	// §14.12).
	ErrNoKey = errors.New("no OpenRouter API key is set; add one in Settings → AI")
	// ErrAIRunning is starting a run while one is running.
	ErrAIRunning = errors.New("an AI run is already running; wait for it or cancel it")
	// ErrNothingForAI is a request that matches no token.
	ErrNothingForAI = errors.New("there is nothing for the AI to do here")
	// ErrProjectChanged stops a run whose project or branch is no longer
	// the one open: its results are not written into another one.
	ErrProjectChanged = errors.New("the project or branch changed, so the AI run stopped")
)

// modelsTTL is how long the model list is kept before it is fetched
// again when asked for.
const modelsTTL = time.Hour

// AI is the service behind AI translation and review (SPEC §14): the API
// key, the model list, the repo-wide overrides, project context and
// glossary, and runs.
type AI struct {
	s *Session
	d Deps

	mu       sync.Mutex
	models   []ai.Model
	modelsAt time.Time
}

func (a *AI) client(key string) ai.Client {
	if a.d.NewAIClient != nil {
		return a.d.NewAIClient(key)
	}
	return ai.NewOpenRouter(key)
}

// KeyStatus says whether the API key is set, or why it cannot be (SPEC
// §4.3).
type KeyStatus struct {
	Set bool `json:"set"`
	// Error is why the keychain cannot be used; "" when it can.
	Error string `json:"error,omitempty"`
}

// key reads the API key.
func (a *AI) key() (string, error) {
	k, err := config.OpenRouterKey(a.d.Keychain)
	if errors.Is(err, config.ErrSecretNotFound) || (err == nil && k == "") {
		return "", ErrNoKey
	}
	if err != nil {
		return "", fmt.Errorf("read the OpenRouter API key: %w", err)
	}
	return k, nil
}

// KeyStatus reports whether an OpenRouter API key is stored.
func (a *AI) KeyStatus() KeyStatus {
	_, err := a.key()
	switch {
	case err == nil:
		return KeyStatus{Set: true}
	case errors.Is(err, ErrNoKey):
		return KeyStatus{}
	}
	return KeyStatus{Error: err.Error()}
}

// SaveKey checks key with a call that costs nothing and stores it in the
// keychain (SPEC §5, §18.1). The key is never logged or written to a file.
func (a *AI) SaveKey(key string) (KeyStatus, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return a.KeyStatus(), errors.New("the API key is empty")
	}
	ctx, cancel := a.s.app.call(30 * time.Second)
	defer cancel()
	if err := a.client(key).CheckKey(ctx); err != nil {
		return a.KeyStatus(), fmt.Errorf("check the API key: %w", err)
	}
	if err := config.SetOpenRouterKey(a.d.Keychain, key); err != nil {
		return a.KeyStatus(), fmt.Errorf("save the API key: %w", err)
	}
	a.d.Logger.Info("OpenRouter API key saved")
	return a.KeyStatus(), nil
}

// RemoveKey deletes the API key from the keychain.
func (a *AI) RemoveKey() (KeyStatus, error) {
	if err := config.DeleteOpenRouterKey(a.d.Keychain); err != nil {
		return a.KeyStatus(), fmt.Errorf("remove the API key: %w", err)
	}
	a.d.Logger.Info("OpenRouter API key removed")
	return a.KeyStatus(), nil
}

// Models lists OpenRouter's models that support structured output, with
// prices and context sizes (SPEC §14.2). The list is kept for an hour;
// refresh fetches it again.
func (a *AI) Models(refresh bool) ([]ai.Model, error) {
	a.mu.Lock()
	if !refresh && a.models != nil && a.d.Now().Sub(a.modelsAt) < modelsTTL {
		defer a.mu.Unlock()
		return a.models, nil
	}
	a.mu.Unlock()
	key, err := a.key()
	if err != nil && !errors.Is(err, ErrNoKey) {
		return nil, err
	}
	ctx, cancel := a.s.app.call(time.Minute)
	defer cancel()
	ms, err := a.client(key).Models(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the OpenRouter models: %w", err)
	}
	a.mu.Lock()
	a.models, a.modelsAt = ms, a.d.Now()
	a.mu.Unlock()
	return ms, nil
}

// prices returns the cached models' prices, which take a reasoning effort
// and their output limits, fetching the list when it was never fetched.
func (a *AI) prices() (ai.Prices, map[string]bool, map[string]int64) {
	a.mu.Lock()
	ms := a.models
	a.mu.Unlock()
	if ms == nil {
		var err error
		if ms, err = a.Models(false); err != nil {
			a.d.Logger.Warn("the model list could not be read; costs are worked out from OpenRouter's usage data only", "error", err)
		}
	}
	prices, reasoning, maxOut := ai.Prices{}, map[string]bool{}, map[string]int64{}
	for _, m := range ms {
		if p, ok := m.Price(); ok {
			prices[m.ID] = p
		}
		reasoning[m.ID] = m.Reasoning
		if m.MaxOutput > 0 {
			maxOut[m.ID] = m.MaxOutput
		}
	}
	return prices, reasoning, maxOut
}

// RepoAIConfig is the AI setup of the open repository (SPEC §18.2).
type RepoAIConfig struct {
	Global    ai.Config   `json:"global"`
	Override  ai.Override `json:"override"`
	Effective ai.Config   `json:"effective"`
	// Error is why the override in .openapplocalizer.json cannot be read;
	// the global settings apply meanwhile.
	Error string `json:"error,omitempty"`
}

// The keys of the "ai" block OAL understands (SPEC §8.2). Others are kept
// as they are.
var overrideKeys = []string{"translatorModel", "reviewerModel", "translatorAdvanced", "reviewerAdvanced", "maxRounds"}

func parseOverride(raw json.RawMessage) (ai.Override, error) {
	var o ai.Override
	if len(raw) == 0 {
		return o, nil
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return ai.Override{}, fmt.Errorf("read the ai settings in %s: %w", project.FileName, err)
	}
	return o.Normalize(), nil
}

// mergeOverride writes o's fields into the raw "ai" block, keeping keys
// OAL does not know. An empty result removes the block.
func mergeOverride(raw json.RawMessage, o ai.Override) (json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &fields); err != nil {
			// Not an object: OAL replaces it only when told to save.
			fields = map[string]json.RawMessage{}
		}
	}
	for _, k := range overrideKeys {
		delete(fields, k)
	}
	b, err := json.Marshal(o.Normalize())
	if err != nil {
		return nil, fmt.Errorf("encode the ai settings: %w", err)
	}
	var known map[string]json.RawMessage
	if err := json.Unmarshal(b, &known); err != nil {
		return nil, fmt.Errorf("encode the ai settings: %w", err)
	}
	for k, v := range known {
		fields[k] = v
	}
	if len(fields) == 0 {
		return nil, nil
	}
	out, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("encode the ai settings: %w", err)
	}
	return out, nil
}

func (a *AI) global() ai.Config {
	st, err := config.LoadSettings(a.d.Paths.Settings())
	if err != nil {
		a.d.Logger.Warn("settings.json could not be read; using the default AI settings", "error", err)
	}
	return st.AI
}

func (a *AI) repoConfig(rs *repoSession) RepoAIConfig {
	rc := RepoAIConfig{Global: a.global()}
	rc.Effective = rc.Global
	c, err := project.Load(rs.dir)
	if errors.Is(err, project.ErrNoConfig) {
		return rc
	}
	if err == nil {
		rc.Override, err = parseOverride(c.AI)
	}
	if err != nil {
		rc.Error = err.Error()
		return rc
	}
	rc.Effective = rc.Override.Apply(rc.Global)
	return rc
}

// RepoConfig returns the global AI settings, the open repository's
// overrides and the result (SPEC §14.2).
func (a *AI) RepoConfig() (RepoAIConfig, error) {
	var rc RepoAIConfig
	err := a.s.withRepo(func(rs *repoSession) error {
		rc = a.repoConfig(rs)
		return nil
	})
	return rc, err
}

// SaveRepoOverride stores repo-wide overrides in .openapplocalizer.json
// (SPEC §8.2, §18.2). An empty override removes them, as "Reset to global"
// does. The file is committed by the next Apply.
func (a *AI) SaveRepoOverride(o ai.Override) (RepoAIConfig, error) {
	var rc RepoAIConfig
	err := a.s.withRepo(func(rs *repoSession) error {
		c, err := project.Load(rs.dir)
		if err != nil {
			return wrap("read the project settings", err)
		}
		if c.AI, err = mergeOverride(c.AI, o); err != nil {
			return err
		}
		if err := project.SaveWith(rs.dir, c, ownWriter{rs.ed.own}.WriteFile); err != nil {
			return wrap("save the project settings", err)
		}
		a.s.refresh(rs, "")
		rc = a.repoConfig(rs)
		return nil
	})
	return rc, err
}

// ResetRepoOverride removes the repo-wide overrides (SPEC §18.2).
func (a *AI) ResetRepoOverride() (RepoAIConfig, error) { return a.SaveRepoOverride(ai.Override{}) }

func (a *AI) localPath(rs *repoSession) (string, error) {
	p, err := a.d.Paths.Local(rs.owner, rs.name)
	return p, wrap("locate local.json", err)
}

// Local returns the open repository's project context and glossary (SPEC
// §14.6).
func (a *AI) Local() (config.Local, error) {
	var l config.Local
	err := a.s.withRepo(func(rs *repoSession) error {
		p, err := a.localPath(rs)
		if err != nil {
			return err
		}
		l, err = config.LoadLocal(p)
		return wrap("read the project context", err)
	})
	return l, err
}

// SaveLocal stores the open repository's project context and glossary.
// They stay on this computer and are not committed.
func (a *AI) SaveLocal(l config.Local) (config.Local, error) {
	err := a.s.withRepo(func(rs *repoSession) error {
		p, err := a.localPath(rs)
		if err != nil {
			return err
		}
		l = l.Normalize()
		return wrap("save the project context", config.SaveLocal(p, l))
	})
	return l, err
}

// AIRequest says which tokens a run works on. The fields add up: a token
// named by several is taken once.
type AIRequest struct {
	Kind ai.Kind `json:"kind"`
	// Targets are tokens by their path in their own language.
	Targets []config.TokenRef `json:"targets"`
	// Choices are step 4's automatic choices (SPEC §12.5): a primary
	// token in a language, every plural form the language uses. Starting
	// a run with choices first approves the primary tokens and sets the
	// translations to null, as Start translating does.
	Choices []ModeChoice `json:"choices"`
	// Missing names languages whose every missing token is translated
	// (Add language, SPEC §10.8; Show missing).
	Missing []string `json:"missing"`
	// Changes names languages whose step 1 changes are reviewed (SPEC
	// §12.2).
	Changes []string `json:"changes"`
	// Rejected names languages whose tokens with a failing verdict are
	// fixed (Fix with AI).
	Rejected []string `json:"rejected"`
	// Failed retries every failed token of Kind (SPEC §14.10).
	Failed bool `json:"failed"`
}

// AIEstimate is what the cost confirmation shows (SPEC §14.9).
type AIEstimate struct {
	Kind       ai.Kind     `json:"kind"`
	Estimate   ai.Estimate `json:"estimate"`
	Cap        float64     `json:"cap"`
	Languages  []string    `json:"languages"`
	Translator string      `json:"translator"`
	Reviewer   string      `json:"reviewer"`
	MaxRounds  int         `json:"maxRounds"`
}

// AIRunState is the current or last run, sent with EventAIChanged.
type AIRunState struct {
	Running  bool        `json:"running"`
	Progress ai.Progress `json:"progress"`
	// Error is why the run ended early; "" when it finished or is
	// running.
	Error string `json:"error,omitempty"`
	// Cancelled is a run the user cancelled or stopped at the cap.
	Cancelled bool `json:"cancelled"`
	// Finished is a run that ended, one way or another.
	Finished bool `json:"finished"`
}

// aiRun is a run in progress; it belongs to the open repository.
type aiRun struct {
	cancel context.CancelFunc
	// answer carries the user's decision at the spending cap.
	answer chan bool
	done   chan struct{}

	mu    sync.Mutex
	state AIRunState
}

func (r *aiRun) snapshot() AIRunState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

// jobBuilder gathers the items of a request.
type jobBuilder struct {
	m      *snapshot.Model
	sess   config.SessionState
	kind   ai.Kind
	seen   map[ai.Ref]bool
	byLang map[string][]ai.Item
	// start is each token's value when the run started (nil: null or
	// absent), so a value the user changed meanwhile is not overwritten.
	start map[ai.Ref]*string
	// snapExp caches the primary snapshot reshaped for a language.
	snapExp map[string]*i18n.Node
}

func tokenKey(ns string, p i18n.Path) string {
	if ns == "" {
		return p.Dotted()
	}
	return ns + ":" + p.Dotted()
}

func strPtr(n *i18n.Node) *string {
	if n == nil || n.Kind != i18n.KindString {
		return nil
	}
	s := n.Str
	return &s
}

// add adds the token at p of lang, when it can be worked on.
func (b *jobBuilder) add(lang, ns string, p i18n.Path) {
	m := b.m
	r := ai.Ref{Lang: lang, NS: ns, Path: p.ID()}
	if lang == m.Project.Primary || b.seen[r] {
		return
	}
	f := m.File(lang, ns)
	if f == nil || (f.Exists && f.Err != nil) {
		return
	}
	exp := m.Expected(lang, ns)
	src := strPtr(snapshot.LeafAt(exp, p))
	if src == nil {
		return
	}
	cur := strPtr(snapshot.LeafAt(f.Tree, p))
	it := ai.Item{Ref: r, Key: tokenKey(ns, p), Source: *src, Current: cur}
	switch b.kind {
	case ai.Review:
		if cur == nil {
			return
		}
	case ai.Fix:
		h, ok := b.sess.AIHistory(r)
		if cur == nil || !ok || h.Verdict == nil || h.Verdict.Pass {
			return
		}
		it.Feedback = h.Verdict
	case ai.Translate:
		it.Current = nil
	}
	b.context(&it, lang, ns, p, f)
	b.seen[r] = true
	b.start[r] = cur
	b.byLang[lang] = append(b.byLang[lang], it)
}

// context adds what the models need for meaning (SPEC §14.6): siblings,
// the previous values of a changed token, and plural forms.
func (b *jobBuilder) context(it *ai.Item, lang, ns string, p i18n.Path, f *snapshot.File) {
	m := b.m
	k := lang + "\x00" + ns
	if _, ok := b.snapExp[k]; !ok {
		var snap *i18n.Node
		if pf := m.File(m.Project.Primary, ns); pf != nil && pf.Snap != nil {
			snap = i18n.Expected(pf.Snap, lang)
		}
		b.snapExp[k] = snap
	}
	if old := strPtr(snapshot.LeafAt(b.snapExp[k], p)); old != nil && *old != it.Source {
		it.PreviousSource = old
		it.PreviousTranslation = strPtr(snapshot.LeafAt(f.Snap, p))
	}
	parent := i18n.Lookup(m.PrimaryTree(ns), p.Parent())
	pk, plural := i18n.SplitPlural(p.Last())
	if plural {
		it.Plural = &ai.Plural{
			Form: pk.Form, Ordinal: pk.Ordinal,
			Examples:    i18n.PluralExamples(lang, pk.Form, pk.Ordinal),
			SourceForms: map[string]string{},
		}
	}
	for _, key := range parent.Keys() {
		v := strPtr(parent.Get(key))
		if v == nil || key == p.Last() {
			continue
		}
		if q, ok := i18n.SplitPlural(key); ok && plural && q.Base == pk.Base && q.Ordinal == pk.Ordinal {
			it.Plural.SourceForms[q.Form] = *v
			continue
		}
		if len(it.Siblings) < 8 {
			it.Siblings = append(it.Siblings, ai.Sibling{Key: p.Parent().Child(key).Dotted(), Value: *v})
		}
	}
	if plural {
		if v := strPtr(snapshot.LeafAt(m.PrimaryTree(ns), p)); v != nil {
			it.Plural.SourceForms[pk.Form] = *v
		}
	}
}

// targets adds every token of a language that a test selects.
func (b *jobBuilder) each(lang string, pick func(f *snapshot.File, t snapshot.Token) bool) {
	l := b.m.Language(lang)
	if l == nil {
		return
	}
	for _, f := range l.Files {
		if f.Exists && f.Err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, t := range f.Tokens() {
			seen[t.Path.ID()] = true
			if pick(f, t) {
				b.add(lang, f.NS, t.Path)
			}
		}
		if b.kind != ai.Translate {
			continue
		}
		// Tokens the language lacks entirely are missing too.
		for _, lf := range i18n.Leaves(b.m.Expected(lang, f.NS)) {
			if !seen[lf.Path.ID()] && pick(f, snapshot.Token{Path: lf.Path, State: snapshot.Missing}) {
				b.add(lang, f.NS, lf.Path)
			}
		}
	}
}

// job turns a request into a job, languages in the project's order.
func (a *AI) job(rs *repoSession, m *snapshot.Model, sess config.SessionState, req AIRequest) (ai.Job, map[ai.Ref]*string, error) {
	switch req.Kind {
	case ai.Translate, ai.Review, ai.Fix:
	default:
		return ai.Job{}, nil, fmt.Errorf("unknown AI run %q", req.Kind)
	}
	b := &jobBuilder{
		m: m, sess: sess, kind: req.Kind, seen: map[ai.Ref]bool{}, byLang: map[string][]ai.Item{},
		start: map[ai.Ref]*string{}, snapExp: map[string]*i18n.Node{},
	}
	for _, t := range req.Targets {
		b.add(t.Lang, t.NS, i18n.ParseID(t.Path))
	}
	for _, c := range req.Choices {
		for _, p := range m.PluralGroup(c.Lang, c.NS, i18n.ParseID(c.Path)) {
			b.add(c.Lang, c.NS, p)
		}
	}
	for _, lang := range req.Missing {
		b.each(lang, func(_ *snapshot.File, t snapshot.Token) bool { return t.State == snapshot.Missing })
	}
	for _, lang := range req.Changes {
		b.each(lang, func(f *snapshot.File, t snapshot.Token) bool {
			return resolve.IsStep1(sess, lang, f.NS, t) && t.State != snapshot.Deleted
		})
	}
	for _, lang := range req.Rejected {
		b.each(lang, func(f *snapshot.File, t snapshot.Token) bool {
			h, ok := sess.AIHistory(ai.Ref{Lang: lang, NS: f.NS, Path: t.Path.ID()})
			return ok && h.Verdict != nil && !h.Verdict.Pass
		})
	}
	if req.Failed {
		for _, h := range sess.AI {
			if h.Status == ai.Failed && h.Kind == req.Kind {
				b.add(h.Ref.Lang, h.Ref.NS, i18n.ParseID(h.Ref.Path))
			}
		}
	}
	local := config.Local{}
	if p, err := a.localPath(rs); err == nil {
		if local, err = config.LoadLocal(p); err != nil {
			a.d.Logger.Warn("local.json could not be read; running without project context", "error", err)
		}
	}
	rc := a.repoConfig(rs)
	j := ai.Job{
		Kind: req.Kind, Config: rc.Effective,
		Source:  ai.Language{Code: m.Project.Primary, Name: i18n.EnglishName(m.Project.Primary)},
		Context: local.Context, Glossary: local.Glossary,
	}
	for _, l := range m.Languages[1:] {
		if items := b.byLang[l.Code]; len(items) > 0 {
			j.Batches = append(j.Batches, ai.Batch{Lang: ai.Language{Code: l.Code, Name: i18n.EnglishName(l.Code)}, Items: items})
		}
	}
	if len(j.Batches) == 0 {
		return j, nil, ErrNothingForAI
	}
	return j, b.start, nil
}

func (a *AI) estimate(j ai.Job, prices ai.Prices) AIEstimate {
	e := ai.EstimateJob(j, prices)
	est := AIEstimate{
		Kind: j.Kind, Estimate: e, Cap: e.Cap(), Languages: []string{},
		Translator: j.Config.Translator.Model, Reviewer: j.Config.Reviewer.Model, MaxRounds: j.Config.MaxRounds,
	}
	if !e.Known {
		est.Cap = 0
	}
	for _, b := range j.Batches {
		est.Languages = append(est.Languages, b.Lang.Code)
	}
	return est
}

// Estimate works out what a run would cost, for the confirmation before it
// starts (SPEC §14.9).
func (a *AI) Estimate(req AIRequest) (AIEstimate, error) {
	if _, err := a.key(); err != nil {
		return AIEstimate{}, err
	}
	prices, _, _ := a.prices()
	var est AIEstimate
	err := a.s.app.Editor.withProject(func(rs *repoSession, m *snapshot.Model) error {
		j, _, err := a.job(rs, m, a.s.app.Editor.loadUI(rs), req)
		if err != nil {
			return err
		}
		est = a.estimate(j, prices)
		return nil
	})
	return est, err
}

// State returns the current or last run.
func (a *AI) State() AIRunState {
	rs, err := a.s.current()
	if err != nil {
		return AIRunState{}
	}
	rs.aiMu.Lock()
	r := rs.ai
	rs.aiMu.Unlock()
	if r == nil {
		return AIRunState{}
	}
	return r.snapshot()
}

func (a *AI) emit(rs *repoSession, st AIRunState) {
	if rs.ctx.Err() == nil {
		a.d.Runtime.Emit(EventAIChanged, st)
	}
}

// Start starts a run in the background (SPEC §14.3, §14.7); its progress
// arrives as EventAIChanged. Choices are applied first: the primary
// tokens are approved and the translations set to null.
func (a *AI) Start(req AIRequest) (AIRunState, error) {
	key, err := a.key()
	if err != nil {
		return AIRunState{}, err
	}
	rs, err := a.s.current()
	if err != nil {
		return AIRunState{}, err
	}
	rs.aiMu.Lock()
	if rs.ai != nil && rs.ai.snapshot().Running {
		rs.aiMu.Unlock()
		return AIRunState{}, ErrAIRunning
	}
	rs.aiMu.Unlock()

	prices, reasoning, maxOut := a.prices()
	e := a.s.app.Editor
	var j ai.Job
	var start map[ai.Ref]*string
	var projectID, branch string
	err = e.withProject(func(rs *repoSession, m *snapshot.Model) error {
		var err error
		if j, start, err = a.job(rs, m, e.loadUI(rs), req); err != nil {
			return err
		}
		st := rs.snapshot()
		projectID, branch = st.ProjectID, st.Branch
		return nil
	})
	if err != nil {
		return AIRunState{}, err
	}
	if len(req.Choices) > 0 {
		if _, err := e.startTranslations(req.Choices); err != nil {
			return AIRunState{}, err
		}
		// The translations are null now.
		for r := range start {
			start[r] = nil
		}
	}

	ctx, cancel := context.WithCancel(rs.ctx)
	run := &aiRun{cancel: cancel, answer: make(chan bool, 1), done: make(chan struct{})}
	run.state = AIRunState{Running: true, Progress: ai.Progress{Kind: j.Kind, Tokens: j.Tokens(), CostKnown: true}}
	rs.aiMu.Lock()
	if rs.ai != nil && rs.ai.snapshot().Running {
		rs.aiMu.Unlock()
		cancel()
		return AIRunState{}, ErrAIRunning
	}
	rs.ai = run
	rs.aiWG.Add(1)
	rs.aiMu.Unlock()

	runner := &ai.Runner{Client: a.client(key), Prices: prices, Reasoning: reasoning, MaxOutput: maxOut, Sleep: a.d.AISleep, Now: a.d.Now}
	a.d.Logger.Info("AI run started", "repo", rs.owner+"/"+rs.name, "project", projectID, "kind", j.Kind,
		"tokens", j.Tokens(), "translator", j.Config.Translator.Model, "reviewer", j.Config.Reviewer.Model)
	go func() {
		defer rs.aiWG.Done()
		defer close(run.done)
		defer cancel()
		hooks := ai.Hooks{
			Write: func(_ context.Context, lang string, results []ai.Result) error {
				return a.write(rs, projectID, branch, j.Kind, lang, results, start)
			},
			Progress: func(p ai.Progress) {
				run.mu.Lock()
				run.state.Progress = p
				st := run.state
				run.mu.Unlock()
				a.emit(rs, st)
			},
			Cap: func(ctx context.Context, _ ai.CapInfo) (bool, error) {
				// An answer sent while nothing was asked must not answer this question.
				select {
				case <-run.answer:
				default:
				}
				select {
				case <-ctx.Done():
					return false, ctx.Err() //nolint:wrapcheck // Cancellation.
				case ok := <-run.answer:
					return ok, nil
				}
			},
		}
		p, err := runner.Run(ctx, j, hooks)
		run.mu.Lock()
		run.state.Progress, run.state.Running, run.state.Finished = p, false, true
		switch {
		case err == nil:
		case errors.Is(err, context.Canceled), errors.Is(err, ai.ErrStopped):
			run.state.Cancelled = true
		default:
			run.state.Error = err.Error()
		}
		st := run.state
		run.mu.Unlock()
		a.d.Logger.Info("AI run ended", "repo", rs.owner+"/"+rs.name, "project", projectID, "done", p.Done,
			"passed", p.Passed, "rejected", p.Rejected, "failed", p.Failed, "cost", p.Cost, "error", err)
		a.emit(rs, st)
	}()
	return run.snapshot(), nil
}

// write stores a finished chunk (SPEC §14.7): the values, as one undo entry
// per file (SPEC §15.2), the tokens filled in from missing, and every
// token's history.
func (a *AI) write(rs *repoSession, projectID, branch string, kind ai.Kind, lang string, results []ai.Result, start map[ai.Ref]*string) error {
	e := a.s.app.Editor
	with := func(fn func(*repoSession) error) error {
		cur, err := a.s.current()
		if err != nil || cur != rs {
			return ErrProjectChanged
		}
		rs.op.Lock()
		defer rs.op.Unlock()
		if st := rs.snapshot(); st.ProjectID != projectID || st.Branch != branch {
			return ErrProjectChanged
		}
		return fn(rs)
	}
	what := fmt.Sprintf("AI %s of %s", kind, lang)
	var files []string
	_, err := e.changeWith(with, what, undoPerFile, func(rs *repoSession, m *snapshot.Model, w snapshot.Writer) error {
		var values []snapshot.Value
		var filled []config.TokenRef
		for i, r := range results {
			if r.Value == nil {
				continue
			}
			p := i18n.ParseID(r.Ref.Path)
			var now *string
			if f := m.File(r.Ref.Lang, r.Ref.NS); f != nil {
				now = strPtr(snapshot.LeafAt(f.Tree, p))
			}
			if was := start[r.Ref]; !equalPtr(now, was) {
				// The user changed the token while the run worked on
				// it: their value stays.
				results[i].Value = nil
				results[i].History.Error = "Not written: the value was changed while the AI worked on it."
				continue
			}
			values = append(values, snapshot.Value{NS: r.Ref.NS, Path: p, Value: r.Value})
			if now == nil {
				filled = append(filled, config.TokenRef{Lang: r.Ref.Lang, NS: r.Ref.NS, Path: r.Ref.Path})
			}
			if rel := repoRel(rs, m.FilePath(r.Ref.Lang, r.Ref.NS)); !slices.Contains(files, rel) {
				files = append(files, rel)
			}
		}
		e.editSession(rs, func(s *config.SessionState) {
			for _, t := range filled {
				s.AddFilled(t)
			}
			for _, r := range results {
				h := r.History
				if r.Value == nil && kind == ai.Review {
					// A review stands for the value it reviewed.
					if f := m.File(r.Ref.Lang, r.Ref.NS); f != nil {
						if v := strPtr(snapshot.LeafAt(f.Tree, i18n.ParseID(r.Ref.Path))); v != nil {
							h.Value = *v
						}
					}
				}
				s.AddAIHistory(h)
			}
		})
		if len(values) == 0 {
			return nil
		}
		return m.SetValues(w, lang, values)
	})
	if err != nil {
		return err
	}
	a.s.emitEditor(rs, EditorChange{Files: files})
	return nil
}

func equalPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Cancel stops the running run; finished chunks stay written (SPEC
// §14.7).
func (a *AI) Cancel() {
	rs, err := a.s.current()
	if err != nil {
		return
	}
	rs.aiMu.Lock()
	r := rs.ai
	rs.aiMu.Unlock()
	if r != nil {
		r.cancel()
	}
}

// AnswerCap answers the spending cap's question (SPEC §14.9): go on with
// a raised cap, or stop.
func (a *AI) AnswerCap(goOn bool) {
	rs, err := a.s.current()
	if err != nil {
		return
	}
	rs.aiMu.Lock()
	r := rs.ai
	rs.aiMu.Unlock()
	if r == nil {
		return
	}
	select {
	case r.answer <- goOn:
	default:
	}
}

// Badge is a token's AI status for the editor (SPEC §14.4).
type Badge struct {
	Lang     string    `json:"lang"`
	NS       string    `json:"ns"`
	Path     string    `json:"path"`
	Kind     ai.Kind   `json:"kind"`
	Status   ai.Status `json:"status"`
	Severity string    `json:"severity"`
	Reason   string    `json:"reason"`
	Error    string    `json:"error"`
}

// badges lists the AI statuses of the project's tokens.
func badges(sess config.SessionState) []Badge {
	out := make([]Badge, 0, len(sess.AI))
	for _, h := range sess.AI {
		b := Badge{Lang: h.Ref.Lang, NS: h.Ref.NS, Path: h.Ref.Path, Kind: h.Kind, Status: h.Status, Error: h.Error}
		if h.Verdict != nil {
			b.Severity, b.Reason = h.Verdict.Severity, h.Verdict.Reason
		}
		out = append(out, b)
	}
	return out
}

// rejectedProblems are the "Reviewer rejected" entries of the problems
// panel (SPEC §13): tokens the reviewer rejected that still have the
// value it judged.
func rejectedProblems(m *snapshot.Model, sess config.SessionState) []validate.Problem {
	var out []validate.Problem
	for _, h := range sess.AI {
		if h.Status != ai.Rejected {
			continue
		}
		f := m.File(h.Ref.Lang, h.Ref.NS)
		if f == nil {
			continue
		}
		p := i18n.ParseID(h.Ref.Path)
		if v := strPtr(snapshot.LeafAt(f.Tree, p)); v == nil || *v != h.Value {
			continue
		}
		reason := ""
		if h.Verdict != nil {
			reason = h.Verdict.Reason
		}
		out = append(out, validate.Rejected(h.Ref.Lang, h.Ref.NS, f.Rel, p, reason))
	}
	return out
}

// History returns a token's AI history for the history modal (SPEC
// §14.5).
func (a *AI) History(lang, ns, path string) (ai.TokenHistory, error) {
	var h ai.TokenHistory
	err := a.s.withRepo(func(rs *repoSession) error {
		var ok bool
		h, ok = a.s.app.Editor.loadUI(rs).AIHistory(ai.Ref{Lang: lang, NS: ns, Path: path})
		if !ok {
			return fmt.Errorf("%s has no AI history", i18n.ParseID(path).Dotted())
		}
		return nil
	})
	return h, err
}

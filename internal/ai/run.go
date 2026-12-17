package ai

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
)

// Backoff is the wait before each retry of a failed request (SPEC
// §14.10): three retries.
var Backoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// CreditBackoff replaces Backoff after ErrCreditsHeld: the requests holding
// the credits need longer to settle than a network blip (SPEC §14.10).
var CreditBackoff = []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second}

// DefaultMaxTokens is the output cap sent when a role sets none, lowered to
// the model's own limit. Without a cap OpenRouter holds credits for the
// model's whole output limit before every request, which can refuse a
// request on a balance that easily covers it (SPEC §14.2).
const DefaultMaxTokens = 32768

// ErrStopped is a run the user stopped at the spending cap.
var ErrStopped = errors.New("the run was stopped at the spending cap")

// Result is a token a chunk finished with.
type Result struct {
	Ref Ref
	// Value is the translation to write; nil writes nothing (a review, or
	// a token that failed).
	Value   *string
	History TokenHistory
}

// LanguageProgress is one language's bar (SPEC §14.8).
type LanguageProgress struct {
	Lang       string `json:"lang"`
	Name       string `json:"name"`
	Tokens     int    `json:"tokens"`
	Done       int    `json:"done"`
	Chunks     int    `json:"chunks"`
	ChunksDone int    `json:"chunksDone"`
}

// CapInfo is what the run asks about when it reaches the spending cap
// (SPEC §14.9).
type CapInfo struct {
	Spent float64 `json:"spent"`
	Cap   float64 `json:"cap"`
	// Left is the share of tokens not finished yet, 0–1.
	Left float64 `json:"left"`
	// Rest is a new estimate for what is left.
	Rest Estimate `json:"rest"`
}

// Progress is the state of a run (SPEC §14.8).
type Progress struct {
	Kind      Kind               `json:"kind"`
	Languages []LanguageProgress `json:"languages"`
	// Lang is the language being worked on.
	Lang string `json:"lang"`
	// Phase is "translating" or "reviewing".
	Phase     string  `json:"phase"`
	Model     string  `json:"model"`
	Round     int     `json:"round"`
	MaxRounds int     `json:"maxRounds"`
	Tokens    int     `json:"tokens"`
	Done      int     `json:"done"`
	Cost      float64 `json:"cost"`
	// CostKnown is false when some request's cost could not be worked
	// out, so Cost is a lower bound.
	CostKnown bool `json:"costKnown"`
	// Paused is set while the run waits at the spending cap.
	Paused *CapInfo `json:"paused"`
	// Counts by outcome.
	Passed   int `json:"passed"`
	Minor    int `json:"minor"`
	Rejected int `json:"rejected"`
	Failed   int `json:"failed"`
}

// Hooks connect a run to the app.
type Hooks struct {
	// Write gets each finished chunk at once (SPEC §14.7). An error stops
	// the run.
	Write func(ctx context.Context, lang string, results []Result) error
	// Progress gets the run's state after every request.
	Progress func(Progress)
	// Cap is asked at the spending cap whether to go on (SPEC §14.9). It
	// blocks until the user answers or ctx ends.
	Cap func(ctx context.Context, info CapInfo) (bool, error)
}

// Runner runs jobs.
type Runner struct {
	Client Client
	Prices Prices
	// Reasoning names the models that take a reasoning effort.
	Reasoning map[string]bool
	// MaxOutput is each model's output limit, when known.
	MaxOutput map[string]int64
	// Sleep waits d or until ctx ends; nil means a timer. Tests inject
	// one that returns at once (CLAUDE.md: a clock is injected).
	Sleep func(ctx context.Context, d time.Duration) error
	// Now stamps histories; nil means time.Now.
	Now func() time.Time
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // The caller checks for cancellation.
	case <-t.C:
		return nil
	}
}

// run is one job in progress.
type run struct {
	r   *Runner
	j   Job
	h   Hooks
	p   Progress
	cap float64
	// at locates the chunk being worked on, for the cap's new estimate.
	batch, chunk int
}

// Run runs j: languages one after another, chunks of a language in
// sequence, each chunk written through h.Write as soon as it is finished
// (SPEC §14.7). A model-level error, a write error, cancellation or a stop
// at the spending cap end the run early; what was written stays.
func (r *Runner) Run(ctx context.Context, j Job, h Hooks) (Progress, error) {
	if r.Sleep == nil {
		r.Sleep = sleep
	}
	if r.Now == nil {
		r.Now = time.Now
	}
	if h.Progress == nil {
		h.Progress = func(Progress) {}
	}
	j.Config = j.Config.Normalize()
	if j.Config.Reviewer.Model == "" || (j.Kind != Review && j.Config.Translator.Model == "") {
		return Progress{}, &ModelError{Reason: "no model is chosen; pick the translator and reviewer models in Settings → AI"}
	}
	ru := &run{r: r, j: j, h: h, cap: EstimateJob(j, r.Prices).Cap()}
	ru.p = Progress{Kind: j.Kind, MaxRounds: j.Config.MaxRounds, Tokens: j.Tokens(), CostKnown: true}
	if j.Kind == Review {
		ru.p.MaxRounds = 1
	}
	for _, b := range j.Batches {
		ru.p.Languages = append(ru.p.Languages, LanguageProgress{
			Lang: b.Lang.Code, Name: b.Lang.Name, Tokens: len(b.Items), Chunks: len(chunks(b.Items)),
		})
	}
	h.Progress(ru.p)
	for bi, b := range j.Batches {
		ru.p.Lang = b.Lang.Code
		for ci, c := range chunks(b.Items) {
			ru.batch, ru.chunk = bi, ci
			results, err := ru.runChunk(ctx, b.Lang, c)
			if len(results) > 0 {
				if werr := h.Write(ctx, b.Lang.Code, results); werr != nil {
					return ru.p, fmt.Errorf("write the translations of %s: %w", b.Lang.Code, werr)
				}
				ru.count(bi, results)
			}
			if err != nil {
				return ru.p, err
			}
			ru.p.Languages[bi].ChunksDone++
			h.Progress(ru.p)
		}
	}
	ru.p.Lang, ru.p.Phase, ru.p.Model = "", "", ""
	h.Progress(ru.p)
	return ru.p, nil
}

func (ru *run) count(bi int, results []Result) {
	for _, res := range results {
		ru.p.Done++
		ru.p.Languages[bi].Done++
		switch res.History.Status {
		case Passed:
			ru.p.Passed++
		case MinorIssues:
			ru.p.Minor++
		case Rejected:
			ru.p.Rejected++
		case Failed:
			ru.p.Failed++
		}
	}
}

// rest is the job from the current chunk on, for the cap's new estimate.
func (ru *run) rest() (Job, int) {
	j := ru.j
	j.Batches = nil
	n := 0
	for bi := ru.batch; bi < len(ru.j.Batches); bi++ {
		b := ru.j.Batches[bi]
		if bi == ru.batch {
			b.Items = b.Items[min(ru.chunk*ChunkSize, len(b.Items)):]
		}
		n += len(b.Items)
		j.Batches = append(j.Batches, b)
	}
	return j, n
}

// checkCap pauses at the spending cap and asks whether to go on.
func (ru *run) checkCap(ctx context.Context) error {
	if ru.p.Cost < ru.cap {
		return nil
	}
	rest, n := ru.rest()
	info := CapInfo{Spent: ru.p.Cost, Cap: ru.cap, Rest: EstimateJob(rest, ru.r.Prices)}
	if ru.p.Tokens > 0 {
		info.Left = float64(n) / float64(ru.p.Tokens)
	}
	if ru.h.Cap == nil {
		return ErrStopped
	}
	ru.p.Paused = &info
	ru.h.Progress(ru.p)
	goOn, err := ru.h.Cap(ctx, info)
	ru.p.Paused = nil
	ru.h.Progress(ru.p)
	if err != nil {
		return err
	}
	if !goOn {
		return ErrStopped
	}
	ru.cap = ru.p.Cost + info.Rest.Cap()
	if math.IsInf(ru.cap, 1) || info.Rest.Max == 0 {
		// Without a price the run cannot be capped again.
		ru.cap = math.Inf(1)
	}
	return nil
}

// cost fills in a call's cost from the model's price when OpenRouter did
// not report it, and adds it to the run.
func (ru *run) cost(model string, u Usage) Usage {
	if !u.CostKnown {
		if p, ok := ru.r.Prices[model]; ok {
			u.Cost = float64(u.PromptTokens)*p.Prompt + float64(u.CompletionTokens)*p.Completion
			u.CostKnown = true
		} else {
			ru.p.CostKnown = false
		}
	}
	ru.p.Cost += u.Cost
	return u
}

// call sends req, retrying API errors, invalid JSON and missing keys with
// backoff (SPEC §14.10). parse reads a response and lists the keys it
// lacks. After the last attempt the partial result stands and err says
// what went wrong; a ModelError or cancellation returns at once.
func (ru *run) call(ctx context.Context, req Request, parse func(content string) ([]string, error)) (Usage, error) {
	req.Reasoning = ru.r.Reasoning[req.Model]
	if req.Advanced.MaxTokens == nil {
		n := DefaultMaxTokens
		if m := ru.r.MaxOutput[req.Model]; m > 0 && m < int64(n) {
			n = int(m)
		}
		req.Advanced.MaxTokens = &n
	}
	var total Usage
	total.CostKnown = true
	var last error
	for attempt := 0; attempt <= len(Backoff); attempt++ {
		if attempt > 0 {
			wait := Backoff[attempt-1]
			if errors.Is(last, ErrCreditsHeld) {
				wait = CreditBackoff[attempt-1]
			}
			if err := ru.r.Sleep(ctx, wait); err != nil {
				return total, err
			}
		}
		if err := ru.checkCap(ctx); err != nil {
			return total, err
		}
		res, err := ru.r.Client.Complete(ctx, req)
		u := ru.cost(req.Model, res.Usage)
		total.PromptTokens += u.PromptTokens
		total.CompletionTokens += u.CompletionTokens
		total.Cost += u.Cost
		total.CostKnown = total.CostKnown && u.CostKnown
		ru.h.Progress(ru.p)
		switch {
		case ctx.Err() != nil:
			return total, ctx.Err() //nolint:wrapcheck // The caller checks for cancellation.
		case IsModelError(err):
			return total, err //nolint:wrapcheck // A ModelError names the model and stops the run as it is.
		case err != nil:
			last = err
			continue
		}
		missing, err := parse(res.Content)
		switch {
		case err != nil:
			last = err
		case len(missing) > 0:
			last = fmt.Errorf("%w: %d of the keys are missing", ErrInvalidResponse, len(missing))
		default:
			return total, nil
		}
	}
	return total, last
}

func (ru *run) stamp(h *TokenHistory) { h.At = ru.r.Now().UnixMilli() }

// runChunk runs one chunk of a language through the loop. Results come
// back for every token it finished, also when err ends the run.
func (ru *run) runChunk(ctx context.Context, lang Language, items []Item) ([]Result, error) {
	ps := make([]*pending, len(items))
	hist := make(map[*pending]*TokenHistory, len(items))
	for i, it := range items {
		p := &pending{item: it}
		if it.Current != nil {
			p.attempt = *it.Current
		}
		if ru.j.Kind == Fix {
			p.verdict = it.Feedback
		}
		ps[i] = p
		hist[p] = &TokenHistory{Ref: it.Ref, Kind: ru.j.Kind, Calls: []Call{}}
	}
	var results []Result
	finish := func(p *pending, st Status, value *string, errMsg string) {
		h := hist[p]
		h.Status, h.Verdict, h.Error = st, p.verdict, errMsg
		if value != nil {
			h.Value = *value
		}
		ru.stamp(h)
		results = append(results, Result{Ref: p.item.Ref, Value: value, History: *h})
	}

	if ru.j.Kind == Review {
		ru.p.Round = 1
		done, err := ru.review(ctx, lang, ps, hist, 1)
		for _, p := range ps {
			v, ok := done[p]
			switch {
			case !ok:
				if err != nil && (ctx.Err() != nil || IsModelError(err) || errors.Is(err, ErrStopped)) {
					continue
				}
				finish(p, Failed, nil, errText(err))
			case v.Pass:
				finish(p, Passed, nil, "")
			case v.Severity == Minor:
				finish(p, MinorIssues, nil, "")
			default:
				finish(p, Rejected, nil, "")
			}
		}
		return results, fatal(ctx, err)
	}

	active := ps
	for round := 1; round <= ru.j.Config.MaxRounds && len(active) > 0; round++ {
		ru.p.Round = round
		translated, err := ru.translate(ctx, lang, active, hist, round)
		if fatal(ctx, err) != nil {
			return results, fatal(ctx, err)
		}
		var toReview, next []*pending
		for _, p := range active {
			t, ok := translated[p]
			if !ok {
				finish(p, Failed, nil, errText(err))
				continue
			}
			p.attempt = t
			if msg := Check(p.item, t); msg != "" {
				p.verdict = &Verdict{Severity: Major, Reason: msg}
				hist[p].Calls = append(hist[p].Calls, Call{Role: RoleCheck, Round: round, Output: t, Verdict: p.verdict})
				next = append(next, p)
				continue
			}
			toReview = append(toReview, p)
		}
		verdicts, err := ru.review(ctx, lang, toReview, hist, round)
		if fatal(ctx, err) != nil {
			return results, fatal(ctx, err)
		}
		for _, p := range toReview {
			v, ok := verdicts[p]
			switch {
			case !ok:
				finish(p, Failed, nil, errText(err))
			case v.Pass:
				finish(p, Passed, &p.attempt, "")
			case v.Severity == Minor:
				finish(p, MinorIssues, &p.attempt, "")
			default:
				next = append(next, p)
			}
		}
		active = next
	}
	for _, p := range active {
		if p.attempt == "" && p.item.Source != "" {
			finish(p, Failed, nil, "Every translation was empty.")
			continue
		}
		finish(p, Rejected, &p.attempt, "")
	}
	return results, nil
}

func errText(err error) string {
	if err == nil {
		return "The model's response lacked this key."
	}
	return err.Error()
}

// fatal is err when it ends the run: cancellation, a model-level error or
// a stop at the cap. Other errors only fail the tokens concerned.
func fatal(ctx context.Context, err error) error {
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err() //nolint:wrapcheck // The caller checks for cancellation.
	case IsModelError(err), errors.Is(err, ErrStopped), errors.Is(err, context.Canceled):
		return err
	}
	return nil
}

func (ru *run) translate(ctx context.Context, lang Language, ps []*pending, hist map[*pending]*TokenHistory, round int) (map[*pending]string, error) {
	ru.p.Phase, ru.p.Model = "translating", ru.j.Config.Translator.Model
	ru.h.Progress(ru.p)
	req, ids := translateRequest(ru.j, lang, ps)
	var got map[string]string
	u, err := ru.call(ctx, req, func(content string) ([]string, error) {
		m, missing, err := parseTranslations(content, ids)
		if m != nil {
			got = m
		}
		return missing, err
	})
	out := map[*pending]string{}
	for i, p := range ps {
		c := Call{Role: RoleTranslator, Model: req.Model, Round: round, Input: itemInput(p, false), Usage: u, Keys: len(ps)}
		if t, ok := got[ids[i]]; ok {
			out[p] = t
			c.Output = t
		} else {
			c.Error = errText(err)
		}
		hist[p].Calls = append(hist[p].Calls, c)
	}
	return out, err
}

func (ru *run) review(ctx context.Context, lang Language, ps []*pending, hist map[*pending]*TokenHistory, round int) (map[*pending]Verdict, error) {
	out := map[*pending]Verdict{}
	if len(ps) == 0 {
		return out, nil
	}
	ru.p.Phase, ru.p.Model = "reviewing", ru.j.Config.Reviewer.Model
	ru.h.Progress(ru.p)
	req, ids := reviewRequest(ru.j, lang, ps)
	var got map[string]Verdict
	u, err := ru.call(ctx, req, func(content string) ([]string, error) {
		m, missing, err := parseVerdicts(content, ids)
		if m != nil {
			got = m
		}
		return missing, err
	})
	for i, p := range ps {
		c := Call{Role: RoleReviewer, Model: req.Model, Round: round, Input: itemInput(p, true), Usage: u, Keys: len(ps)}
		if v, ok := got[ids[i]]; ok {
			out[p] = v
			p.verdict = &v
			c.Verdict = &v
		} else {
			c.Error = errText(err)
		}
		hist[p].Calls = append(hist[p].Calls, c)
	}
	return out, err
}

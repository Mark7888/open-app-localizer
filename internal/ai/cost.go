package ai

import "math"

// CapFactor is the spending cap as a multiple of the maximum estimate
// (SPEC §14.9).
const CapFactor = 3

// Estimate is the expected cost of a run, as a range (SPEC §14.9): Min is
// one round (translate + review) for every token, Max is every round.
type Estimate struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
	// Known is false when a model's price is unknown: the range then
	// leaves that model out and the run has no spending cap.
	Known  bool `json:"known"`
	Tokens int  `json:"tokens"`
	// Requests is how many requests one round needs.
	Requests int `json:"requests"`
}

// Cap is the spending cap for e: CapFactor × the maximum, or +Inf when the
// price is not known.
func (e Estimate) Cap() float64 {
	if !e.Known {
		return math.Inf(1)
	}
	return CapFactor * e.Max
}

// Prices maps a model ID to its price.
type Prices map[string]Price

// approxTokens guesses a text's token count: about four bytes a token for
// most scripts, which overestimates rather than under for CJK.
func approxTokens(s string) float64 { return float64(len(s))/4 + 4 }

// outputPerItem guesses a translator's output for an item: about the size
// of the source, plus the JSON around it.
func outputPerItem(it Item) float64 { return approxTokens(it.Source)*1.3 + 8 }

// reviewOutputPerItem is a verdict with a short reason and, at worst, a
// suggested fix.
func reviewOutputPerItem(it Item) float64 { return 60 + approxTokens(it.Source) }

// EstimateJob works out the cost range of a job from its prompt sizes and
// the models' prices (SPEC §14.9).
func EstimateJob(j Job, prices Prices) Estimate {
	tp, tok := prices[j.Config.Translator.Model]
	rp, rok := prices[j.Config.Reviewer.Model]
	e := Estimate{Known: rok && (tok || j.Kind == Review), Tokens: j.Tokens()}
	var translate, review float64
	for _, b := range j.Batches {
		for _, c := range chunks(b.Items) {
			ps := make([]*pending, len(c))
			for i, it := range c {
				ps[i] = &pending{item: it}
				if it.Current != nil {
					ps[i].attempt = *it.Current
				}
				if j.Kind == Fix {
					ps[i].verdict = it.Feedback
				}
			}
			e.Requests++
			var tOut, rOut float64
			for _, it := range c {
				tOut += outputPerItem(it)
				rOut += reviewOutputPerItem(it)
			}
			if j.Kind != Review {
				req, _ := translateRequest(j, b.Lang, ps)
				translate += (approxTokens(req.System)+approxTokens(req.User))*tp.Prompt + tOut*tp.Completion
				e.Requests++
			}
			req, _ := reviewRequest(j, b.Lang, ps)
			// The translations arrive in the review prompt.
			review += (approxTokens(req.System)+approxTokens(req.User)+tOut)*rp.Prompt + rOut*rp.Completion
		}
	}
	round := translate + review
	e.Min = round
	e.Max = round
	if j.Kind != Review {
		e.Max = round * float64(j.Config.MaxRounds)
	}
	return e
}

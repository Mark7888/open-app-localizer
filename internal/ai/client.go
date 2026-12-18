package ai

import (
	"context"
	"errors"
	"fmt"
)

// Schema is a structured-output JSON schema a response must follow (SPEC
// §14.7).
type Schema struct {
	// Name is the schema's name: letters, digits, '_' and '-'.
	Name string
	// Body is the JSON schema itself.
	Body map[string]any
}

// Request is one chat completion.
type Request struct {
	Model    string
	Advanced Advanced
	// Reasoning is whether the model supports a reasoning effort; the
	// effort is only sent when it does.
	Reasoning bool
	System    string
	User      string
	Schema    Schema
}

// Usage is what one request used and cost.
type Usage struct {
	PromptTokens     int64 `json:"promptTokens"`
	CompletionTokens int64 `json:"completionTokens"`
	// Cost is in US dollars; CostKnown is false when OpenRouter did not
	// report it and no price was known to work it out.
	Cost      float64 `json:"cost"`
	CostKnown bool    `json:"costKnown"`
}

// Response is a completion's text (the JSON the schema asked for) and its
// usage.
type Response struct {
	Content string
	Usage   Usage
}

// Model is a model of OpenRouter's list (SPEC §14.2).
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// PromptPrice and CompletionPrice are US dollars per million tokens;
	// negative when OpenRouter gives no price.
	PromptPrice     float64 `json:"promptPrice"`
	CompletionPrice float64 `json:"completionPrice"`
	ContextLength   int64   `json:"contextLength"`
	// Reasoning is whether the model takes a reasoning effort.
	Reasoning bool `json:"reasoning"`
	// MaxOutput is the most output tokens the model's top provider
	// returns; 0 when OpenRouter does not say.
	MaxOutput int64 `json:"maxOutput"`
}

// Price is a model's price per token, in US dollars.
type Price struct {
	Prompt     float64
	Completion float64
}

// Price returns the model's per-token price; ok is false when it has none.
func (m Model) Price() (Price, bool) {
	if m.PromptPrice < 0 || m.CompletionPrice < 0 {
		return Price{}, false
	}
	return Price{Prompt: m.PromptPrice / 1e6, Completion: m.CompletionPrice / 1e6}, true
}

// Client is the part of OpenRouter OAL uses.
type Client interface {
	// Complete runs one chat completion with structured output.
	Complete(ctx context.Context, req Request) (Response, error)
	// Models lists the models that support structured output.
	Models(ctx context.Context) ([]Model, error)
	// CheckKey checks the API key with a call that costs nothing (SPEC
	// §5).
	CheckKey(ctx context.Context) error
}

// ErrInvalidResponse is a response that is not the JSON the schema asked
// for, or lacks keys; it is retried (SPEC §14.10).
var ErrInvalidResponse = errors.New("the model's response is not valid")

// ErrCreditsHeld is OpenRouter's 402 for credits held by requests still in
// progress: the balance may be enough once they settle, so it is retried
// with CreditBackoff instead of stopping the run (SPEC §14.10).
var ErrCreditsHeld = errors.New("OpenRouter is holding credits for requests still in progress")

// ModelError is an error that retrying will not fix: the model does not
// exist or rejects the request, the key is wrong, or there are no credits
// (but not ErrCreditsHeld).
// It stops the run with a visible error naming the model (SPEC §14.2).
type ModelError struct {
	Model string
	// Status is the HTTP status, 0 when unknown.
	Status int
	Reason string
}

func (e *ModelError) Error() string {
	if e.Model == "" {
		return "OpenRouter: " + e.Reason
	}
	return fmt.Sprintf("model %s: %s", e.Model, e.Reason)
}

// IsModelError reports whether err stops a run.
func IsModelError(err error) bool {
	var me *ModelError
	return errors.As(err, &me)
}

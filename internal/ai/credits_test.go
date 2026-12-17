package ai

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/OpenRouterTeam/go-sdk/models/components"
	"github.com/OpenRouterTeam/go-sdk/models/sdkerrors"
)

func TestClassifyPaymentRequired(t *testing.T) {
	t.Parallel()
	tests := []struct {
		msg      string
		held     bool
		modelErr bool
	}{
		{"This request would exceed your available credits given your current in-flight requests. Retry after in-flight requests settle, or add credits.", true, false},
		{"Insufficient credits. Add more using https://openrouter.ai/credits", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.msg, func(t *testing.T) {
			t.Parallel()
			err := classify("g/model", &sdkerrors.PaymentRequiredResponseError{
				Error_: components.PaymentRequiredResponseErrorData{Code: 402, Message: tt.msg},
			})
			if got := errors.Is(err, ErrCreditsHeld); got != tt.held {
				t.Errorf("errors.Is(%v, ErrCreditsHeld) = %v, want %v", err, got, tt.held)
			}
			if got := IsModelError(err); got != tt.modelErr {
				t.Errorf("IsModelError(%v) = %v, want %v", err, got, tt.modelErr)
			}
		})
	}
}

func TestRunCreditsHeldRetries(t *testing.T) {
	t.Parallel()
	f := &fakeClient{}
	f.fn = func(n int, req Request, its []promptItem) (Response, error) {
		if n <= 2 {
			return Response{}, fmt.Errorf("%w (retry after in-flight requests settle)", ErrCreditsHeld)
		}
		return scripted(func(promptItem) string { return "Hallo {{name}}" }, pass)(n, req, its)
	}
	var w []time.Duration
	sleep := func(_ context.Context, d time.Duration) error { w = append(w, d); return nil }
	p, err := (&Runner{Client: f, Sleep: sleep}).Run(context.Background(),
		job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 2)}), (&recorder{}).hooks())
	if err != nil || p.Passed != 2 {
		t.Fatalf("Run = %+v, %v; want 2 passed", p, err)
	}
	if want := fmt.Sprint(CreditBackoff[:2]); fmt.Sprint(w) != want {
		t.Errorf("waits = %v, want %v", w, want)
	}
}

func TestRunDefaultMaxTokens(t *testing.T) {
	t.Parallel()
	ptr := func(n int) *int { return &n }
	tests := []struct {
		name      string
		set       *int
		maxOutput map[string]int64
		want      int
	}{
		{"unset uses the default", nil, nil, DefaultMaxTokens},
		{"unset is lowered to the model's limit", nil, map[string]int64{"t/model": 8192, "r/model": 8192}, 8192},
		{"a larger model limit keeps the default", nil, map[string]int64{"t/model": 65536, "r/model": 65536}, DefaultMaxTokens},
		{"a set value is kept", ptr(100000), map[string]int64{"t/model": 8192, "r/model": 8192}, 100000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := &fakeClient{fn: scripted(func(promptItem) string { return "Hallo {{name}}" }, pass)}
			j := job(Translate, Batch{Lang: Language{Code: "de"}, Items: items("de", 1)})
			j.Config.Translator.Advanced.MaxTokens = tt.set
			j.Config.Reviewer.Advanced.MaxTokens = tt.set
			if _, err := (&Runner{Client: f, Sleep: noSleep, MaxOutput: tt.maxOutput}).Run(context.Background(), j, (&recorder{}).hooks()); err != nil {
				t.Fatalf("Run: %v", err)
			}
			for _, r := range f.reqs {
				if r.Advanced.MaxTokens == nil || *r.Advanced.MaxTokens != tt.want {
					t.Errorf("%s max tokens = %v, want %d", r.Schema.Name, r.Advanced.MaxTokens, tt.want)
				}
			}
		})
	}
}

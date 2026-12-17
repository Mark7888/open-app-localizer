package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	openrouter "github.com/OpenRouterTeam/go-sdk"
	"github.com/OpenRouterTeam/go-sdk/models/components"
	"github.com/OpenRouterTeam/go-sdk/models/operations"
	"github.com/OpenRouterTeam/go-sdk/models/sdkerrors"
	"github.com/OpenRouterTeam/go-sdk/optionalnullable"
	"github.com/OpenRouterTeam/go-sdk/retry"
)

// appURL and appTitle identify OAL to OpenRouter (its app attribution
// headers). They name the app, never the user.
const (
	appURL   = "https://mark7888.github.io/open-app-localizer/"
	appTitle = "Open App Localizer"
)

// requestTimeout bounds one completion; a chunk of 50 keys with a slow
// reasoning model can take minutes.
const requestTimeout = 5 * time.Minute

// OpenRouter is Client over OpenRouter's Go SDK.
type OpenRouter struct {
	sdk *openrouter.OpenRouter
}

// NewOpenRouter returns a client using key. The SDK's own retries are off:
// the loop retries with its own backoff (SPEC §14.10).
func NewOpenRouter(key string) *OpenRouter {
	return &OpenRouter{sdk: openrouter.New(
		openrouter.WithSecurity(key),
		openrouter.WithHTTPReferer(appURL),
		openrouter.WithXTitle(appTitle),
		openrouter.WithRetryConfig(retry.Config{Strategy: "none"}),
		openrouter.WithTimeout(requestTimeout),
	)}
}

// Complete implements Client.
func (o *OpenRouter) Complete(ctx context.Context, req Request) (Response, error) {
	res, err := o.sdk.Chat.Send(ctx, chatRequest(req), nil)
	if err != nil {
		return Response{}, classify(req.Model, err)
	}
	if res == nil || res.ChatResult == nil {
		return Response{}, fmt.Errorf("%w: no completion in the response", ErrInvalidResponse)
	}
	r := res.ChatResult
	out := Response{}
	if u := r.Usage; u != nil {
		out.Usage.PromptTokens, out.Usage.CompletionTokens = u.PromptTokens, u.CompletionTokens
		if c, ok := u.Cost.GetOrZero(); ok {
			out.Usage.Cost, out.Usage.CostKnown = c, true
		}
	}
	if len(r.Choices) == 0 {
		return out, fmt.Errorf("%w: no choices in the response", ErrInvalidResponse)
	}
	msg := r.Choices[0].Message
	if refusal, ok := msg.Refusal.GetOrZero(); ok && refusal != "" {
		return out, fmt.Errorf("%w: the model refused: %s", ErrInvalidResponse, refusal)
	}
	content, ok := msg.Content.GetOrZero()
	switch {
	case !ok:
	case content.Str != nil:
		out.Content = *content.Str
	default:
		var b strings.Builder
		for _, it := range content.ArrayOfChatContentItems {
			if it.ChatContentText != nil {
				b.WriteString(it.ChatContentText.Text)
			}
		}
		out.Content = b.String()
	}
	if strings.TrimSpace(out.Content) == "" {
		return out, fmt.Errorf("%w: the response is empty", ErrInvalidResponse)
	}
	return out, nil
}

func chatRequest(req Request) components.ChatRequest {
	a := req.Advanced
	model := req.Model
	strict := true
	desc := "The answer, as JSON."
	cr := components.ChatRequest{
		Model: &model,
		Messages: []components.ChatMessages{
			components.CreateChatMessagesSystem(components.ChatSystemMessage{
				Role:    components.ChatSystemMessageRoleSystem,
				Content: components.CreateChatSystemMessageContentStr(req.System),
			}),
			components.CreateChatMessagesUser(components.ChatUserMessage{
				Role:    components.ChatUserMessageRoleUser,
				Content: components.CreateChatUserMessageContentStr(req.User),
			}),
		},
		ResponseFormat: new(components.CreateResponseFormatJSONSchema(components.ChatFormatJSONSchemaConfig{
			Type: components.ChatFormatJSONSchemaConfigTypeJSONSchema,
			JSONSchema: components.ChatJSONSchemaConfig{
				Name: req.Schema.Name, Description: &desc, Schema: req.Schema.Body,
				Strict: optionalnullable.From(&strict),
			},
		})),
	}
	if a.Temperature != nil {
		cr.Temperature = optionalnullable.From(a.Temperature)
	}
	if a.MaxTokens != nil {
		n := int64(*a.MaxTokens)
		cr.MaxTokens = optionalnullable.From(&n)
	}
	if req.Reasoning && a.ReasoningEffort != "" {
		e := components.ChatRequestEffort(a.ReasoningEffort)
		cr.Reasoning = &components.ChatRequestReasoning{Effort: optionalnullable.From(&e)}
	}
	cr.Provider = optionalnullable.From(new(provider(a.Provider)))
	return cr
}

// provider builds the routing preferences. Providers must support every
// parameter sent, so a provider that would ignore the JSON schema is never
// chosen.
func provider(p Provider) components.ProviderPreferences {
	require := true
	pp := components.ProviderPreferences{RequireParameters: optionalnullable.From(&require)}
	if len(p.Order) > 0 {
		order := make([]components.ProviderPreferencesOrder, 0, len(p.Order))
		for _, s := range p.Order {
			order = append(order, components.CreateProviderPreferencesOrderStr(s))
		}
		pp.Order = optionalnullable.From(&order)
	}
	if p.AllowFallbacks != nil {
		pp.AllowFallbacks = optionalnullable.From(p.AllowFallbacks)
	}
	if p.Sort != "" {
		s := components.CreateProviderPreferencesSortProviderSort(components.ProviderSort(p.Sort))
		pp.Sort = optionalnullable.From(&s)
	}
	if p.DenyDataCollection {
		d := components.DataCollection("deny")
		pp.DataCollection = optionalnullable.From(&d)
	}
	return pp
}

// Models implements Client: every model whose parameters include
// structured outputs, sorted by name.
func (o *OpenRouter) Models(ctx context.Context) ([]Model, error) {
	params := string(components.ParameterStructuredOutputs)
	res, err := o.sdk.Models.List(ctx, &operations.GetModelsRequest{SupportedParameters: &params})
	if err != nil {
		return nil, classify("", err)
	}
	var out []Model
	for res != nil {
		for _, m := range res.Result.Data {
			if !slices.Contains(m.SupportedParameters, components.ParameterStructuredOutputs) {
				continue
			}
			out = append(out, Model{
				ID: m.ID, Name: m.Name,
				PromptPrice:     perMillion(m.Pricing.Prompt),
				CompletionPrice: perMillion(m.Pricing.Completion),
				ContextLength:   deref(m.ContextLength),
				Reasoning:       slices.Contains(m.SupportedParameters, components.ParameterReasoning),
				MaxOutput:       maxOutput(m.TopProvider.MaxCompletionTokens.GetOrZero()),
			})
		}
		if res.Next == nil || len(res.Result.Data) == 0 {
			break
		}
		if res, err = res.Next(); err != nil {
			return nil, classify("", err)
		}
	}
	slices.SortFunc(out, func(a, b Model) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// CheckKey implements Client with GET /key, which reads the key's metadata
// and costs nothing (SPEC §5).
func (o *OpenRouter) CheckKey(ctx context.Context) error {
	if _, err := o.sdk.APIKeys.GetCurrentKeyMetadata(ctx); err != nil {
		return classify("", err)
	}
	return nil
}

func maxOutput(n int64, ok bool) int64 {
	if !ok || n < 0 {
		return 0
	}
	return n
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// perMillion turns OpenRouter's per-token price string into dollars per
// million tokens; -1 when there is none.
func perMillion(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 {
		return -1
	}
	return v * 1e6
}

// classify turns an SDK error into a ModelError when retrying cannot help,
// and otherwise wraps it with its HTTP status.
func classify(model string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err //nolint:wrapcheck // The caller checks for cancellation.
	}
	status, msg := statusOf(err)
	switch status {
	case http.StatusUnauthorized:
		return &ModelError{Status: status, Reason: "the API key is not valid (" + msg + ")"}
	case http.StatusPaymentRequired:
		if creditsHeld(msg) {
			return fmt.Errorf("%w (%s)", ErrCreditsHeld, msg)
		}
		return &ModelError{Model: model, Status: status, Reason: "there are not enough credits on the OpenRouter account (" + msg + ")"}
	case http.StatusForbidden:
		return &ModelError{Model: model, Status: status, Reason: "the request was refused (" + msg + ")"}
	case http.StatusNotFound:
		return &ModelError{Model: model, Status: status, Reason: "the model was not found or no provider can serve it (" + msg + ")"}
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusRequestEntityTooLarge:
		return &ModelError{Model: model, Status: status, Reason: "the model rejected the request (" + msg + ")"}
	case 0:
		return fmt.Errorf("call OpenRouter: %w", err)
	}
	return fmt.Errorf("call OpenRouter: HTTP %d: %s", status, msg)
}

// creditsHeld reports whether a 402's message says the credits are only
// held by requests in flight, which OpenRouter asks clients to retry.
func creditsHeld(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "in-flight") || strings.Contains(m, "in flight")
}

func as[T error](err error) (T, bool) {
	var t T
	ok := errors.As(err, &t)
	return t, ok
}

// statusOf finds the HTTP status and OpenRouter's message in an SDK error.
func statusOf(err error) (int, string) {
	if e, ok := as[*sdkerrors.BadRequestResponseError](err); ok {
		return http.StatusBadRequest, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.UnauthorizedResponseError](err); ok {
		return http.StatusUnauthorized, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.PaymentRequiredResponseError](err); ok {
		return http.StatusPaymentRequired, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.ForbiddenResponseError](err); ok {
		return http.StatusForbidden, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.NotFoundResponseError](err); ok {
		return http.StatusNotFound, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.RequestTimeoutResponseError](err); ok {
		return http.StatusRequestTimeout, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.PayloadTooLargeResponseError](err); ok {
		return http.StatusRequestEntityTooLarge, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.UnprocessableEntityResponseError](err); ok {
		return http.StatusUnprocessableEntity, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.TooManyRequestsResponseError](err); ok {
		return http.StatusTooManyRequests, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.InternalServerResponseError](err); ok {
		return http.StatusInternalServerError, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.BadGatewayResponseError](err); ok {
		return http.StatusBadGateway, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.ServiceUnavailableResponseError](err); ok {
		return http.StatusServiceUnavailable, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.EdgeNetworkTimeoutResponseError](err); ok {
		return 524, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.ProviderOverloadedResponseError](err); ok {
		return 529, e.Error_.Message
	}
	if e, ok := as[*sdkerrors.APIError](err); ok {
		return e.StatusCode, e.Message
	}
	return 0, ""
}

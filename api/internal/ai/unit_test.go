package ai

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genai"
)

func TestClassifyStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		status    int
		kind      error
		retryable bool
	}{
		{http.StatusBadRequest, ErrBadRequest, false},
		{http.StatusUnauthorized, ErrAuth, false},
		{http.StatusForbidden, ErrAuth, false},
		{http.StatusNotFound, ErrBadRequest, false},
		{http.StatusRequestTimeout, ErrTimeout, true},
		{http.StatusConflict, ErrBadRequest, false},
		{http.StatusRequestEntityTooLarge, ErrContextTooLarge, false},
		{http.StatusUnprocessableEntity, ErrBadRequest, false},
		{http.StatusTooManyRequests, ErrRateLimited, true},
		{http.StatusInternalServerError, ErrUnavailable, true},
		{http.StatusBadGateway, ErrUnavailable, true},
		{529, ErrUnavailable, true},
	}
	for _, tc := range cases {
		e := classifyStatus("p", tc.status, 3*time.Second)
		assert.ErrorIs(t, e, tc.kind, "status %d", tc.status)
		assert.Equal(t, tc.retryable, e.Retryable, "status %d", tc.status)
		assert.Equal(t, tc.status, e.Status)
		assert.Equal(t, 3*time.Second, e.RetryAfter)
	}
}

func TestErrorMessage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  *Error
		want string
	}{
		{"kind only", &Error{Kind: ErrAuth, Provider: "claude"}, "ai: claude: authentication failed"},
		{"with status", &Error{Kind: ErrRateLimited, Provider: "gemini", Status: 429}, "ai: gemini: rate limited (status 429)"},
		{"with detail", &Error{Kind: ErrInvalidResponse, Provider: "claude", Detail: "empty response"}, "ai: claude: invalid provider response: empty response"},
		{"one attempt", &Error{Kind: ErrTimeout, Provider: "claude", Attempts: 1}, "ai: claude: timeout"},
		{"many attempts", &Error{Kind: ErrTimeout, Provider: "claude", Attempts: 3}, "ai: claude: timeout after 3 attempts"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, tc.err.Error(), tc.name)
	}
}

func TestStopMapping(t *testing.T) {
	t.Parallel()
	claude := map[anthropic.StopReason]StopReason{
		anthropic.StopReasonEndTurn:                    StopEndTurn,
		anthropic.StopReasonStopSequence:               StopEndTurn,
		anthropic.StopReasonToolUse:                    StopToolUse,
		anthropic.StopReasonMaxTokens:                  StopMaxTokens,
		anthropic.StopReasonModelContextWindowExceeded: StopMaxTokens,
		anthropic.StopReasonRefusal:                    StopRefusal,
		anthropic.StopReasonPauseTurn:                  StopOther,
	}
	for in, want := range claude {
		assert.Equal(t, want, claudeStop(in), string(in))
	}

	gemini := []struct {
		reason   genai.FinishReason
		hasCalls bool
		want     StopReason
	}{
		{genai.FinishReasonStop, false, StopEndTurn},
		{genai.FinishReasonStop, true, StopToolUse},
		{genai.FinishReasonUnspecified, true, StopToolUse},
		{genai.FinishReasonUnspecified, false, StopEndTurn},
		{genai.FinishReasonMaxTokens, false, StopMaxTokens},
		{genai.FinishReasonSafety, false, StopRefusal},
		{genai.FinishReasonBlocklist, false, StopRefusal},
		{genai.FinishReasonProhibitedContent, false, StopRefusal},
		{genai.FinishReasonSPII, false, StopRefusal},
		{genai.FinishReasonRecitation, false, StopRefusal},
		{genai.FinishReasonOther, false, StopOther},
		{genai.FinishReasonLanguage, true, StopOther},
	}
	for _, tc := range gemini {
		assert.Equal(t, tc.want, geminiStop(tc.reason, tc.hasCalls), "%s calls=%v", tc.reason, tc.hasCalls)
	}
}

func TestRawErrorsStayRaw(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	assert.Same(t, boom, claudeError(boom))
	assert.Same(t, boom, geminiError(boom))

	var ce *Error
	require.ErrorAs(t, geminiError(genai.APIError{Code: 429}), &ce)
	assert.ErrorIs(t, ce, ErrRateLimited)
	assert.Equal(t, ProviderGemini, ce.Provider)

	require.ErrorAs(t, claudeError(&anthropic.Error{StatusCode: 401}), &ce)
	assert.ErrorIs(t, ce, ErrAuth)
	assert.Equal(t, ProviderClaude, ce.Provider)
	assert.Zero(t, ce.RetryAfter)
}

func TestRetryAfterSeconds(t *testing.T) {
	t.Parallel()
	cases := map[string]time.Duration{
		"":    0,
		"2":   2 * time.Second,
		"0":   0,
		"-5":  0,
		"abc": 0,
		"1.5": 0,
	}
	for in, want := range cases {
		assert.Equal(t, want, retryAfterSeconds(in), "%q", in)
	}
}

func TestBackoff(t *testing.T) {
	t.Parallel()
	g := &guarded{cfg: Config{RetryBaseDelay: 100 * time.Millisecond, RetryMaxDelay: time.Second}}
	cases := []struct {
		attempt    int
		retryAfter time.Duration
		want       time.Duration
	}{
		{1, 0, 100 * time.Millisecond},
		{2, 0, 200 * time.Millisecond},
		{3, 0, 400 * time.Millisecond},
		{5, 0, time.Second}, // 1.6s limitado
		{1, 500 * time.Millisecond, 500 * time.Millisecond},
		{3, 150 * time.Millisecond, 400 * time.Millisecond}, // retry-after menor que o exponencial
		{1, time.Hour, time.Second},                         // retry-after limitado
		{80, 0, time.Second},                                // estouro do deslocamento
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, g.backoff(tc.attempt, tc.retryAfter), "attempt %d retry-after %v", tc.attempt, tc.retryAfter)
	}
}

func TestStateRoundTrip(t *testing.T) {
	t.Parallel()
	raw := encodeState("claude", []string{"a", "b"})
	require.NotEmpty(t, raw)

	var got []string
	assert.True(t, decodeState("claude", raw, &got))
	assert.Equal(t, []string{"a", "b"}, got)

	var other []string
	assert.False(t, decodeState("gemini", raw, &other), "outro provedor")
	assert.Empty(t, other)
	assert.False(t, decodeState("claude", nil, &other), "sem estado")
	assert.False(t, decodeState("claude", []byte("não é json"), &other), "estado ilegível")
	assert.False(t, decodeState("claude", encodeState("claude", "texto"), &other), "formato diferente")
	assert.Nil(t, encodeState("claude", func() {}), "dado não serializável")
}

func TestJSONObjectHelpers(t *testing.T) {
	t.Parallel()
	valid := []string{``, `  `, `{}`, ` {"a":1} `, `{"a":{"b":[1]}}`}
	for _, in := range valid {
		assert.True(t, isJSONObject(json.RawMessage(in)), "%q", in)
	}
	invalid := []string{`[]`, `"x"`, `1`, `null`, `{`, `{"a":}`, `true`}
	for _, in := range invalid {
		assert.False(t, isJSONObject(json.RawMessage(in)), "%q", in)
	}
	assert.JSONEq(t, `{}`, string(objectOrEmpty(nil)))
	assert.JSONEq(t, `{}`, string(objectOrEmpty(json.RawMessage("  "))))
	assert.JSONEq(t, `{"a":1}`, string(objectOrEmpty(json.RawMessage(`{"a":1}`))))
}

func TestToolNamePattern(t *testing.T) {
	t.Parallel()
	good := []string{"a", "find_slots", "_x", "Book-Slot", "a1", "abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabcdefghijkl"}
	for _, n := range good {
		assert.True(t, toolNameRE.MatchString(n), n)
	}
	bad := []string{"", "1abc", "-a", "a b", "a.b", "a:b", "ação", "abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabcdefghijklm"}
	for _, n := range bad {
		assert.False(t, toolNameRE.MatchString(n), n)
	}
}

func TestRequestValidate(t *testing.T) {
	t.Parallel()
	user := Message{Role: RoleUser, Text: "oi"}
	call := ToolCall{ID: "c1", Name: "find_slots", Arguments: json.RawMessage(`{}`)}
	asst := Message{Role: RoleAssistant, ToolCalls: []ToolCall{call}}
	res := Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "c1", Content: "[]"}}}

	cases := []struct {
		name string
		req  Request
		ok   bool
	}{
		{"user only", Request{Messages: []Message{user}}, true},
		{"full tool round", Request{Messages: []Message{user, asst, res}}, true},
		{"assistant with text then user", Request{Messages: []Message{user, {Role: RoleAssistant, Text: "a"}, user}}, true},
		{"consecutive users", Request{Messages: []Message{user, user}}, true},
		{"negative max output", Request{Messages: []Message{user}, MaxOutputTokens: -1}, false},
		{"empty user text", Request{Messages: []Message{{Role: RoleUser}}}, false},
		{"user with calls", Request{Messages: []Message{{Role: RoleUser, Text: "x", ToolCalls: []ToolCall{call}}}}, false},
		{"user with results", Request{Messages: []Message{{Role: RoleUser, Text: "x", ToolResults: res.ToolResults}}}, false},
		{"empty assistant", Request{Messages: []Message{user, {Role: RoleAssistant}, user}}, false},
		{"assistant with results", Request{Messages: []Message{user, {Role: RoleAssistant, Text: "a", ToolResults: res.ToolResults}, user}}, false},
		{"ends with assistant", Request{Messages: []Message{user, {Role: RoleAssistant, Text: "a"}}}, false},
		{"call without id", Request{Messages: []Message{user, {Role: RoleAssistant, ToolCalls: []ToolCall{{Name: "x"}}}, res}}, false},
		{"call bad name", Request{Messages: []Message{user, {Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c1", Name: "1 x"}}}, res}}, false},
		{"call bad args", Request{Messages: []Message{user, {Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c1", Name: "x", Arguments: json.RawMessage(`[]`)}}}, res}}, false},
		{"duplicated call id", Request{Messages: []Message{user, asst, res, user, asst, res}}, false},
		{"tool message empty", Request{Messages: []Message{user, asst, {Role: RoleTool}}}, false},
		{"tool message with text", Request{Messages: []Message{user, asst, {Role: RoleTool, Text: "x", ToolResults: res.ToolResults}}}, false},
		{"tool message with calls", Request{Messages: []Message{user, asst, {Role: RoleTool, ToolCalls: []ToolCall{call}, ToolResults: res.ToolResults}}}, false},
		{"result empty content", Request{Messages: []Message{user, asst, {Role: RoleTool, ToolResults: []ToolResult{{CallID: "c1"}}}}}, false},
		{"result answered twice", Request{Messages: []Message{user, asst, res, res}}, false},
		{"result unknown", Request{Messages: []Message{user, asst, {Role: RoleTool, ToolResults: []ToolResult{{CallID: "zz", Content: "x"}}}}}, false},
		{"unanswered at end", Request{Messages: []Message{user, asst}}, false},
		{"unknown role", Request{Messages: []Message{{Role: "system", Text: "x"}}}, false},
	}
	for _, tc := range cases {
		err := tc.req.validate()
		if tc.ok {
			assert.NoError(t, err, tc.name)
		} else {
			assert.Error(t, err, tc.name)
		}
	}

	t.Run("tools", func(t *testing.T) {
		t.Parallel()
		def := func(name, desc, schema string) []ToolDefinition {
			return []ToolDefinition{{Name: name, Description: desc, Schema: json.RawMessage(schema)}}
		}
		assert.NoError(t, validateTools(def("ok", "d", "")))
		assert.NoError(t, validateTools(def("ok", "d", `{"type":"object"}`)))
		assert.NoError(t, validateTools(def("ok", "d", `{"properties":{}}`)))
		assert.Error(t, validateTools(def("ok", "", "")), "sem descrição")
		assert.Error(t, validateTools(def("ok", "d", `{"type":"array"}`)))
		assert.Error(t, validateTools(def("ok", "d", `{`)))
		assert.Error(t, validateTools(def("1x", "d", "")))
		assert.Error(t, validateTools(append(def("a", "d", ""), def("a", "d", "")...)))
	})
}

func TestInputSize(t *testing.T) {
	t.Parallel()
	req := Request{
		System: "12345", // 5
		Messages: []Message{
			{Role: RoleUser, Text: "abc"}, // 3
			{Role: RoleAssistant, ProviderState: []byte("zz"), ToolCalls: []ToolCall{{Name: "ab", Arguments: json.RawMessage(`{}`)}}}, // 2 + 2 + 2
			{Role: RoleTool, ToolResults: []ToolResult{{Content: "wxyz"}}},                                                            // 4
		},
		Tools: []ToolDefinition{{Name: "n", Description: "dd", Schema: json.RawMessage(`{}`)}}, // 1 + 2 + 2
	}
	assert.Equal(t, 5+3+2+2+2+4+1+2+2, req.inputSize())
}

func TestValidateResponse(t *testing.T) {
	t.Parallel()
	req := Request{
		Messages: []Message{
			{Role: RoleUser, Text: "oi"},
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "old", Name: "find_slots"}}},
			{Role: RoleTool, ToolResults: []ToolResult{{CallID: "old", Content: "x"}}},
		},
		Tools: []ToolDefinition{{Name: "find_slots", Description: "d"}},
	}
	call := func(id, name, args string) ToolCall {
		return ToolCall{ID: id, Name: name, Arguments: json.RawMessage(args)}
	}
	cases := []struct {
		name string
		resp Response
		ok   bool
	}{
		{"text", Response{Text: "oi", StopReason: StopEndTurn}, true},
		{"call", Response{ToolCalls: []ToolCall{call("n1", "find_slots", `{"a":1}`)}, StopReason: StopToolUse}, true},
		{"two calls", Response{ToolCalls: []ToolCall{call("n1", "find_slots", `{}`), call("n2", "find_slots", `{}`)}, StopReason: StopToolUse}, true},
		{"max tokens empty", Response{StopReason: StopMaxTokens}, true},
		{"refusal empty", Response{StopReason: StopRefusal}, true},
		{"empty id", Response{ToolCalls: []ToolCall{call("", "find_slots", `{}`)}, StopReason: StopToolUse}, false},
		{"id reused from history", Response{ToolCalls: []ToolCall{call("old", "find_slots", `{}`)}, StopReason: StopToolUse}, false},
		{"id repeated in response", Response{ToolCalls: []ToolCall{call("n1", "find_slots", `{}`), call("n1", "find_slots", `{}`)}, StopReason: StopToolUse}, false},
		{"undefined function", Response{ToolCalls: []ToolCall{call("n1", "outra", `{}`)}, StopReason: StopToolUse}, false},
		{"args not object", Response{ToolCalls: []ToolCall{call("n1", "find_slots", `[]`)}, StopReason: StopToolUse}, false},
		{"call cut by limit", Response{ToolCalls: []ToolCall{call("n1", "find_slots", `{}`)}, StopReason: StopMaxTokens}, false},
		{"empty end turn", Response{StopReason: StopEndTurn}, false},
		{"empty other", Response{StopReason: StopOther}, false},
	}
	for _, tc := range cases {
		resp := tc.resp
		err := validateResponse("p", req, &resp)
		if tc.ok {
			assert.NoError(t, err, tc.name)
		} else {
			assert.ErrorIs(t, err, ErrInvalidResponse, tc.name)
		}
	}

	t.Run("missing arguments are normalized to an empty object", func(t *testing.T) {
		t.Parallel()
		resp := &Response{ToolCalls: []ToolCall{{ID: "n1", Name: "find_slots"}}, StopReason: StopToolUse}
		require.NoError(t, validateResponse("p", req, resp))
		assert.JSONEq(t, `{}`, string(resp.ToolCalls[0].Arguments))
	})
}

func TestAssistantMessage(t *testing.T) {
	t.Parallel()
	r := &Response{
		Text:          "oi",
		ToolCalls:     []ToolCall{{ID: "c1", Name: "n"}},
		StopReason:    StopToolUse,
		ProviderState: []byte("s"),
	}
	assert.Equal(t, Message{
		Role: RoleAssistant, Text: "oi", ToolCalls: r.ToolCalls, ProviderState: []byte("s"),
	}, r.AssistantMessage())
}

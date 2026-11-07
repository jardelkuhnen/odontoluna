package assist

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
)

func TestLimitsDefaults(t *testing.T) {
	t.Parallel()
	got := (Limits{}).withDefaults()
	assert.Equal(t, defaultMaxIterations, got.MaxIterations)
	assert.Equal(t, defaultMaxActions, got.MaxActions)
	assert.Equal(t, defaultMaxContextBytes, got.MaxContextBytes)
	assert.Equal(t, defaultMaxFailures, got.MaxFailures)
	assert.Equal(t, defaultMaxMessageRunes, got.MaxMessageRunes)
	assert.Equal(t, defaultMaxDuration, got.MaxDuration)

	kept := Limits{
		MaxIterations: 1, MaxActions: 1, MaxContextBytes: 1,
		MaxFailures: 1, MaxMessageRunes: 1, MaxDuration: time.Nanosecond,
	}.withDefaults()
	assert.Equal(t, 1, kept.MaxIterations)
	assert.Equal(t, 1, kept.MaxActions)
	assert.Equal(t, 1, kept.MaxContextBytes)
	assert.Equal(t, 1, kept.MaxFailures)
	assert.Equal(t, 1, kept.MaxMessageRunes)
	assert.Equal(t, time.Nanosecond, kept.MaxDuration)

	neg := Limits{
		MaxIterations: -5, MaxActions: -1, MaxContextBytes: -1,
		MaxFailures: -1, MaxMessageRunes: -1, MaxDuration: -time.Second,
	}.withDefaults()
	assert.Equal(t, defaultMaxIterations, neg.MaxIterations)
	assert.Equal(t, defaultMaxActions, neg.MaxActions)
	assert.Equal(t, defaultMaxContextBytes, neg.MaxContextBytes)
	assert.Equal(t, defaultMaxFailures, neg.MaxFailures)
	assert.Equal(t, defaultMaxMessageRunes, neg.MaxMessageRunes)
	assert.Equal(t, defaultMaxDuration, neg.MaxDuration)
}

func TestContextExhausted(t *testing.T) {
	t.Parallel()
	assert.False(t, contextExhausted(5, 5))
	assert.False(t, contextExhausted(4, 5))
	assert.True(t, contextExhausted(6, 5))
}

func TestContextSize(t *testing.T) {
	t.Parallel()
	req := ai.Request{
		System: "abcd",
		Messages: []ai.Message{{
			Text:          "xy",
			ProviderState: []byte("zzz"),
			ToolCalls:     []ai.ToolCall{{ID: "i", Name: "ab", Arguments: []byte(`{}`)}},
			ToolResults:   []ai.ToolResult{{CallID: "i", Content: "pqrs"}},
		}},
		Tools: []ai.ToolDefinition{{Name: "t", Description: "d", Schema: []byte(`{}`)}},
	}
	// 4 + 2 + 3 + 1 + 2 + 2 + 1 + 4 + 1 + 1 + 2
	assert.Equal(t, 23, contextSize(req))
}

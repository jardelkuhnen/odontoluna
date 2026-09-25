package mail

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFakeSenderKeepsMessagesInOrder(t *testing.T) {
	t.Parallel()
	var f FakeSender
	a := Message{To: "a@x.dev", Subject: "A"}
	b := Message{To: "b@x.dev", Subject: "B"}

	require.NoError(t, f.Send(context.Background(), a))
	require.NoError(t, f.Send(context.Background(), b))

	assert.Equal(t, []Message{a, b}, f.Sent())
}

func TestFakeSenderSentReturnsCopy(t *testing.T) {
	t.Parallel()
	var f FakeSender
	require.NoError(t, f.Send(context.Background(), Message{Subject: "original"}))

	f.Sent()[0].Subject = "alterado"

	assert.Equal(t, "original", f.Sent()[0].Subject)
}

func TestFakeSenderEmpty(t *testing.T) {
	t.Parallel()
	var f FakeSender
	assert.Empty(t, f.Sent())
}

func TestFakeSenderConcurrent(t *testing.T) {
	t.Parallel()
	var f FakeSender
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { _ = f.Send(context.Background(), Message{}) })
	}
	wg.Wait()
	assert.Len(t, f.Sent(), 50)
}

// FakeSender precisa satisfazer Sender para substituir o SMTP nos testes.
var (
	_ Sender = (*FakeSender)(nil)
	_ Sender = (*SMTP)(nil)
)

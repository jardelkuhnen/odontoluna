package ai

import (
	"context"
	"regexp"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var traceparent = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$`)

// A chamada ao provedor, feita com o ctx de uma transação, vira segmento
// externo e leva o traceparent: New instrumenta o HTTPClient da Config.
func TestProvidersPropagateTraceparent(t *testing.T) {
	t.Parallel()
	for _, b := range backends {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			app := integrationsupport.NewTestApp(func(reply *integrationsupport.ConnectReply) {
				integrationsupport.SampleEverythingReplyFn(reply)
				reply.AccountID, reply.TrustedAccountKey, reply.PrimaryAppID = "1", "1", "1"
			}, integrationsupport.DTEnabledCfgFn)
			ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
			p, _, _ := newProvider(t, b, ft)
			txn := app.StartTransaction("job")

			_, err := p.Generate(newrelic.NewContext(context.Background(), txn), userRequest("Oi"))
			txn.End()

			require.NoError(t, err)
			assert.Regexp(t, traceparent, ft.request(0).header.Get("traceparent"))
			app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{{Name: "External/all", Forced: true}})
		})
	}
}

func TestProvidersWithoutTransactionSendNoTraceparent(t *testing.T) {
	t.Parallel()
	for _, b := range backends {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
			p, _, _ := newProvider(t, b, ft)

			_, err := p.Generate(context.Background(), userRequest("Oi"))

			require.NoError(t, err)
			assert.Empty(t, ft.request(0).header.Get("traceparent"))
		})
	}
}

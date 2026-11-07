//go:build integration

package assist

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/assistantsettings"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

// built é um provedor que ClinicProviders pediu: a Config recebida e o
// simulador que respondeu por ela. Nada aqui abre rede.
type built struct {
	cfg ai.Config
	sim *ai.Simulator
}

type recorder struct {
	f  *fixture
	mu sync.Mutex
	// all guarda os provedores na ordem em que o orquestrador os pediu.
	all []built
}

func (r *recorder) build(cfg ai.Config) (ai.Provider, error) {
	sim := r.f.silent()
	r.mu.Lock()
	r.all = append(r.all, built{cfg: cfg, sim: sim})
	r.mu.Unlock()
	return sim, nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.all)
}

func (r *recorder) last() built {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.all[len(r.all)-1]
}

func (f *fixture) settings(claudeKey, geminiKey string) *assistantsettings.Service {
	return assistantsettings.NewService(
		assistantsettings.NewRepository(db.New(f.pool)),
		assistantsettings.NewCredentials(claudeKey, geminiKey),
	)
}

func (f *fixture) choose(svc *assistantsettings.Service, s side, provider, model string) {
	f.t.Helper()
	_, err := svc.Update(f.ctx, s.clinicID, assistantsettings.Selection{Provider: provider, Model: model})
	require.NoError(f.t, err)
}

// O provedor e o modelo gravados por cada clínica são os que o orquestrador
// recebe, sempre pela clínica do destino, e uma clínica não vê a outra.
func TestSavedSelectionControlsTheProviderOfEachClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	svc := f.settings("claude-key-a", "gemini-key-b")
	f.choose(svc, f.a, assistantsettings.ProviderClaude, "claude-sonnet-4-5")
	f.choose(svc, f.b, assistantsettings.ProviderGemini, "gemini-2.5-flash")
	pa := f.patient(f.a, "Helena Sigilosa", f.phone(), false)
	pb := f.patient(f.b, "Bruno Outra Clinica", f.phone(), false)
	rec := &recorder{f: f}
	providers := NewClinicProviders(svc, simConfig())
	providers.build = rec.build
	o := f.orchFrom(providers.For)

	f.say(o, f.a.destination, pa.phone, "MENSAGEM_DA_CLINICA_A quero horário")
	require.Equal(t, 1, rec.count())
	a := rec.last()
	assert.Equal(t, ai.ProviderClaude, a.cfg.Provider)
	assert.Equal(t, "claude-sonnet-4-5", a.cfg.Model)
	assert.Equal(t, "claude-key-a", a.cfg.APIKey)
	assert.Equal(t, simConfig().MaxAttempts, a.cfg.MaxAttempts, "limites da base continuam valendo")

	f.say(o, f.b.destination, pb.phone, "MENSAGEM_DA_CLINICA_B quero horário")
	require.Equal(t, 2, rec.count())
	b := rec.last()
	assert.Equal(t, ai.ProviderGemini, b.cfg.Provider)
	assert.Equal(t, "gemini-2.5-flash", b.cfg.Model)
	assert.Equal(t, "gemini-key-b", b.cfg.APIKey)

	// Cada clínica falou só com o provedor dela e nada da outra chegou lá.
	trafficA, trafficB := traffic(a.sim.Requests()), traffic(b.sim.Requests())
	assert.Contains(t, trafficA, "MENSAGEM_DA_CLINICA_A")
	assert.NotContains(t, trafficA, "MENSAGEM_DA_CLINICA_B")
	assert.Contains(t, trafficB, "MENSAGEM_DA_CLINICA_B")
	assert.NotContains(t, trafficB, "MENSAGEM_DA_CLINICA_A")

	// Salvar na tela vale na próxima mensagem, sem reiniciar nada.
	f.choose(svc, f.a, assistantsettings.ProviderGemini, "gemini-2.5-pro")
	f.say(o, f.a.destination, pa.phone, "de novo")
	require.Equal(t, 3, rec.count())
	again := rec.last()
	assert.Equal(t, ai.ProviderGemini, again.cfg.Provider)
	assert.Equal(t, "gemini-2.5-pro", again.cfg.Model)
	assert.Equal(t, "gemini-key-b", again.cfg.APIKey, "a chave é a do provedor escolhido")

	// A clínica B continua com a escolha dela.
	f.say(o, f.b.destination, pb.phone, "e eu")
	assert.Equal(t, "gemini-2.5-flash", rec.last().cfg.Model)
}

// Sem chave no servidor, Claude e Gemini não abrem: nenhum provedor é
// construído, nada cai no simulador e o paciente vai para a recepção.
func TestChosenProviderWithoutServerKeyHandsOffAndNeverBuilds(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	svc := f.settings("", "gemini-key-only")
	f.choose(svc, f.a, assistantsettings.ProviderClaude, "claude-sonnet-4-5")
	f.choose(svc, f.b, assistantsettings.ProviderGemini, "gemini-2.5-flash")
	pa := f.patient(f.a, "Helena Sigilosa", f.phone(), false)
	pb := f.patient(f.b, "Bruno Outra Clinica", f.phone(), false)
	rec := &recorder{f: f}
	providers := NewClinicProviders(svc, simConfig())
	providers.build = rec.build
	o := f.orchFrom(providers.For)

	noKey := f.say(o, f.a.destination, pa.phone, "quero agendar")
	assert.Equal(t, Reply{Text: msgUnsafe, Outcome: OutcomeHandoff}, noKey)
	assert.Equal(t, 0, rec.count(), "sem chave não se constrói provedor, e então não há rede")
	assert.Equal(t, 0, f.confirmations(pa.id))

	withKey := f.say(o, f.b.destination, pb.phone, "quero agendar")
	assert.Equal(t, OutcomeReply, withKey.Outcome)
	require.Equal(t, 1, rec.count())
	assert.Equal(t, "gemini-2.5-flash", rec.last().cfg.Model)

	_, err := providers.For(f.ctx, f.a.clinicID)
	assert.ErrorIs(t, err, ErrProviderUnavailable)
}

// A simulação, que é o padrão da clínica, abre o simulador de verdade
// (sem SDK, sem chave) e não importa se o servidor tem chaves.
func TestDefaultSelectionOpensTheSimulator(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	svc := f.settings("claude-key", "gemini-key")
	providers := NewClinicProviders(svc, simConfig())

	for _, s := range []side{f.a, f.b} {
		p, err := providers.For(f.ctx, s.clinicID)
		require.NoError(t, err)
		assert.IsType(t, &ai.Simulator{}, p)
	}
}

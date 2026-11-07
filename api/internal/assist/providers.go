package assist

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/assistantsettings"
)

// ErrProviderUnavailable: a clínica escolheu Claude ou Gemini e o servidor
// não tem a chave. Nada é chamado; o orquestrador encaminha à recepção.
// Não cai no simulador: o paciente receberia uma resposta que não é a
// escolha da clínica.
var ErrProviderUnavailable = errors.New("assist: provider unavailable")

// ProviderSource escolhe o provedor de IA de uma clínica. O orquestrador a
// chama com o clinic_id do destino validado (selfschedule.Identity), nunca
// com valor do paciente, do frontend ou do modelo.
type ProviderSource func(ctx context.Context, clinicID uuid.UUID) (ai.Provider, error)

// ClinicProviders monta o provedor da clínica a partir da escolha gravada
// em assistantsettings. Não guarda cliente nem cache: cada mensagem lê a
// escolha atual, então salvar na tela vale já na próxima mensagem.
type ClinicProviders struct {
	settings *assistantsettings.Service
	base     ai.Config
	build    func(ai.Config) (ai.Provider, error)
}

// NewClinicProviders usa base só para limites (tentativas, timeout, tokens).
// Provedor, modelo e chave de base são ignorados.
func NewClinicProviders(settings *assistantsettings.Service, base ai.Config) *ClinicProviders {
	return &ClinicProviders{settings: settings, base: base, build: ai.New}
}

// For é um ProviderSource.
func (c *ClinicProviders) For(ctx context.Context, clinicID uuid.UUID) (ai.Provider, error) {
	r, err := c.settings.Resolve(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	cfg, err := clinicConfig(c.base, r.Selection, r.State, r.APIKey())
	if err != nil {
		return nil, err
	}
	return c.build(cfg)
}

// clinicConfig troca provedor, modelo e chave de base pelos da clínica.
func clinicConfig(base ai.Config, sel assistantsettings.Selection, state assistantsettings.State, apiKey string) (ai.Config, error) {
	if state == assistantsettings.StateMissingCredentials {
		return ai.Config{}, ErrProviderUnavailable
	}
	base.Provider = sel.Provider
	base.Model = sel.Model
	base.APIKey = apiKey
	return base, nil
}

// setupCode é o motivo registrado em log quando o provedor não abre. Não
// inclui texto de erro, que poderia citar configuração.
func setupCode(err error) string {
	if errors.Is(err, ErrProviderUnavailable) {
		return "provider_unavailable"
	}
	return "provider_setup_failed"
}

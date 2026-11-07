// Package assistantsettings guarda, por clínica, o provedor e o modelo de IA
// escolhidos na tela de configurações e diz o que o servidor pode fazer com
// a escolha.
//
// A escolha controla o orquestrador: internal/assist chama Service.Resolve
// com o clinic_id do destino validado e monta o provedor daquela clínica
// (docs/adr/0009). Gravar não abre cliente, não liga o atendimento e não
// chama modelo. As chaves de API vêm do ambiente do servidor (Credentials),
// nunca da tela. Os nomes batem com ai.ProviderSimulator, ai.ProviderClaude
// e ai.ProviderGemini; este pacote não importa internal/ai.
package assistantsettings

import (
	"regexp"
	"strings"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const (
	// ProviderSimulator é o padrão. Não usa modelo nem chave.
	ProviderSimulator = "simulator"
	// ProviderClaude e ProviderGemini são abertos por internal/assist, e só
	// com chave no servidor.
	ProviderClaude = "claude"
	ProviderGemini = "gemini"

	msgProvider       = "Escolha simulação, Claude ou Gemini."
	msgSimulatorModel = "A simulação não usa um modelo."
	msgModelRequired  = "Informe o identificador do modelo."
	msgModelFormat    = "Use o identificador do modelo, sem chave de API."
)

// modelPattern é o identificador do modelo, não uma chave. O mesmo limite
// está no check clinics_assistant_model_matches_provider.
var modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// secretPattern recusa texto que pareça credencial. A tela não tem campo
// de chave; se alguém colar uma no modelo, ela não é gravada.
var secretPattern = regexp.MustCompile(`(?i)(sk-|aiza|api_key|bearer)`)

// Selection é a escolha da clínica. Model fica vazio na simulação.
type Selection struct {
	Provider string
	Model    string
}

// Normalize confere provedor e modelo. Não lê ambiente e não devolve chave.
func Normalize(provider, model string) (Selection, error) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	fields := map[string]string{}
	if !knownProvider(provider) {
		fields["provider"] = msgProvider
	} else if provider == ProviderSimulator {
		if model != "" {
			fields["model"] = msgSimulatorModel
		}
	} else if model == "" {
		fields["model"] = msgModelRequired
	} else if !validModel(model) {
		fields["model"] = msgModelFormat
	}
	if len(fields) > 0 {
		return Selection{}, httpx.ValidationError(fields)
	}
	return Selection{Provider: provider, Model: model}, nil
}

func knownProvider(provider string) bool {
	switch provider {
	case ProviderSimulator, ProviderClaude, ProviderGemini:
		return true
	default:
		return false
	}
}

func validModel(model string) bool {
	if !modelPattern.MatchString(model) {
		return false
	}
	if secretPattern.MatchString(model) {
		return false
	}
	return true
}

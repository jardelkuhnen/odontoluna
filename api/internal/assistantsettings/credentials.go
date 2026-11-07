package assistantsettings

import (
	"log/slog"
	"strings"
)

// State diz o que o servidor pode fazer com a escolha da clínica. Não diz
// que o canal está ligado: não existe transporte de WhatsApp.
type State string

const (
	// StateSimulator: respostas do simulador, sem chave nem rede.
	StateSimulator State = "simulator"
	// StateMissingCredentials: Claude ou Gemini escolhido, mas o servidor não
	// tem a chave. O orquestrador não chama a rede e encaminha à recepção.
	StateMissingCredentials State = "missing_credentials"
	// StateCredentialsPresent: o servidor tem a chave. Ainda assim nada é
	// chamado enquanto o canal não for ativado.
	StateCredentialsPresent State = "credentials_present"
)

// channelActive é sempre falso: não há transporte de WhatsApp que entregue
// mensagens ao orquestrador. Mudar isto exige o transporte (JBK-100).
const channelActive = false

// Credentials são as chaves de API que o servidor recebeu do ambiente, uma
// por provedor. Ficam só aqui e em Resolved.APIKey: nada as serializa nem
// as escreve em log.
type Credentials struct {
	claude string
	gemini string
}

// NewCredentials guarda as chaves sem espaços nas pontas.
func NewCredentials(claude, gemini string) Credentials {
	return Credentials{claude: strings.TrimSpace(claude), gemini: strings.TrimSpace(gemini)}
}

func (c Credentials) key(provider string) string {
	switch provider {
	case ProviderClaude:
		return c.claude
	case ProviderGemini:
		return c.gemini
	default:
		return ""
	}
}

// String e LogValue escondem as chaves em fmt e slog.
func (c Credentials) String() string { return "assistantsettings.Credentials{redacted}" }

func (c Credentials) GoString() string { return c.String() }

func (c Credentials) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("claude_key_set", c.claude != ""),
		slog.Bool("gemini_key_set", c.gemini != ""),
	)
}

// stateOf é a única regra de disponibilidade: a tela e o orquestrador a
// usam, então o texto da tela não diverge do que o servidor faz. Provedor
// desconhecido não tem chave e cai em StateMissingCredentials.
func stateOf(provider string, c Credentials) State {
	if provider == ProviderSimulator {
		return StateSimulator
	}
	if c.key(provider) == "" {
		return StateMissingCredentials
	}
	return StateCredentialsPresent
}

// Resolved é a escolha da clínica junto do que o servidor pode fazer com
// ela. A chave só sai por APIKey, para o orquestrador montar o provedor.
type Resolved struct {
	Selection
	State  State
	apiKey string
}

// APIKey é vazia na simulação e quando falta a chave do provedor.
func (r Resolved) APIKey() string { return r.apiKey }

func (r Resolved) String() string {
	return "assistantsettings.Resolved{" + r.Provider + " " + r.Model + " " + string(r.State) + "}"
}

func (r Resolved) GoString() string { return r.String() }

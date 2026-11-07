package assist

import "time"

const (
	defaultMaxIterations   = 4
	defaultMaxActions      = 8
	defaultMaxContextBytes = 32_000
	defaultMaxDuration     = 20 * time.Second
	defaultMaxFailures     = 3
	defaultMaxMessageRunes = 1_000

	// maxArgumentBytes limita o JSON de uma chamada antes de interpretá-lo.
	maxArgumentBytes = 4_096
	// maxStoredRunes limita o texto do modelo guardado no histórico. O
	// paciente não vê esse texto; o teto só impede uma resposta enorme de
	// estourar o contexto na volta seguinte.
	maxStoredRunes = 2_000
)

// Limits são os tetos de uma mensagem e da conversa que ela continua.
// Zero usa o padrão; valor negativo também, para um configurador não
// desligar o limite por engano.
type Limits struct {
	// MaxIterations é quantas vezes o modelo é chamado nesta mensagem.
	MaxIterations int
	// MaxActions é quantas funções desta mensagem podem ser executadas.
	MaxActions int
	// MaxContextBytes é o tamanho máximo da conversa enviada ao modelo.
	MaxContextBytes int
	// MaxDuration é o tempo máximo do tratamento da mensagem.
	MaxDuration time.Duration
	// MaxFailures é quantas falhas (função recusada, argumento inválido,
	// erro do modelo) encerram a mensagem.
	MaxFailures int
	// MaxMessageRunes é o tamanho máximo do texto do paciente.
	MaxMessageRunes int
}

func (l Limits) withDefaults() Limits {
	l.MaxIterations = positive(l.MaxIterations, defaultMaxIterations)
	l.MaxActions = positive(l.MaxActions, defaultMaxActions)
	l.MaxContextBytes = positive(l.MaxContextBytes, defaultMaxContextBytes)
	l.MaxFailures = positive(l.MaxFailures, defaultMaxFailures)
	l.MaxMessageRunes = positive(l.MaxMessageRunes, defaultMaxMessageRunes)
	if l.MaxDuration < 1 {
		l.MaxDuration = defaultMaxDuration
	}
	return l
}

func positive(v, fallback int) int {
	if v < 1 {
		return fallback
	}
	return v
}

// contextExhausted: o tamanho igual ao teto ainda cabe; um byte a mais, não.
func contextExhausted(size, max int) bool {
	return size > max
}

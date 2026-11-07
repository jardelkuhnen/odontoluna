package assist

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

// session é o estado da conversa durante uma mensagem. O que sobrevive ao
// processo está no banco; messages e o texto do modelo não são gravados.
type session struct {
	id              uuid.UUID
	clinicID        uuid.UUID
	createdAt       time.Time
	version         int64
	drop            bool
	awaitingName    bool
	nameHint        string
	messages        []ai.Message
	pending         *selfschedule.Proposal
	results         map[string]ai.ToolResult
	lastFingerprint string
	lastReply       string
	lastOutcome     Outcome
}

func (s *session) resetIdentity() {
	s.drop = true
	s.awaitingName = false
	s.nameHint = ""
	s.pending = nil
	s.messages = nil
	s.results = nil
	s.lastFingerprint = ""
	s.lastReply = ""
	s.lastOutcome = ""
}

// storedPhone é o telefone da chave da sessão. Número válido entra
// normalizado, para as grafias do mesmo número caírem na mesma linha.
func storedPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if normalized, ok := br.NormalizePhone(phone); ok {
		return normalized
	}
	return phone
}

// sessionKey junta canal, destino e telefone. Usado nos testes de unidade
// da chave; a linha no banco guarda os três campos separados.
func sessionKey(channel, destination, phone string) string {
	return strings.TrimSpace(channel) + "\x00" + strings.TrimSpace(destination) + "\x00" + storedPhone(phone)
}

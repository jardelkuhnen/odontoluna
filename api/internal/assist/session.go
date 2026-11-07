package assist

import (
	"strings"
	"sync"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

// session é a conversa de um telefone com um destino. Vive só na memória
// deste processo: o transporte futuro é quem terá de persistir.
type session struct {
	mu           sync.Mutex
	awaitingName bool
	nameHint     string
	messages     []ai.Message
	pending      *selfschedule.Proposal
	// results guarda o resultado de cada ID de chamada já executado. O
	// mesmo ID não executa de novo.
	results map[string]ai.ToolResult
}

func (s *session) resetIdentity() {
	s.awaitingName = false
	s.nameHint = ""
	s.pending = nil
	s.messages = nil
	s.results = nil
}

type store struct {
	mu sync.Mutex
	m  map[string]*session
}

func (s *store) get(key string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]*session{}
	}
	sess, ok := s.m[key]
	if !ok {
		sess = &session{}
		s.m[key] = sess
	}
	return sess
}

func (s *store) delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, key)
}

// sessionKey junta canal, destino e telefone normalizado. O telefone
// inválido entra como foi escrito (já sem espaços nas pontas), para duas
// grafias do mesmo número válido caírem na mesma conversa e um número
// inválido não se misturar com outro.
func sessionKey(channel, destination, phone string) string {
	phone = strings.TrimSpace(phone)
	if normalized, ok := br.NormalizePhone(phone); ok {
		phone = normalized
	}
	return strings.TrimSpace(channel) + "\x00" + strings.TrimSpace(destination) + "\x00" + phone
}

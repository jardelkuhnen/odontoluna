// Package mail envia e-mails transacionais (verificação de e-mail,
// recuperação de senha). Sender é a interface trocável em teste
// (AGENTS.md §5): SMTP em execução, FakeSender nos testes.
package mail

import (
	"context"
	"sync"
)

// Message é um e-mail pronto para envio, com as versões texto e HTML.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Sender entrega uma mensagem.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// FakeSender guarda as mensagens em memória, para testes de quem envia
// e-mail. Seguro para uso concorrente.
type FakeSender struct {
	mu   sync.Mutex
	sent []Message
}

func (f *FakeSender) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

// Sent devolve uma cópia das mensagens enviadas, na ordem de envio.
func (f *FakeSender) Sent() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.sent...)
}

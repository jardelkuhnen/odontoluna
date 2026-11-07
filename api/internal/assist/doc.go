// Package assist orquestra a conversa entre o provedor de IA (internal/ai) e
// as ações de agenda (internal/selfschedule).
//
// Não há transporte de WhatsApp, webhook nem ativação do canal, e nenhum
// teste chama um modelo pago. O futuro transporte — quando o canal oficial
// for validado — deve chamar Handle com o destino já autenticado e enviar ao
// paciente apenas Reply.Text. Ele não interpreta o texto do modelo como
// confirmação e não escolhe clínica nem paciente. Esta entrega não
// instancia o orquestrador em internal/server: falta o transporte que o
// chame.
//
// Provedor. O provedor e o modelo vêm da escolha gravada da clínica
// (assistantsettings), resolvida no servidor com o clinic_id do destino
// validado a cada mensagem que chega ao modelo (ClinicProviders). Simulação
// usa o simulador. Claude e Gemini só abrem com chave no ambiente do
// servidor; sem chave a conversa é encaminhada à recepção, sem rede e sem
// cair no simulador (docs/adr/0009).
//
// Identidade. Clínica e paciente vêm de selfschedule.Resolve (destino do
// canal e telefone de quem escreveu). O modelo não recebe esses IDs e não
// há argumento de função que os aceite. Telefone compartilhado só distingue
// fichas já ligadas àquele número; dúvida vira o mesmo encaminhamento à
// recepção, sem dizer se o telefone existe.
//
// Confirmação. O modelo pode propor agendar, cancelar ou remarcar.
// Confirmar não é função do modelo: Handle só chama selfschedule.Confirm
// quando a mensagem do paciente é um aceite explícito da proposta pendente
// (uso único, expiração e nova conferência de prazo e horário ficam no
// selfschedule). O texto que o paciente vê nessa hora é o Summary do
// servidor, não uma paráfrase do modelo.
//
// Limites. Cada mensagem tem teto de iterações, ações, contexto, duração e
// falhas. Chamada repetida (mesmo ID) não executa de novo; argumentos
// inválidos ou função fora da lista não alteram a agenda.
//
// Sessão. O estado do servidor fica no Postgres, por clínica, canal,
// destino e telefone, com ociosidade de 30 min e vida máxima de 2 h
// (ADR 0008). Não se grava texto do paciente, texto do modelo,
// ProviderState nem dado clínico. Recarregar não repete ação. A migração
// local é `make -C api migrate`; não aplicá-la no banco hospedado por
// esta entrega.
//
// Reserva. Nenhuma transação nem trava de linha fica aberta durante
// provider.Generate. Uma mensagem por conversa por vez é garantida por uma
// reserva (token e prazo) na linha da sessão: Reserve, Renew antes de agir,
// Commit com o token (resultado obsoleto não grava) e Release. A mensagem
// seguinte espera a reserva, sem conexão, até o MaxDuration (ErrSessionBusy,
// sem efeito). Worker que morre perde a reserva ao fim do prazo
// (MaxDuration + 15 s) e nunca reaplica uma confirmação já consumida
// (docs/adr/0010). Pausa e retomada por humano NÃO estão implementadas; o ADR
// 0010 só descreve o contrato futuro.
package assist

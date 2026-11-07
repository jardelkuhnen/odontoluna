# ADR 0006 — Base do autoatendimento de agenda por canal de mensagens

**Status:** aceita (07/11/2026) · **Contexto:** JBK-101 (etapas 2 e 3 do plano JBK-92)

## Problema

O paciente vai poder agendar, cancelar e remarcar consultas por mensagem
(WhatsApp), com uma IA conduzindo a conversa. A agenda é dado de saúde e de
várias clínicas na mesma instalação: o modelo de IA não pode escolher a clínica
nem o paciente, nem alterar a agenda sem o paciente confirmar, e não pode ver
prontuário. Além disso, o canal (WhatsApp, hoje sem ativação) e o provedor de
IA (Claude, Gemini) vão mudar; a regra de agenda não pode depender deles.

## Decisão

- **Pacote novo `internal/selfschedule`**, com as três camadas da §5 (sem
  interface de uma implementação só). Depende de `patients`, `appointments`,
  `rooms`, `users`, `clinichours` e `clinics`; nenhum domínio o importa, só
  `server`. Não importa pacote de IA nem de transporte: quem chamar é um
  adaptador em `internal/server` (etapa futura), que traduz a mensagem e as
  chamadas da IA para estas funções.
- **Clínica pelo destino, paciente pelo telefone.** A tabela
  `channel_destinations` (isenta de `clinic_id` na consulta, pois é ela que
  descobre a clínica) liga o destino validado do canal à clínica. O paciente é
  buscado só nessa clínica, por telefone normalizado (campo `phone` ou
  `whatsapp`). Uma ficha basta; com várias no mesmo telefone, só nome e
  sobrenome que casem com exatamente uma as distinguem. Sem ficha, ambiguidade
  ou nome que não casa: encaminha à recepção, sem expor agenda e sem criar
  paciente.
- **Identidade não é argumento.** `Identity` tem campos privados e só `Resolve`
  a cria. As funções recebem `Identity` do servidor; os argumentos que a IA
  controla (data, horário, id da consulta) não incluem clínica nem paciente, e
  o id da consulta só vale se for do paciente (senão `404`).
- **Duas etapas para escrever.** `ProposeSchedule/Cancel/Reschedule` validam e
  gravam uma linha em `self_service_confirmations` (operação, paciente,
  parâmetros mostrados, validade de 10 min), sem tocar na agenda. `Confirm`
  consome a linha de forma atômica (um `UPDATE ... WHERE used_at IS NULL AND
  expires_at > agora`), revalida tudo com o relógio de agora e só então chama
  `appointments`. `Confirm` **não** é função da IA: o servidor o chama quando o
  paciente responde "sim" à proposta, exibindo o `Summary` gerado aqui.
- **Concorrência pelo banco.** Conflito de horário continua a cargo das
  restrições de exclusão de `appointments`; o conflito vira `ErrSlotUnavailable`
  sem a consulta de quem ocupou. Para não cancelar/mover o que a recepção
  acabou de alterar, `appointments.Service` ganhou `UpdateIf` e `CancelIf`, que
  só gravam se o status ainda é o lido (`ErrChanged` senão).
- **Prazo.** `clinics.change_notice_minutes` (padrão 120, 0 a 10080), editável
  pelo admin em `PUT /api/v1/clinic/self-service` e validado no servidor.
  Cancelar/remarcar vale se faltam **pelo menos** esses minutos (exatamente 2 h
  ainda vale), conferido na proposta e de novo na confirmação.
- **Dados mínimos.** As respostas (`AppointmentView`, `Slot`, `Proposal`,
  `Result`) têm só horário, dentista, status e id. Sala, motivo, notas,
  procedimentos, documentos e nome do paciente não saem do pacote.

## Fora desta decisão

Webhook e envio do WhatsApp, orquestração da conversa, adaptadores de IA
(JBK-102), tela de configuração, cadastro de destinos pela clínica e lembretes.

## Limitações conhecidas

- Consulta nova tem duração fixa de 30 min e dentista/sala escolhidos pelo
  servidor (primeiro livre); a confirmação não troca de dentista em silêncio.
- Manutenção de plano de tratamento e consulta já em atendimento não são
  alteradas pelo paciente: vão para a recepção.
- Não há limite de consultas abertas por paciente nem de tentativas de nome;
  são do orquestrador/limitador de taxa.
- A busca por telefone não trata a variante sem o nono dígito; a
  normalização do número recebido é do transporte.

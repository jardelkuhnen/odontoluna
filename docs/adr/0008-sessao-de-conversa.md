# ADR 0008 — Ciclo de vida da sessão de conversa

**Status:** aceita (07/11/2026) · **Contexto:** JBK-105, em cima da orquestração da JBK-104 e da agenda da JBK-101 ([ADR 0006](0006-autoatendimento-agenda.md))

## Problema

A sessão da JBK-104 vive num mapa do processo. Ela cresce sem prazo, some no restart e não é a mesma em dois processos. Dois processos podem propor ou confirmar a mesma conversa. Persistir a conversa inteira, o texto do modelo ou o `ProviderState` guardaria dado clínico e segredo opaco do provedor por tempo indefinido.

## Decisão

O pacote `internal/assist` grava a sessão em Postgres (`assist_sessions` e `assist_session_calls`). A linha é da clínica do destino validado (`DestinationClinic` em `selfschedule`, só leitura do destino já cadastrado). A chave é clínica + canal + destino + telefone normalizado. O paciente continua saindo só de `Resolve` a cada mensagem; a linha não tem `patient_id` e o modelo não escolhe a clínica.

O que entra na linha:

- dica de nome, no máximo 80 runas, só para o telefone compartilhado;
- ponteiro da proposta do servidor (id da confirmação, operação, horário, id da consulta e o `Summary` já gerado pelo servidor, no máximo 500 runas);
- até 32 ids de chamada já executados, com no máximo 128 bytes cada, e só um booleano de erro — sem argumento e sem resultado;
- hash SHA-256 da última mensagem do paciente e a última resposta do servidor (no máximo 2000 runas), para uma reentrega idêntica não rodar de novo.

O que não entra: texto do paciente, texto do modelo, `ProviderState`, nota, motivo, documento, CPF, procedimento. O estado opaco do provedor segue não confiável: vale só na memória da mensagem atual e é descartado no fim dela. Recarregar a sessão não reexecuta chamada nem adota confirmação órfã. `Confirm` continua fora das funções do modelo, de uso único, e só corre se a mensagem nova for um aceite explícito da proposta ainda apontada pela sessão e não vencida.

Concorrência: **substituída pelo [ADR 0010](0010-chamada-ia-fora-da-transacao.md)** — a linha não é mais travada durante a mensagem; uma reserva com token e prazo serializa as entregas da mesma conversa sem transação aberta. Texto original: a mensagem travava a linha (`select … for update`) até gravar. Duas entregas da mesma conversa serializam. A reentrega do mesmo texto devolve a resposta já gravada e não chama o modelo nem `Confirm`.

Prazos, conferidos com o relógio do orquestrador (a confirmação no `selfschedule` confere de novo com o relógio dele):

| Limite | Valor |
|--------|--------|
| Ociosidade | 30 min desde a última mensagem |
| Vida máxima | 2 h desde o início da sessão, mesmo com mensagem no meio |
| Proposta | a validade que o `selfschedule` gravou (10 min). Dentro da vida da sessão, um aceite depois desse prazo recebe a recusa de expirada e o ponteiro sai na mesma gravação. Sessão já morta descarta o ponteiro antes da mensagem |
| Contexto do modelo | só a mensagem atual, teto já existente; não é persistido |

Sessão vencida ou além da vida máxima é descartada antes da mensagem: some a proposta, os ids e a resposta anterior. Um "sim" depois disso não confirma. `DeleteExpired` apaga as linhas vencidas de todas as clínicas (varredura de retenção). A próxima mensagem de um telefone também descarta a própria linha se ela já venceu, mesmo sem a varredura.

## Aplicação da migração

A migração é `api/db/migrations/20261107175052_assist_sessions.sql`, com `Down` que apaga as duas tabelas. No banco local ou no Postgres dos testes:

```bash
make -C api migrate
```

Isso usa o `DATABASE_URL` do ambiente local. Não usar `make -C api migrate-remote` e não apontar esse comando para o banco hospedado nesta entrega. A ordem é a do goose; a CI recusa migração fora de ordem.

## Fora desta decisão

Transporte de WhatsApp, webhook, evento humano do canal, envio, fila da recepção, retomada automática da conversa e chamada de provedor real. O transporte futuro, se existir, chama `Handle` e `DeleteExpired`. Não interpreta o texto do modelo como confirmação e não mostra `ProviderState` ao paciente.

## Consequências

- Dois processos e um restart passam a ver a mesma proposta, uma vez.
- A conversa com o modelo não continua depois do restart: o contexto recomeça. A proposta pendente, a dica de nome e os ids já executados continuam até o prazo.
- Uma mensagem idêntica à anterior, dentro do prazo, não gera efeito novo. Outra redação segue o fluxo normal. A exceção é a sessão que espera o nome: o mesmo texto é a resposta do paciente, não uma reentrega.
- Há uma leitura nova em `selfschedule`: a clínica do destino, sem identificar paciente e sem mudar `Confirm` nem `Identity`.

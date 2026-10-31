# ADR 0005 — Plano de tratamento e orçamento se atualizam na mesma transação

**Status:** aceita (31/10/2026) · **Contexto:** JBK-76

## Problema

O plano gera o orçamento (`treatmentplans → quotes`) e o orçamento move o plano
quando muda de estado (apresentar → pendente, aceitar → ativo, recusar →
encerrado, reabrir → rascunho). As duas direções na mesma transação formam um
ciclo de importação, que o AGENTS.md §5 proíbe, e a regra "sem barramento de
eventos" impede a saída comum.

## Decisão

- A dependência de importação segue um sentido só: `treatmentplans` importa
  `quotes`. O plano chama `quotes.Service.SyncPlanDraft(ctx, q, ...)`, que cria,
  troca ou apaga o orçamento em rascunho na transação de `q`, como
  `procedures.SeedDefaults` já faz.
- O sentido inverso é uma função, não um evento: `quotes.Service.OnPlanQuote`
  guarda um `quotes.PlanHook`, registrado uma vez em `internal/server`
  (`quotesSvc.OnPlanQuote(plansSvc.QuoteDecided)`). `Transition` chama o hook,
  só para orçamento com `plan_id`, dentro da própria transação. Há um único
  chamador e nenhuma lista de assinantes.
- Regras do plano ficam no plano (`quoteDecided` em `treatmentplans/model.go`);
  `quotes` só sabe que existe um plano.
- Orçamento gerado de plano não é editável à mão (`409`): muda-se o plano.

## Alternativas descartadas

- `quotes` importar `treatmentplans`: a regeneração do orçamento ao editar o
  plano precisaria do caminho contrário.
- Atualizar `treatment_plans` direto do repository de `quotes`: espalha as
  regras de estado do plano em dois pacotes.

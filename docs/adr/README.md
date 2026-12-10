# Decisões de arquitetura

Registro em `docs/adr/`. O número é sequencial.

| ADR | Assunto |
|-----|---------|
| [0001](0001-guardrails-agentes.md) | Guardrails para agentes |
| [0002](0002-testes-de-mutacao.md) | Testes de unidade e de mutação |
| [0003](0003-nuxt-4.md) | Nuxt 4 e Nuxt UI 4 |
| [0004](0004-ambiente-de-teste.md) | Ambiente de teste na web |
| [0005](0005-plano-orcamento.md) | Plano de tratamento e orçamento na mesma transação |
| [0006](0006-autoatendimento-agenda.md) | Base do autoatendimento de agenda |
| [0007](0007-sdks-claude-gemini.md) | SDKs oficiais do Claude e do Gemini |
| [0008](0008-sessao-de-conversa.md) | Ciclo de vida da sessão de conversa |
| [0009](0009-provedor-por-clinica.md) | Provedor e modelo de IA por clínica no orquestrador |
| [0010](0010-chamada-ia-fora-da-transacao.md) | Chamada à IA fora da transação: reserva curta com token e prazo |
| [0011](0011-odontograma-3d.md) | Vista 3D do odontograma: WebGL direto, anatomia por código, GPU fora da mutação, só permanentes |
| [0012](0012-mutacao-so-em-release.md) | Teste de mutação só em branch `release/*`, com release a partir da `develop` (substitui em parte o 0002; **substituído pelo 0014**) |
| [0013](0013-financeiro-receber-e-pagar.md) | Financeiro: `receivables` (leitura, com as parcelas do orçamento) e `payables`; valor pago por parcela calculado do livro |
| [0014](0014-mutacao-so-local.md) | Teste de mutação só local, nunca no pipeline (substitui o 0012) |
| [0015](0015-receituario-atestados-e-tcle.md) | Documentos clínicos emitidos (receita, atestado, TCLE): pacote `clinicaldocs`, uma tabela com `content jsonb`, PDF na categoria `issued` |
| [0016](0016-odontograma-ligado-ao-plano-e-orcamento.md) | Odontograma ligado ao plano e ao orçamento: "Marcar como realizado", vínculo da marcação ao item e conclusão automática; `treatmentplans` e `quotes` → `odontogram` |
| [0017](0017-vxlint-no-lugar-do-golangci-lint.md) | vxlint no lugar do golangci-lint (mesma `api/.golangci.yml`); vxfmt e vxtest ficam de fora |

O [0007](0007-sdks-claude-gemini.md) registra as dependências de IA já
na `main`. A orquestração da conversa foi a JBK-104. O ciclo de vida
persistente da sessão está no [0008](0008-sessao-de-conversa.md).

O [0010](0010-chamada-ia-fora-da-transacao.md) substitui a trava de linha
durante a mensagem (ADR 0008, "Concorrência") por uma reserva curta.

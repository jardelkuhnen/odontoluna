# Roadmap — Produto enxuto em Go a partir de um MVP

Segundo roadmap, alternativo ao [roadmap de reescrita completa](./rfc/0001-anexo-roadmap-reescrita-completa.md).
Em vez de reproduzir toda a infraestrutura do DentalPin antes de entregar
valor, este plano parte de um **MVP pequeno** e cresce em **entregas curtas**,
adicionando complexidade só quando uma necessidade real a justificar.

**Decisões tomadas** (ver [RFC](./rfc/0001-produto.md)): mercado
**somente Brasil**; produto **SaaS**; frontend **Nuxt 4 + Nuxt UI 4**, fiel
ao visual do DentalPin; validação inicial com **dados de demonstração pt-BR**.
Código, design, textos e dados do DentalPin **podem ser copiados**, sempre
adaptados às convenções do [`AGENTS.md`](../AGENTS.md).

## Por que um segundo roadmap

- **A dor não é desempenho.** O problema é manter um código em Python, que
  não é a linguagem dominada pela equipe, num repositório muito complexo
  (23 módulos, ~374 endpoints, ~95 tipos de evento, 66 migrações).
- **O objetivo é um produto novo e mais simples**, que usa o DentalPin como
  referência de domínio, e não como contrato a ser copiado.
- A Fase 0 do roadmap original exige, antes de qualquer tela útil,
  multi-tenancy completo, RBAC com namespaces e curingas, barramento de
  eventos, registro de módulos e contrato de módulo. Como SaaS, o produto
  precisa de **isolamento entre clínicas** desde o início, mas não do resto:
  essas peças servem a um ecossistema de plugins que o MVP não tem.

## Princípios

1. **Entregar o fluxo do dia da clínica primeiro:** paciente → agenda →
   atendimento → orçamento → pagamento.
2. **Monolito simples em Go:** pacotes por domínio, chamadas diretas de
   função, um banco, um diretório de migrações.
3. **Nenhuma abstração sem segundo uso.** Evento, plugin, permissão granular
   e fila só entram quando houver um caso concreto que as exija (ver
   [gatilhos de evolução](#gatilhos-para-evoluir-a-arquitetura)).
4. **Decisões baratas agora que ficam caras depois são tomadas agora**
   (ex.: coluna `clinic_id`, UUID, timestamps com fuso, soft delete).
5. **Cada entrega vai para produção** com testes, migração e deploy, e dura
   de 1 a 3 semanas.

---

## O que muda em relação à Fase 0 original

| Peça da Fase 0 original | Versão no MVP | Quando evoluir |
|-------------------------|---------------|----------------|
| **Multi-tenancy** completo (membros em várias clínicas, troca de clínica) | **Isolamento obrigatório (SaaS), modelo simples:** toda tabela de negócio tem `clinic_id`; o `clinic_id` vem do JWT; toda consulta `sqlc` recebe `clinic_id`; **teste de isolamento para cada consulta**. Um usuário pertence a **uma** clínica. Row-Level Security avaliada no TDD da Fase 0. | Quando um mesmo usuário precisar atuar em mais de uma clínica. |
| **RBAC** com permissões por módulo, namespaces e curingas (`*`, `modulo.*`) | **Três papéis fixos** (`admin`, `dentista`, `recepcao`) e um middleware `RequireRole(...)`. O frontend esconde menus pelo papel. | Quando um cliente pedir papel customizado ou permissão fina (ex.: "recepção vê pagamentos mas não estorna"). |
| **Barramento de eventos** com ~95 tipos centralizados | **Não existe.** Um serviço chama o outro diretamente dentro da mesma transação. A linha do tempo do paciente é uma **consulta** (união de tabelas), não um consumidor de eventos. | Quando o mesmo fato precisar disparar 3+ reações independentes, ou reações assíncronas (e-mail, WhatsApp) — aí entra uma fila (`river`) com jobs enfileirados na mesma transação. |
| **Registro de módulos** (instalar/desinstalar em runtime, estado no banco) | **Não existe.** Tudo é compilado junto. Recursos opcionais são ligados por **flags nas configurações da clínica**. | Somente se houver marketplace de plugins de terceiros. Provavelmente nunca. |
| **Contrato de módulo** (manifesto, `depends`, slots, tools de IA) | **Convenção de pacotes Go:** `internal/<dominio>/{handler,service,store}.go`. O compilador já impede ciclos de import; a direção permitida fica documentada. | Não há gatilho previsto — a convenção de pacotes é suficiente. |
| **Migrações por módulo** (branch/tabela de versão por módulo) | **Um único diretório** `migrations/` com `goose`, linear. | Não há gatilho previsto sem registro de módulos. |
| **Worker de jobs** e **e-mail** no núcleo | **E-mail transacional simples** (verificação de conta e recuperação de senha) enviado direto por um provedor SMTP, sem fila. Worker fora do MVP. | Primeira entrega com lembretes por e-mail. |
| **Armazenamento de arquivos** com interface S3 | **Fora do MVP.** | Entrega de documentos do paciente (disco local primeiro). |
| **PDF via Gotenberg** | **Impressão pelo navegador** (página de impressão com CSS `@media print`). | Quando for preciso enviar PDF por e-mail ou guardar o PDF gerado. |
| **Contrato REST idêntico ao atual** | **Não é requisito.** A API é desenhada para o novo produto, mais simples. | — |

**Resultado:** a Fase 0 cai de um projeto de meses para **1–2 semanas**.

---

## Stack enxuta

| Necessidade | Escolha no MVP |
|-------------|----------------|
| Linguagem | Go 1.27+ |
| HTTP | `net/http` + `chi` |
| Banco | PostgreSQL + `pgx` + `sqlc` |
| Migrações | `goose` (um diretório) |
| Autenticação | JWT (`golang-jwt`) com access + refresh, senha com `bcrypt` |
| Validação | `go-playground/validator` |
| Configuração | variáveis de ambiente (`caarlos0/env`) |
| Logs | `log/slog` |
| Testes | `testing` + `testify` + `testcontainers-go` |
| Lint | `golangci-lint` |
| Frontend | **Nuxt 4 + Nuxt UI 4 + TypeScript em um único app** (sem layers por módulo), com design system e componentes copiados do DentalPin e adaptados |
| E-mail | Provedor SMTP transacional |
| Deploy | Contêineres (api, frontend) + PostgreSQL gerenciado com backup |
| Monitoramento | Captura de erros e verificação de disponibilidade |

**Adiados:** `river`, Gotenberg, S3, `disintegration/imaging`, OpenAPI gerado.

### Estrutura de pastas

```
cmd/api/                 # main: config, rotas, servidor
internal/
  platform/              # db, auth (JWT, papéis), http (erros, paginação), config
  clinic/                # clínica, usuários, salas
  patients/              # pacientes, notas simples
  catalog/               # tratamentos e categorias
  agenda/                # consultas
  budgets/               # orçamentos
  payments/              # pagamentos
migrations/              # goose, linear
web/                     # app Nuxt
```

Direção de dependência (documentada, o compilador impede ciclos):
`agenda → patients → clinic`, `budgets → patients, catalog`,
`payments → budgets, patients`.

---

## Fase 0 — Esqueleto (2–3 semanas)

- Repositório, `Makefile` (`run`, `test`, `lint`, `migrate`, `sqlc`, `seed`),
  Docker Compose, CI (lint + testes + build).
- `internal/platform`: config, logs, health check, conexão com o banco,
  transação, paginação, formato padrão de erro (400/401/403/404/409/422).
- Autenticação: login, refresh, hash de senha, middleware JWT que coloca
  `user_id`, `clinic_id` e `role` no contexto.
- Autorização: `RequireRole("admin", "dentista")`.
- Isolamento por clínica: helper de teste que cria duas clínicas e prova que
  uma não enxerga os dados da outra; decisão sobre Row-Level Security.
- Utilitários Brasil: validação de CPF/CNPJ, formatação BRL, fuso
  `America/Sao_Paulo`.
- Endpoint `/me`.
- Frontend: app Nuxt com o **design system copiado do DentalPin** (tokens,
  `app.config.ts`, componentes base) seguindo o
  [design-system.md](./design-system.md), layout, tela de login e menu por
  papel.
- Comando `seed demo` portado dos dados pt-BR do DentalPin: clínica em São
  Paulo e equipe nos 3 papéis.

**Pronto quando:** login funciona de ponta a ponta, uma rota protegida por
papel responde só com dados da clínica do usuário, e o CI está verde.

---

## MVP — 4 entregas (≈ 7–11 semanas, 1 dev)

Meta do MVP: **uma clínica de 1 a 3 dentistas opera o dia inteiro no
sistema** — cadastra o paciente, marca a consulta, registra o atendimento,
faz o orçamento e recebe o pagamento.

### M1 — Clínica e pacientes (2–3 semanas)

- **Cadastro SaaS:** nova clínica se cadastra, cria o admin, confirma o
  e-mail e recebe o catálogo padrão.
- Recuperação de senha por e-mail.
- Dados da clínica: razão social, CNPJ (ou CPF do autônomo), CRO do
  responsável técnico, endereço com CEP.
- Usuários da equipe com papel fixo; CRO dos dentistas.
- Salas de atendimento.
- Pacientes: cadastro com CPF, data de nascimento, telefone/WhatsApp +55,
  e-mail e endereço com CEP; edição, busca por nome/CPF/telefone, listagem,
  arquivamento (sem exclusão).
- Ficha do paciente (dados + contato + observações).
- Seed: ~15 pacientes de demonstração.

**Pronto quando:** o admin configura a clínica e a equipe, e a recepção
cadastra e encontra pacientes.

### M2 — Agenda (2–3 semanas)

- Calendário semanal e diário por sala/profissional (criar, mover,
  redimensionar, cancelar).
- Estados da consulta: agendada → confirmada → chegou → em atendimento →
  concluída, com falta e cancelamento.
- Criação rápida de paciente pela agenda.
- **Nota da visita** em texto livre na consulta.
- Horário de funcionamento **simples** (dias e horas fixos da semana, sem
  exceções).

**Pronto quando:** a recepção opera a agenda do dia e o dentista registra
uma nota em cada atendimento.

### M3 — Catálogo e orçamentos (2–3 semanas)

- Catálogo de tratamentos com categoria e preço em BRL (sem IVA); catálogo
  padrão (portado do seed do DentalPin) carregado no cadastro da clínica.
- Orçamento com itens do catálogo, dente (número FDI em texto), desconto e
  total.
- Estados: rascunho → apresentado → aceito / recusado.
- Impressão do orçamento pelo navegador.
- Orçamentos na ficha do paciente.
- Seed: orçamentos de demonstração em vários estados.

**Pronto quando:** o dentista monta o orçamento, imprime, e marca como
aceito ou recusado.

### M4 — Pagamentos (1–2 semanas)

- Registro de pagamento vinculado a um orçamento (forma, valor, data).
  Formas: PIX, dinheiro, débito, crédito (com parcelas), boleto,
  transferência.
- Saldo do orçamento (total, pago, pendente).
- Estorno simples (lançamento negativo com motivo).
- Extrato do paciente.
- Relatório simples: recebido no período por forma de pagamento.
- Seed: pagamentos de demonstração.

**Pronto quando:** a clínica sabe quanto cada paciente pagou e deve, e quanto
recebeu no mês.

### Lançamento do MVP (1–2 semanas)

- Backup automático do banco e teste de restauração.
- Monitoramento de erros e disponibilidade; logs sem dados pessoais.
- Revisão de segurança (isolamento entre clínicas, senhas, CORS, rate limit
  no login e no cadastro).
- LGPD: termos de uso, política de privacidade, contrato de operador de
  dados, exportação e exclusão dos dados de uma clínica.
- Validação ponta a ponta com os dados de demonstração; em seguida, primeira
  clínica real em período de teste.

---

## Pós-MVP — entregas incrementais

Cada item é uma entrega de 1 a 3 semanas, independente, priorizada pelo que
as primeiras clínicas pedirem. A ordem abaixo é uma sugestão; a entrega 0 (cobrança) vem antes de começar a cobrar.

| # | Entrega | Inclui | Evolução técnica que traz |
|---|---------|--------|---------------------------|
| 0 | Cobrança da assinatura | Planos, período de teste, cobrança recorrente por PIX/cartão via gateway, bloqueio por inadimplência | Integração com gateway de pagamento |
| 1 | Histórico clínico | Histórico médico, alergias e medicamentos com alerta no cabeçalho, contato de emergência, responsável legal | — |
| 2 | Odontograma | Mapa FDI (permanente e decídua), estado por dente e superfície, tratamentos por dente | — |
| 3 | Orçamento ligado ao odontograma | Itens por dente/superfície vindos do odontograma; marcar tratamento realizado atualiza o orçamento | — |
| 4 | Documentos do paciente | Upload, download, arquivamento | Armazenamento de arquivos (disco local) |
| 5 | Horários avançados | Exceções da clínica (feriados), jornada e ausências dos profissionais, disponibilidade na agenda | — |
| 6 | Lembretes por e-mail | Lembrete de consulta, consentimento do paciente, modelos de mensagem, histórico de envios | **Fila de jobs (`river`)** e SMTP |
| 7 | Orçamento avançado | Versões, lembretes, expiração, PDF enviado por e-mail, assinatura na clínica | Geração de PDF |
| 8 | Linha do tempo do paciente | Consultas, notas, orçamentos, pagamentos e documentos em ordem cronológica | Consulta de união; eventos só se houver 3+ fontes assíncronas |
| 9 | Planos de tratamento | Plano com sessões e profissional por item, ciclo de vida, geração do orçamento a partir do plano | — |
| 10 | Retornos | Lista mensal, tentativas de contato, vínculo com consulta, sugestões por tipo de tratamento | Job agendado |
| 11 | Pagamentos avançados | Um pagamento distribuído entre orçamentos, crédito em conta, realocação | — |
| 12 | Relatórios | Painel, ocupação da agenda, conversão de orçamentos, recebimentos e inadimplência | — |
| 13 | NFS-e | Emissão de nota fiscal de serviço pelo padrão nacional ou municipal, via provedor de API de notas (a avaliar com contador) | Integração com provedor fiscal |
| 14 | Notas clínicas completas | Tipos de nota, modelos, vínculo a dente, anexos | Anexos genéricos |
| 15 | Galeria de imagens | Fotos e radiografias, miniaturas, comparação antes/depois | Processamento de imagem |
| 16 | Permissões finas | Permissões por ação configuráveis por papel | **Evolução do RBAC** |
| 17 | WhatsApp | Lembretes por modelos aprovados | Canal adicional na fila |
| 18 | Periodontograma | Exame SEPA, índices, comparação | — |
| 19 | Assistente de IA | Consultas e ações com confirmação, mascaramento de dados | Camada de ferramentas sobre os serviços |
| 20 | Importação de dados | Migração de outros sistemas usados no Brasil | — |
| 21 | Multi-clínica | Usuário em várias clínicas, troca de clínica | **Evolução do multi-tenancy** |
| 22 | Convênios odontológicos | Tabela de preços por convênio, guias, TISS/TUSS (se o produto atender clínicas com convênio) | — |
| 23 | Financeiro | Contas a receber (parcelas do orçamento, saldo de orçamento aceito e cobranças de visita) e contas a pagar (categorias, repetição mensal, anexo), indicadores, atraso por faixa, exportação CSV e seed de demonstração | Dois domínios novos, `receivables` e `payables` (`docs/adr/0013-financeiro-receber-e-pagar.md`) |

---

## Gatilhos para evoluir a arquitetura

A complexidade retirada do MVP volta **só** quando um destes gatilhos
acontecer, e cada retorno é registrado em um ADR.

| Peça | Gatilho | Primeira forma a adotar |
|------|---------|-------------------------|
| Fila de jobs | Primeira ação assíncrona (e-mail, lembrete, job agendado) | `river` com job enfileirado na mesma transação do fato |
| Eventos internos | Um mesmo fato com 3+ reações em pacotes diferentes | Interface simples de publicar/assinar em memória, com poucos tipos |
| Permissões finas | Pedido real de cliente por papel customizado | Tabela `role_permissions` com ações por domínio, sem curingas |
| Multi-clínica | Um usuário precisa acessar mais de uma clínica | Tabela `memberships` e troca de clínica no token |
| Recursos opcionais | Uma funcionalidade não serve a todas as clínicas | Flag em `clinic_settings` |
| Plugins | Terceiros querem estender o produto | Reavaliar; fora do horizonte atual |

---

## O que reaproveitar do DentalPin

Repositório de origem: `/Users/mac01/workspace/dentalpin`
(`github.com/martinezsalmeron/dentalpin`). Copiar é permitido; tudo que vem
de lá é **adaptado** às convenções do `AGENTS.md`.

| Reaproveitar | Como |
|--------------|------|
| Funcionalidades | [features.md](./features.md) como backlog |
| Regras de negócio | Estados de consulta, orçamento e plano; cálculo de saldo e distribuição de pagamento — portados de Python para Go |
| Modelo de domínio | Tabelas atuais como base do schema novo, simplificado e adaptado ao Brasil |
| Design system | Tokens, `app.config.ts`, componentes base e [design-system.md](./design-system.md) |
| Telas e componentes | Cópia do Nuxt (calendário, ficha, formulários), sem layers nem slots |
| Textos | `pt.json` como base dos textos pt-BR |
| Dados de demonstração | `demo_data.py` (pt) e `catalog/seed.py` portados para o `seed demo` |

**Não trazer:** registro de módulos, manifesto, slots, barramento de
eventos, RBAC com namespaces, migrações por módulo, IVA, Verifactu.

## Critério de pronto de cada entrega

- Testes de integração com PostgreSQL real, incluindo um teste que prova o
  isolamento por `clinic_id` nas novas consultas.
- Migração `goose` aplicada e reversível.
- Tela funcionando no frontend, revisada lado a lado com a tela equivalente
  do DentalPin, e captura Playwright guardada como referência visual.
- Dados de demonstração da entrega incluídos no `seed demo`.
- Deploy feito.
- CHANGELOG atualizado.

---

## Pendências (fora do código)

- Resolver a licença do DentalPin antes do lançamento comercial (RFC
  seção 2.1) e revisão jurídica da LGPD.
- Validar com contador se o MVP pode operar sem NFS-e.
- Decidir se o produto atende clínicas com convênio (entrega 22).
- Conseguir uma primeira clínica real para usar o sistema após o MVP.

## Estimativa

| Etapa | Duração (1 dev) |
|-------|-----------------|
| Fase 0 — Esqueleto | 2–3 semanas |
| M1 — Clínica e pacientes | 2–3 semanas |
| M2 — Agenda | 2–3 semanas |
| M3 — Catálogo e orçamentos | 2–3 semanas |
| M4 — Pagamentos | 1–2 semanas |
| Lançamento | 1–2 semanas |
| **Total até o MVP** | **≈ 11–16 semanas** |

Confiança baixa: a estimativa ainda não foi validada com uma entrega real.
Recalibrar ao fim do M1.

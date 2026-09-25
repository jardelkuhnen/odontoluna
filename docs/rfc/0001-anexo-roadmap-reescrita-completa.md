# Roadmap — Reescrita do DentalPin em Go

> **Histórico.** Opção 1 da [RFC 0001](./0001-produto.md), não escolhida. O plano vigente é o [roadmap do MVP](../roadmap.md).

Plano de fases para implementar em **Go** todas as funcionalidades listadas em
[`docs/features.md`](../features.md).

## Premissas

- **Backend em Go**; o **frontend Vue/Nuxt atual é reaproveitado**.
- O **contrato da API REST é mantido** (`/api/v1/<módulo>/...`, envelopes
  `ApiResponse` / `PaginatedApiResponse`, códigos HTTP). Assim o frontend
  funciona sem reescrita e cada fase pode ser validada nas telas existentes.
- **Monolito modular**: cada módulo de negócio é um pacote isolado com
  manifesto, dependências declaradas, permissões, eventos e migrações próprias
  (mesmo contrato arquitetural do projeto atual).
- **PostgreSQL** continua como banco; o schema atual serve de referência.
- Cada fase só termina com testes automatizados e documentação atualizada.

## Stack proposta

| Necessidade | Escolha |
|-------------|---------|
| Linguagem | Go 1.23+ |
| HTTP / roteamento | `net/http` + `chi` |
| Banco de dados | `pgx` (driver) + `sqlc` (queries tipadas) |
| Migrações | `goose` com um diretório/tabela de versão por módulo |
| Autenticação | JWT (`golang-jwt`), access + refresh token |
| Validação | `go-playground/validator` |
| Configuração | variáveis de ambiente (`caarlos0/env`) |
| Logs | `log/slog` (JSON estruturado) |
| Jobs agendados / filas | `river` (fila sobre PostgreSQL) |
| PDF | Gotenberg (HTML → PDF) |
| Imagens | `disintegration/imaging` + leitura de EXIF |
| Documentação da API | OpenAPI gerado a partir do código |
| Testes | `testing` + `testify` + `testcontainers-go` (Postgres real) |
| Lint | `golangci-lint` |
| Contêineres | Docker Compose (api, db, frontend, gotenberg) |

---

## Fase 0 — Estruturação do projeto

**Objetivo:** criar a base técnica sobre a qual todos os módulos serão
construídos.

### Repositório e ferramentas
- Estrutura de pastas: `cmd/api`, `cmd/worker`, `cmd/cli`, `internal/core`,
  `internal/modules/<nome>`, `migrations` por módulo.
- `Makefile` com `run`, `test`, `lint`, `migrate`, `sqlc`, `seed`.
- Docker Compose para desenvolvimento local.
- Pipeline de CI: lint, testes, build da imagem, verificação de migrações.
- Convenções: Conventional Commits, revisão obrigatória, padrão de erros.

### Núcleo da aplicação (`internal/core`)
- Configuração, logs estruturados, health check, desligamento gracioso.
- Conexão com o banco, transações e helpers de paginação/filtros.
- Envelopes de resposta e mapeamento padronizado de erros (400/401/403/404/409/422).
- **Multi-tenancy:** contexto da clínica em toda requisição; toda consulta
  filtra por `clinic_id` (garantido por testes).
- **Autenticação:** login, refresh token, hash de senha, middleware JWT.
- **RBAC:** papéis, permissões com namespace por módulo e curingas
  (`*`, `modulo.*`), middleware `RequirePermission`.
- **Barramento de eventos** interno (publicar/assinar) com tipos de evento
  centralizados.
- **Contrato de módulo:** interface com manifesto (nome, versão,
  dependências, instalável, removível, permissões por papel), rotas,
  permissões, handlers de eventos, migrações e ferramentas de IA.
- **Registro de módulos:** valida dependências, aplica migrações por módulo,
  guarda o estado (instalado/desinstalado) no banco.
- Armazenamento de arquivos (disco local, com interface para S3).
- Worker de jobs (fila e agendamentos).
- Envio de e-mail (SMTP) como serviço do núcleo.

### Integração com o frontend
- Apontar o Nuxt para a nova API e validar login e navegação.
- Endpoint `/me` com usuário, clínica e permissões.

**Pronto quando:** um módulo de exemplo é instalado, expõe um endpoint
protegido por permissão e isolado por clínica, publica um evento e tem teste
de integração passando no CI.

---

## Fase 1 — Acesso, clínica, equipe e catálogo

- Configuração inicial da clínica (assistente de primeiro acesso).
- Login e sessão de usuário.
- Dados da clínica.
- Gestão de usuários e profissionais.
- Controle de permissões por papel.
- Gabinetes (salas de atendimento).
- Gestão de módulos (listar, instalar, atualizar, desinstalar).
- **Catálogo:** tratamentos, categorias e tipos de IVA.

**Pronto quando:** o administrador configura a clínica, cadastra a equipe,
as salas e o catálogo de tratamentos pelo frontend.

---

## Fase 2 — Pacientes e histórico clínico

- Cadastro, busca, listagem e arquivamento de pacientes.
- Ficha do paciente.
- Histórico médico, alergias e medicamentos (com alertas).
- Contato de emergência e responsável legal.
- Documentos do paciente (upload, download, arquivamento).
- Linha do tempo do paciente (consumidor de eventos; cresce a cada fase).

**Pronto quando:** a recepção cadastra pacientes e a equipe clínica registra
histórico médico e documentos, com auditoria das alterações sensíveis.

---

## Fase 3 — Agenda e horários

- Calendário de consultas (criar, mover, redimensionar, cancelar).
- Fluxo da consulta (agendada → confirmada → chegou → em atendimento →
  concluída, faltas e cancelamentos).
- Criação rápida de paciente pela agenda.
- Horário de funcionamento da clínica e exceções.
- Horários e ausências dos profissionais; cálculo de disponibilidade.

**Pronto quando:** a clínica opera o dia inteiro pela agenda respeitando
horários da clínica e dos profissionais.

---

## Fase 4 — Diagnóstico e notas clínicas

- Odontograma (FDI, dentes, superfícies, condições).
- Histórico do odontograma por data e por dente.
- Registro de tratamentos por dente e marcação como realizados.
- Notas clínicas (administrativas, diagnóstico, tratamento, plano,
  consulta), com modelos e anexos.
- Nota da visita na consulta.

**Pronto quando:** o dentista registra o diagnóstico e os tratamentos
realizados durante a consulta.

---

## Fase 5 — Planos de tratamento e orçamentos

- Criação de orçamentos com itens do catálogo, dentes, descontos e IVA.
- Ciclo de vida do orçamento, lembretes e expiração automática.
- PDF do orçamento.
- Envio e aceite pelo paciente via link público com verificação em duas etapas.
- Aceite com assinatura na clínica.
- Renegociação e versões.
- Criação de plano de tratamento e ciclo de vida do plano.
- Sessões e profissional por item.
- Caixa de entrada de planos e funil de acompanhamento.
- Sincronização plano ↔ orçamento via eventos.

**Pronto quando:** um plano gera o orçamento, o paciente o aceita e o plano
passa a ativo; tratamentos realizados atualizam plano e orçamento.

---

## Fase 6 — Pagamentos e faturamento

- Registro de pagamentos, distribuição entre orçamentos e crédito em conta.
- Realocação de pagamentos e reembolsos.
- Extrato do paciente (pago / pendente / realizado).
- Séries de faturação.
- Emissão de faturas livres ou a partir de orçamento aceito.
- PDF e envio da fatura por e-mail.
- Notas de crédito e anulação.

**Pronto quando:** o ciclo financeiro completo (orçamento → pagamento →
fatura → nota de crédito) funciona com valores consistentes e testados.

---

## Fase 7 — Comunicação e retornos

- Notificações por e-mail disparadas por eventos (fila com reenvio).
- Modelos de mensagem.
- Preferências e consentimento do paciente.
- Histórico de envios.
- Lista de retornos, registro de tentativas de contato e exportação CSV.
- Vínculo automático do retorno com a consulta.
- Sugestões de retorno após tratamentos e consultas.

**Pronto quando:** pacientes recebem lembretes conforme o consentimento e a
recepção trabalha a lista mensal de retornos.

---

## Fase 8 — Relatórios e exportação contábil

- Painel de relatórios.
- Relatórios de faturamento, orçamentos, agenda/ocupação e pagamentos.
- Exportação para contabilidade (ZIP com CSV de faturas e pagamentos).

**Pronto quando:** a gestão acompanha os indicadores da clínica e entrega os
dados do período ao contador sem retrabalho manual.

---

## Fase 9 — Módulos opcionais

- Galeria de fotos e radiografias, com miniaturas e EXIF.
- Comparação antes/depois e anexos em outros registros.
- Periodontograma (padrão SEPA, índices e comparação entre exames).
- Verifactu: envio à AEAT, certificado digital, mapeamento de IVA, fila e
  registros encadeados.
- WhatsApp: integração via Kapso, modelos aprovados e conversas.

**Pronto quando:** cada módulo instala e desinstala sem afetar os demais
(teste de ida e volta no CI).

---

## Fase 10 — Assistente de IA

- Ferramentas de IA expostas por cada módulo (reaproveitando os serviços,
  filtradas por clínica e por permissão).
- Copilot: chat com streaming (SSE) e confirmação antes de alterações.
- Pendências e sugestões proativas.
- Supervisão: fila de aprovação, auditoria, métricas e limite de gastos.
- Proteção de dados sensíveis (mascaramento de PII antes de enviar ao LLM).

**Pronto quando:** o assistente responde e executa ações com as mesmas
permissões do usuário, com toda ação registrada em auditoria.

---

## Fase 11 — Migração de dados e entrada em produção

- Importação de outro sistema (arquivos do dental-bridge) com validação,
  pré-visualização e progresso.
- Migração dos dados da instalação atual do DentalPin para o novo backend.
- Testes de carga, revisão de segurança e backups/restauração.
- Execução em paralelo (homologação) e virada para produção.

**Pronto quando:** as clínicas existentes operam no backend em Go sem perda
de dados, e o backend antigo é desligado.

---

## Visão geral das dependências

```
Fase 0 Estruturação
  └─ Fase 1 Acesso, equipe, catálogo
       └─ Fase 2 Pacientes e histórico clínico
            └─ Fase 3 Agenda e horários
                 └─ Fase 4 Diagnóstico e notas
                      └─ Fase 5 Planos e orçamentos
                           └─ Fase 6 Pagamentos e faturamento
                                ├─ Fase 7 Comunicação e retornos
                                ├─ Fase 8 Relatórios e exportação
                                └─ Fase 9 Módulos opcionais
                                     └─ Fase 10 Assistente de IA
                                          └─ Fase 11 Migração e produção
```

As fases 7, 8 e 9 são independentes entre si e podem ser feitas em paralelo.

# ADR 0001 — Guardrails para agentes

- **Status:** aceito
- **Data:** 2026-09-24

## Contexto

O código do OdontoLuna é escrito em boa parte por agentes (AGENTS.md §14).
O AGENTS.md orienta *antes* da ação, mas não garante nada: o agente pode
esquecer uma regra. As regras mais caras de violar são justamente as que o
compilador não vê: isolamento por `clinic_id` (§6), código gerado pelo sqlc e
migrações imutáveis (§9) e direção das camadas (§5).

## Decisão

Adotar sensores determinísticos em três momentos, todos com os mesmos
scripts, para que agente, pessoa e CI vejam o mesmo resultado:

| Momento | Onde | O quê |
|---------|------|-------|
| Antes de editar | `.claude/settings.json` (`permissions.deny`) e `scripts/hooks/pre-edit.sh` | Bloqueia edição de `api/internal/db/**`, de migração já na `develop` e de `.env`; bloqueia comandos git destrutivos e push direto para `develop` e `main` |
| Depois de editar | `scripts/hooks/post-edit.sh` | Só o arquivo alterado: `check-tenancy`, `check-migrations`, `gofmt` + `go vet`, `eslint` |
| Ao encerrar | `scripts/hooks/stop-gate.sh` | Só a parte alterada: build, vet, golangci-lint, testes, lint e testes do web, drift do sqlc |
| No PR | `.github/workflows/ci.yml` | Tudo, sempre. É o portão que vale; hooks locais podem ser contornados |

Invariantes em `scripts/`:

- `check-tenancy.sh`: toda query de negócio tem `clinic_id = @clinic_id`
  (INSERT: coluna `clinic_id`). Exceção explícita com
  `-- tenancy: exempt <motivo>` dentro da query.
- `check-migrations.sh`: `-- +goose Down` não vazio; toda `create table` de
  negócio com `clinic_id ... references clinics` e índice começando por
  `clinic_id`; na CI, migrações já na base não mudam e toda migração nova
  tem versão maior que a maior da base.
- `check-sqlc-drift.sh`: `make sqlc` não altera `api/internal/db`.

Camadas (§5) via `depguard`, já incluído no `golangci-lint` (sem dependência
nova), em `api/.golangci.yml`.

## Fora do escopo (por ora)

- Verificar automaticamente se todo endpoint tem teste de isolamento: por
  análise estática seria heurística frágil. Fica no checklist da §13 e na
  revisão.
- Revisão por LLM em hook: lenta e não determinística; usar `/code-review`
  antes do PR.
- Impedir que um domínio use o repository de outro: em Go, repository e
  service ficam no mesmo pacote, então o import não distingue. Fica na
  revisão.

## Consequências

- Hooks dependem de `jq`; sem ele, os hooks não fazem nada (a CI continua
  valendo).
- Ferramentas ausentes (`sqlc`, `golangci-lint`, `node_modules`) fazem o
  hook pular aquela verificação, nunca bloquear.
- O `Stop` pode levar minutos quando há testes de integração; o limite é
  900 s.
- Tabela nova sem `clinic_id` exige anotação explícita com motivo, visível no
  diff e na revisão.

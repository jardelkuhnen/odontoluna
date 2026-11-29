# Banco de dados

Detalhe da antiga §9 do [`AGENTS.md`](../AGENTS.md). As regras de
`clinic_id` (multi-tenancy) estão no próprio AGENTS.md.

- Nomes em inglês, `snake_case`, tabelas no plural.
- PK `id uuid primary key default gen_random_uuid()`.
- `created_at timestamptz not null default now()`,
  `updated_at timestamptz not null default now()` (atualizado pela query).
- **Nada de dados de paciente é apagado:** arquivamento com
  `archived_at timestamptz null`. Listagens padrão filtram `archived_at is null`.
- Estados como `text` + `check` (ex.:
  `status text not null check (status in ('scheduled','confirmed',...))`),
  espelhados em constantes no `model.go`.

## Migrações

- `goose` em SQL, sempre com `-- +goose Down` funcional. Uma migração nunca
  é editada depois de mesclada; corrigir com outra.
- Migração nova sempre com `make -C api migration name=<nome>` (usa o
  `goose create`): a versão é um timestamp UTC
  (`YYYYMMDDHHMMSS_nome.sql`), nunca o próximo número sequencial. As
  antigas `00001`–`00012` ficam como estão.
- A versão precisa ser maior que a maior da branch-base do PR (`develop`;
  `main` em hotfix, ver [git-workflow.md](git-workflow.md)): o `migrate up`
  recusa migração fora de ordem e a CI (`scripts/check-migrations.sh`)
  reprova o PR. Se a branch-base recebeu uma migração mais nova que a sua,
  recrie a sua com o comando acima.
- Depois de alterar `db/queries` ou migrações: `make -C api sqlc`. O código
  em `internal/db` é gerado e não é editado à mão (o hook `pre-edit` bloqueia).
- Aplicar ou conferir migrations em banco local ou de teste: skill
  `odontoluna-migrations` (`.claude/skills/odontoluna-migrations/SKILL.md`).
  Ela exige o ambiente `local` ou `teste`, preserva alterações locais,
  consulta pendências e só então executa `status`, `up` e `status` no destino
  autorizado. `make -C api migrate` continua o atalho local: carrega o `.env`
  e só faz `up`. Nenhuma das duas autoriza produção.

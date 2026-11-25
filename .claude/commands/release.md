---
description: Prepara a release do OdontoLuna (branch release/AAAA-MM-DD a partir da develop + PR para a main). Merge, backport, tag e deploy ficam com a pessoa.
argument-hint: "[AAAA-MM-DD] (padrão: hoje)"
allowed-tools: Bash(git fetch:*), Bash(git log:*), Bash(git ls-remote:*), Bash(git describe:*), Bash(git diff:*), Bash(git rev-parse:*), Bash(git switch:*), Bash(git push -u origin release/*), Bash(gh run list:*), Bash(gh pr create:*), Bash(gh pr view:*), Bash(date:*)
---

Prepare a release seguindo `docs/git-workflow.md` ("Release, passo a passo").
Faça **somente** os passos 1 e 2 de lá (criar a branch e abrir o PR). Não
mescle, não crie tag, não faça backport e não faça deploy: isso é da pessoa.

Data da release: `$ARGUMENTS`. Se vier vazia, use a data de hoje
(`date +%Y-%m-%d`).

## 1. Conferir o estado

- `git fetch origin --tags`
- Nome da branch: `release/<data>`. Se já existir na origem
  (`git ls-remote --heads origin 'release/<data>*'`), use o próximo sufixo
  livre (`release/<data>-2`, `release/<data>-3`, ...), como já é feito no
  repositório.
- O que entra: `git log --oneline --no-merges origin/main..origin/develop`.
  Se a lista estiver vazia, **pare**: não há nada para lançar.
- CI da ponta da develop (workflow `ci.yml`, de `.github/workflows/ci.yml`):
  `git rev-parse origin/develop` e
  `gh run list --workflow ci.yml --branch develop --limit 1 --json databaseId,headSha,status,conclusion,url`.
  Siga só se o run for do commit da ponta (`headSha` igual ao
  `origin/develop`), com `status` `completed` e `conclusion` `success`.
  Em andamento, na fila, de outro commit, sem run ou com falha: **pare** e
  mostre o run.

## 2. Criar a branch

- `git switch -c release/<nome> origin/develop`
- `git push -u origin release/<nome>`

## 3. Abrir o PR para a `main`

- Base `main`, head `release/<nome>`, título `chore(release): <nome sem o prefixo release/>`.
- Corpo (pt-BR):
  - **O que entra:** commits de `origin/main..origin/develop` agrupados em
    Funcionalidades (`feat`), Correções (`fix`) e Outros, com os
    `Refs: JBK-*` encontrados nas mensagens.
  - **Migrações novas:** arquivos de `api/db/migrations` alterados desde a
    última tag (`git describe --tags --abbrev=0 origin/main` e
    `git diff --name-only <tag>..origin/develop -- api/db/migrations`), ou
    "nenhuma".
  - O checklist da seção 4.
- `gh pr create --base main --head release/<nome> --title "..." --body-file -`

## 4. Devolver o checklist da pessoa (não executar)

- [ ] Mesclar o PR na `main` com a CI verde
- [ ] Abrir o PR de backport `main` → `develop` e mesclar
- [ ] Criar a tag a partir da `main`
- [ ] Publicar o último commit da `main`: API no Render (Manual Deploy) e
      web com `cd web && vercel --prod` (`docs/deploy-teste.md`)

Termine com o link do PR e esse checklist.

# CI no runner self-hosted do Mac

Quando a cota do GitHub Actions (plano Free) acaba, o CI pode rodar no Mac do
Jardel sem mudar nenhum workflow: basta uma variável de repositório. Apagar a
variável devolve tudo ao `ubuntu-latest`.

**Estado atual:** desligado. A variável `CI_RUNNER` foi apagada em
2026-11-20 e o CI voltou ao `ubuntu-latest`.

## Como funciona

Todo job de `.github/workflows/ci.yml` usa:

```yaml
runs-on: ${{ vars.CI_RUNNER || 'ubuntu-latest' }}
```

| `CI_RUNNER` | Onde roda |
|-------------|-----------|
| não definida (padrão) | GitHub (`ubuntu-latest`) |
| `odontoluna-mac` | Runner do Mac (`mac01-odontoluna`) |

O runner `mac01-odontoluna` tem os labels `self-hosted`, `macOS`, `X64` e
`odontoluna-mac`, e roda como serviço `launchd` em `~/actions-runner`.

## Ligar e voltar

Settings → Secrets and variables → Actions → Variables, ou pela CLI:

```bash
gh variable set CI_RUNNER --body odontoluna-mac   # CI vai para o Mac
gh variable delete CI_RUNNER                      # volta para o ubuntu-latest
```

A variável vale para as próximas execuções; job já na fila não muda de
runner (cancele e rode de novo).

## Requisitos para o Mac estar apto

- Mac ligado, acordado e com o serviço do runner ativo
  (`cd ~/actions-runner && ./svc.sh status`). **Com a variável ligada e o Mac
  fora do ar, os jobs ficam na fila sem erro**: apague a variável.
- Colima rodando (`colima status`). Os testes de integração sobem Postgres
  com testcontainers; o `~/actions-runner/.env` já define `DOCKER_HOST`,
  `TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE` e `TESTCONTAINERS_HOST_OVERRIDE`
  (ver AGENTS.md §12, "Testcontainers no Colima").
- Go, Node e `sqlc` vêm das actions (`setup-go`, `setup-node`,
  `setup-sqlc`); o `vxlint` é baixado da release fixada pelo próprio passo
  (darwin/linux, amd64/arm64); nada a instalar à mão.

## Limites

- **Um job por vez.** O runner é único, então `guardrails`, `api`, `bench` e
  `web` rodam em fila, não em paralelo. O PR demora mais que no GitHub.
- **Só repositório privado, sem PR de fork.** Workflow de PR executa código
  do PR no Mac; não ligue `CI_RUNNER` se o repositório virar público ou
  passar a receber PR de quem não é de confiança.
- **Runner persistente.** O workspace e o cache sobram entre execuções. Os
  passos precisam ser idempotentes (ex.: o `bench` limpa o worktree da base
  com `git worktree prune`).
- **Benchmarks não são comparáveis entre runners.** A comparação do `bench`
  é PR contra base na mesma execução, então vale; números do Mac contra os
  do GitHub não.
- **Scripts portáteis.** O Mac traz bash 3.2 e utilitários BSD (`sed`, `grep`,
  `awk`, `date`). Em `scripts/` não use `sed -i` sem sufixo, `grep -P`,
  `readlink -f`, `date -d`, `mapfile`, arrays associativos nem `${var^^}`;
  precisa funcionar nos dois sistemas.

## Atualizar ou trocar o runner

Remover e registrar de novo é feito em Settings → Actions → Runners (o token
de registro vem de lá e nunca é commitado). Depois de mexer, confira que o
runner aparece como *Idle* com o label `odontoluna-mac`.

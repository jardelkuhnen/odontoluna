# ADR 0017 — vxlint no lugar do golangci-lint; vxfmt e vxtest ficam de fora

- **Status:** proposto (10/12/2026)
- **Data:** 2026-12-10
- **Issue:** JBK-200

## Contexto

O [VXC](https://github.com/versatile-sh/vxc) (MIT) reúne três ferramentas Go:
`vxlint` (linter que lê o `.golangci.yml`), `vxfmt` (formatador compatível
com `gofmt`) e `vxtest` (preview: roda só os testes que a mudança pode
afetar). A JBK-200 pediu para avaliá-lo no OdontoLuna sem perder a fonte
única de configuração nem nenhuma regra, em especial as quatro regras de
camada do `depguard` e o `build-tags: [integration]`.

A avaliação usou a v0.4.0 (golangci-lint v2.14.0, Go 1.27.4, i7-9750H de 12
threads). Evidência completa na descrição do PR da JBK-200.

### Paridade do lint

- `vxc migrate -strict` sobre `api/.golangci.yml`: 7 itens migrados, nenhum
  parcial ou sem suporte (as quatro regras viram `import-policy` com os
  mesmos `files`, `allow`, `deny`, `list-mode: lax` e mensagens; o
  `build-tags: [integration]` é mantido).
- Árvore atual: os dois reportam 0 achados.
- Cópia descartável com oito violações (uma por regra de camada, `errcheck`,
  `govet` num arquivo `//go:build integration`, `staticcheck` e `unused`):
  saída **idêntica, byte a byte**, com e sem o golangci-lint no `PATH` (o
  vxlint não delega nada para essa configuração). Sem a tag na config, o
  achado do arquivo de integração some, então a tag é de fato aplicada.

### Tempo

| Medição (api/) | golangci-lint | vxlint |
|---|---|---|
| Cold (cache do linter vazio, `GOCACHE` quente) | 8,5 s / 1,8 GB | 5,1 s / 0,54 GB |
| Warm (sem mudança) | 1,3 s | 0,37 s |
| `GOCACHE` vazio também (como um runner novo) | 55 s / 2,1 GB | 5,4 s / 0,54 GB |
| Um pacote depois de editar um arquivo | 0,85 s | 0,56 s |

Na CI, o passo do `golangci-lint-action` levou de 69 s a 93 s nas últimas
execuções do job `api` (cerca de 30% do job).

`gofmt -l` no módulo leva 0,08 s e no arquivo editado ~0 s; o `vxfmt` dá o
mesmo resultado (inclusive sem `-s`), mas não tem ganho a oferecer.

### vxtest

Em quatro cenários (dois diffs reais da `develop`, um bug sintético em Go e
uma migração sintética) o `vxtest` não teve falso negativo e pegou as mesmas
falhas que o `go test`. Mas a seleção quase não reduz nada aqui: 26 arquivos
`handler_test.go` importam `internal/server`, que importa todos os domínios,
então qualquer mudança em Go seleciona 35 ou 36 dos 43 pacotes (93% a 100%
do tempo de teste registrado). O `go test` já tem cache próprio (0,8 s numa
segunda execução sem mudança) e o comando está em preview. Os testes de
reserva do `assist`, que têm prazo de 1 s, falharam uma vez sob carga tanto
no `vxtest` quanto no `go test` da suíte inteira, e passaram isolados: a
instabilidade é desses testes, não do `vxtest`.

### Maturidade

O repositório foi criado em 08/12/2026. A v0.4.0, de 10/12/2026, é a
primeira com arquivos de release; a v0.2.0 e a v0.3.0 foram retiradas. A
paridade vale para a versão fixada, não para as próximas.

## Decisão

1. **vxlint substitui o golangci-lint** na CI (`.github/workflows/ci.yml`),
   no `make -C api lint` e no hook `scripts/hooks/post-edit.sh` (no lugar do
   `go vet` do pacote editado, que já está dentro do grupo `govet` do
   vxlint).
2. **A configuração continua só em `api/.golangci.yml`.** O vxlint lê esse
   arquivo direto; não há `vxc.yml` nem `.vxlint.yml`. O golangci-lint, que
   o hook `Stop` do plugin `dev-harness` ainda roda, lê o mesmo arquivo.
3. A CI baixa o arquivo da release fixada e confere o SHA-256 do
   `SHA256SUMS` (fixado no workflow) e do pacote antes de rodar. Antes do
   lint ela roda `vxc migrate -strict`: se o `.golangci.yml` passar a pedir
   algo que o vxlint não cobre por completo, a CI falha em vez de perder a
   regra calada.
4. O hook usa o `go vet` quando o vxlint não está instalado.
5. **vxfmt fica de fora**: o `gofmt` continua no hook.
6. **vxtest fica de fora**, nem opt-in: não economiza tempo neste
   repositório e ainda está em preview.

## Consequências

- O passo de lint da CI cai de 69–93 s para alguns segundos (download de
  ~90 MB e um lint cold de ~5 s), o que poupa minutos do free tier.
- No hook, cada edição em Go passa a pegar camada (`depguard`),
  `staticcheck`, `errcheck` e `unused`, e também os arquivos
  `//go:build integration`, por cerca de 0,3 s a mais em cache quente.
- `make -C api tools` instala o vxlint fixado e mantém o golangci-lint,
  que o hook `Stop` do plugin usa e que serve de referência
  (`make -C api lint-golangci`).
- Para subir a versão: trocar `VXC_VERSION` no `api/Makefile` e
  `VXC_VERSION`/`VXC_SUMS_SHA256` na CI, e repetir a prova de paridade (as
  oito violações) com as duas ferramentas.
- Para reverter: devolver o passo `golangci/golangci-lint-action` à CI e
  `golangci-lint run ./...` ao `make lint`. A configuração não muda.
- Revisitar o vxtest quando os testes de handler deixarem de depender de
  `internal/server` inteiro ou quando o comando sair do preview.

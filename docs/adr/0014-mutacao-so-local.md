# ADR 0014 — Teste de mutação só local, nunca no pipeline

- **Status:** aceito (18/11/2026)
- **Data:** 2026-11-18
- **Issue:** JBK-148
- **Substitui:** [0012](0012-mutacao-so-em-release.md) e o item 4 da decisão
  do [0002](0002-testes-de-mutacao.md) ("A CI roda ambos no PR e bloqueia o
  merge abaixo do limite")

## Contexto

O ADR 0012 (JBK-130) tirou a mutação do PR, onde custava cerca de 22 min, e a
deixou só em branch `release/*`, pelo workflow `mutation-release.yml`, sobre o
diff desde a tag anterior. Na prática:

- O resultado nunca bloqueou nada. O repositório não tem proteção de branch,
  então um release vermelho era só um sinal; o `AGENTS.md` já dizia isso.
- Ele depende de minutos do GitHub Actions. Na release de 16/11/2026 o job
  nem iniciou (falha de billing da conta) e a tag `v1.1.1` saiu sem a
  medição.
- O custo era de até ~22 min por push em `release/*`, porque o `gremlins`
  v0.6.0 muta o módulo inteiro quando o diff não tem arquivo Go.
- A triagem prevista (um mutante vivo vira issue para o autor e um PR só de
  testes antes da tag) misturava vários PRs num único acumulado, longe de
  quem escreveu o código.

O dono do projeto decidiu: **o pipeline nunca roda teste de mutação**. A
mutação fica só no ambiente do autor.

## Decisão

1. **Nenhum workflow do GitHub Actions roda `gremlins` nem Stryker.** O
   `mutation-release.yml` é removido. O `ci.yml` já não tinha mutação.
2. **A mutação continua obrigatória, local, e é do autor do PR.** Todo PR
   que muda lógica roda, sobre o código alterado em relação à branch-base
   (`develop`; `main` em hotfix):
   - Go: `make -C api mutation` (`gremlins unleash --diff <base>`, sobre a
     suíte de unidade), eficácia ≥ 80%.
   - Frontend: `npm run test:mutation` (Stryker, `--incremental`),
     `thresholds.break: 80`.
   O critério é o do ADR 0002 e do `AGENTS.md` §11: mutante vivo vira teste
   novo; mutante equivalente é justificado na descrição do PR.
3. **O resultado vai na descrição do PR** (eficácia por ferramenta, ou a
   nota "sem mutante coberto" que o `make mutation` imprime). Como nenhuma
   máquina confere, é a evidência que o revisor tem.
4. **A release não mede mutação.** O passo 2 da release (`AGENTS.md` §14)
   deixa de citar o teste de mutação, e a tag não depende de nenhum
   resultado dele. A triagem de "mutante sobrevivente achado no release" do
   ADR 0012 deixa de existir.
5. **Hotfix** segue a mesma regra local, sem exceção a anotar.

O que não muda: `api/.gremlins.yaml`, o alvo `mutation` do `api/Makefile`,
`web/stryker.config.mjs`, a instalação do `gremlins` em `make -C api tools`
e as exclusões já decididas (por exemplo `gl/`, no ADR 0011).

## Alternativas

- **Manter a mutação só em `release/*` (ADR 0012):** descartada pelo dono.
  Custa minutos de Actions, depende de billing e não bloqueia nada sem
  proteção de branch.
- **Rodar agendada, noturna ou semanal:** mesmo custo e a mesma dependência
  do Actions, sem dono para a issue gerada.
- **Hook local que roda a mutação antes do commit ou do push:** a mutação do
  Go leva segundos em diff pequeno, mas o `gremlins` v0.6.0 muta o módulo
  inteiro (~22 min) quando o diff não tem Go. Um hook obrigatório pioraria o
  fluxo; o comando local continua opcional por escolha do autor, obrigatório
  só por convenção.
- **Exigir o resultado num template de PR:** é o que o item 3 faz, sem
  template novo.

## Consequências

- Regressão de teste fraco deixa de ser barrada ou sinalizada por máquina em
  qualquer ponto. O controle passa a ser o autor e o revisor do PR. É um risco
  aceito pelo dono.
- Nada no pipeline depende mais do `gremlins` nem de `fetch-depth: 0` para a
  mutação; o gasto de minutos do Actions cai.
- O `AGENTS.md` §11, §13 e §14 passam a descrever essa política. O ADR 0012
  fica marcado como substituído, e o 0002 já aponta para ele.
- Se o repositório vier a ter proteção de branch e CI de custo baixo, um
  check de mutação pode voltar por um novo ADR.

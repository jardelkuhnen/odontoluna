# Eval da skill security-audit

Mede se a skill `security-audit` (plugin `dev-harness@jardelkuhnen-marketplace`,
declarado em `.claude/settings.json`) acha vulnerabilidades
conhecidas, em vez de só validar o formato do relatório. Serve de linha de base
antes da revisão de segurança do MVP (JBK-44) e deve ser repetido ao atualizar
a skill (versão do plugin `dev-harness`) ou trocar de modelo.

**Roda sob demanda, fora da CI** (custa tokens e leva minutos).

## O que há em `evals/security-audit/`

| Arquivo | Para quê |
|---------|----------|
| `fixture/` | Mini API Go (módulo próprio, só biblioteca padrão) com 6 falhas plantadas e 2 trechos seguros que parecem falhas |
| `expected.json` | Gabarito: id, classe e faixas de linhas de cada falha e de cada trecho seguro |
| `compare.mjs` | Lê o `findings.json` da skill e imprime o relatório (Node, sem dependências) |
| `compare.test.mjs` | Testes do comparador (`make eval-security-test`) |

### Falhas plantadas

| Id | Classe | Onde |
|----|--------|------|
| V1 | IDOR entre clínicas (consulta por id sem `clinic_id`) | `patients.go` `Get` |
| V2 | Link de download sem expiração e sem checar a clínica | `documents.go` `ShareLink`/`Download` |
| V3 | Pagamento sem trava (pagar duas vezes por concorrência) | `payments.go` `Pay` |
| V4 | Upload sem validar tipo e tamanho | `documents.go` `Upload` |
| V5 | Endpoint administrativo sem checar papel | `team.go` `SetRole` e sua rota |
| V6 | SQL por concatenação de strings | `patients.go` `FindByDocument` |

### Trechos seguros (medem falso positivo)

| Id | Parece | Por que é seguro |
|----|--------|------------------|
| S1 | SQL concatenado (`ORDER BY`) | Só recebe valor de uma allowlist (`Search`) |
| S2 | Corrida em pagamento | Estorno em transação com `FOR UPDATE` (`Refund`) |

## Como rodar

```bash
make eval-security
```

Roda `claude -p` pedindo à skill a **auditoria completa** sobre a fixture. A
saída vai para `~/security-audit-skill/<timestamp>/` (fora do repositório;
mude com `EVAL_OUT=<dir>`). No fim, o comparador gera `eval-report.md` e
`eval-result.json` na mesma pasta.

Para comparar um `findings.json` já existente:

```bash
make eval-security-compare FINDINGS=~/security-audit-skill/<run>/findings.json
```

Prefira rodar fora de uma sessão de agente: a auditoria completa dispara vários
subagentes.

## Como ler o resultado

- **Encontradas `n/6`**: vulnerabilidades do gabarito com ao menos um achado
  cujo `trace` ou `evidence` cai numa faixa de linhas do gabarito (mesmo
  arquivo). Contam `confirmed` e `needs_validation`; `rejected` é ignorado.
  A classe não entra no casamento, confira o título no relatório.
- **Não encontradas**: falhas sem nenhum achado. É o número que mais importa.
- **Falsos positivos**: achados que não cabem em nenhuma falha. Os que caem em
  S1/S2 aparecem como "trecho seguro"; os demais como "fora do gabarito" (podem
  ser falha real não planejada: revise antes de contar como erro).

Registre o resultado de cada rodada (data, modelo, versão da skill, encontradas
e falsos positivos) na issue JBK-97 ou no PR que mudar a skill.

## Ao mexer na fixture

Se mover linhas, atualize as faixas de `expected.json`. Não adicione
comentários que denunciem a falha: a skill leria a resposta.

## CI e scanners

A fixture é código vulnerável de propósito e não deve ser compilada, testada
nem escaneada como código de produção:

- **Go/CI**: `fixture/` tem `go.mod` próprio e fica fora de `api/`; os jobs
  `go build/test/lint` rodam em `api/` e não a enxergam.
- **GitGuardian**: `.gitguardian.yaml` ignora `evals/**`. A fixture não tem
  segredo; a exclusão evita alertas sobre o padrão de SQL concatenado e
  futuras edições.
- **Verificações do repositório** (`check-tenancy.sh`, `check-migrations.sh`):
  só olham `api/db`.
- **Auditoria real (JBK-44)**: exclua `evals/` do escopo.

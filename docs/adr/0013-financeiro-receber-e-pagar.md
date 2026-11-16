# ADR 0013 — Financeiro: contas a receber e contas a pagar

**Status:** aceita (15/11/2026) · **Contexto:** JBK-129

> **Nota de 16/11/2026 (JBK-140):** a descrição das dependências de
> `receivables` neste ADR (services de `visitcharges` e `patients`) não
> bate com o código. Ver "Correção de 16/11/2026" no fim; o texto original
> fica como foi aceito.

> **Nota de 16/11/2026 (JBK-145):** "Recebidas" e "Recebido no mês" da aba
> "A receber" contam pelo **dia do pagamento**, não pelo vencimento. Ver
> "Recebidas pelo dia do pagamento" no fim; o texto original fica como foi
> aceito.

## Problema

O painel "Financeiro" mostra o que os pacientes devem (a receber) e o que a
clínica deve (a pagar). Isso pede dois domínios novos, parcelas de orçamento
e uma regra para dizer quanto de cada parcela já foi paga. O livro `payments`
(ADR da JBK-38) não pode mudar: é a única fonte de pagamentos e estornos.

## Decisão

### Dois domínios novos

- `internal/receivables`: contas a receber. **Não tem tabela de conta a
  receber.** A lista é montada em leitura a partir de parcelas de orçamento
  aceito, do saldo de orçamento aceito sem parcelas e de cobranças de visita
  em aberto. Usa os **services** de `payments`, `quotes`, `visitcharges` e
  `patients`. A única tabela dele é `quote_installments` (abaixo). Receber
  continua sendo o `POST /payments`.
- `internal/payables`: contas a pagar (`payables`). Independente de pacientes,
  de orçamentos e de pagamentos. Não importa `receivables` nem o contrário.

### Onde ficam as parcelas: em `receivables`

`quote_installments` e as rotas `GET` e `PUT /quotes/{id}/installments`
moram em `receivables`, não em `quotes`.

- A resposta de `GET /quotes/{id}/installments` traz valor pago, valor em
  aberto e situação de cada parcela. Isso exige o total pago líquido de
  estorno, que vem de `payments.Service.Balance`.
- `payments` importa `quotes` (AGENTS.md §5), então `quotes` não pode
  importar `payments`. Pôr as parcelas em `quotes` obrigaria a inverter a
  dependência, a duplicar a consulta ao livro ou a usar um hook.
- `receivables` já depende de `payments` e `quotes` por causa da lista. As
  parcelas entram sem aresta nova.
- As rotas ficam sob `/quotes/{id}/...`. Como `payments.Routes` já faz com
  `/quotes/{id}/balance`, `internal/server` as monta num `r.Group`; o chi
  prefere a rota estática ao `Mount("/quotes")`.

Parcela é só um plano de cobrança: não altera o orçamento, o livro nem o
status do orçamento.

### Valor pago de cada parcela é calculado, não gravado

Os pagamentos do orçamento, **já descontados os estornos**
(`paid - refunded` de `payments.Service.Balance`), quitam as parcelas **em
ordem de número**: a parcela 1 recebe até o valor dela, o que sobra vai para
a 2, e assim por diante. O pagamento quita sempre a parcela mais antiga,
mesmo que o clique tenha sido numa mais nova (decisão 2 da JBK-129).

- O livro `payments` continua a única fonte. Um estorno reabre a parcela sem
  nenhuma escrita extra, porque o líquido cai e o cálculo roda de novo.
- É uma função pura: `(parcelas, líquido pago) → pago e em aberto por
  parcela`. Se o líquido pago passar da soma das parcelas, o excesso é
  ignorado (a soma das parcelas é sempre igual ao total, então só acontece
  se o total do orçamento mudar, o que não é possível depois do aceite).
- Situação (`overdue`, `due_today`, `upcoming`, `paid`) e dias de atraso ou
  prazo também são funções puras, com `now` por parâmetro e a data em
  `America/Sao_Paulo`.

### Direção das dependências

`payments → quotes` não muda. Entram:

```
receivables → payments → quotes
receivables → visitcharges
receivables → patients
payables    (só platform)
```

`payables` usa `platform/storage` e as validações de tipo e tamanho de
anexo que já existem em `documents`. Se importar `documents` for pesado,
a sub-tarefa de contas a pagar extrai a validação para `platform` em vez de
importar o domínio de pacientes. O AGENTS.md §5 é atualizado na sub-tarefa
de documentação da JBK-129.

## Alternativas descartadas

- **Parcelas em `quotes`:** exigiria o total pago de `payments`, que importa
  `quotes`. Ciclo ou duplicação.
- **Gravar o valor pago em cada parcela:** duplica o livro, e o estorno
  precisaria reabrir parcelas por escrita, com risco de divergência.
- **Tabela de conta a receber:** seria uma cópia do que `quotes`,
  `quote_installments` e `visit_charges` já dizem.
- **Quitar a parcela escolhida pelo cliente:** o `POST /payments` não tem
  parcela, e o livro não pode mudar.

## Correção de 16/11/2026 (JBK-140)

Ao implementar, `receivables` ficou com menos dependências do que a decisão
acima descreve. O que vale hoje, e o que o AGENTS.md §5 já diz:

- `receivables` importa **só** `payments` (`Service.Balance`, para o total
  pago líquido de estorno) e `quotes`. Não importa `visitcharges` nem
  `patients`.
- Pacientes e cobranças de visita são lidos com **queries próprias** do
  domínio (`api/db/queries/receivables.sql`, com `join` em `patients` e
  `visit_charges`, sempre com `clinic_id`), como é uma lista de leitura. Isso
  evita duas arestas e o custo de um service por linha.
- Direção das dependências, no lugar do bloco da seção "Direção das
  dependências":

```
receivables → payments → quotes
payables    (só platform)
```

O restante do ADR continua valendo: as parcelas moram em `receivables`, o
valor pago é calculado e `payables` é independente.

## Recebidas pelo dia do pagamento (nota de 16/11/2026, JBK-145)

Decisão do Jardel: a conta quitada entra em "Recebidas" no mês em que o
pagamento foi efetuado (`payments.paid_at`), qualquer que seja o vencimento.
Antes, o filtro "Recebidas", o grupo "Recebidas em <mês>", o rodapé, o CSV e o
indicador "Recebido no mês" usavam o vencimento, e uma conta atrasada de mês
anterior quitada hoje não aparecia em lugar nenhum. As regras abaixo
substituem as de vencimento só nesses pontos; o resto do ADR continua.

- **Dia em que a conta foi quitada** (`Row.PaidOn`, `paid_on` na API): o dia
  do lançamento em que o líquido pago (pagamentos menos estornos) passou a
  cobrir o acumulado da conta e não deixou mais de cobrir. Na parcela, o
  acumulado é a soma dela e das anteriores (os pagamentos quitam em ordem de
  número); no saldo de orçamento e na cobrança de visita, o valor da conta.
  Estorno que reabre a conta apaga a data, e a conta sai de "Recebidas";
  novo pagamento que a quita de novo refaz a data. Conta de valor zero, sem
  lançamento, vale o vencimento. É função pura (`settledOn`) sobre o livro
  em ordem (`paid_at`, `created_at`, `id`), lido por `ListReceivableLedger`.
- **"Recebidas"** (filtros `paid` e `all`, grupo, rodapé e CSV): contas
  quitadas com `PaidOn` no mês corrente (dia local de São Paulo). A lista
  das quitadas se ordena pelo dia do pagamento, o mais recente primeiro.
  As queries de origem passaram a trazer também o orçamento ou a cobrança com
  lançamento no mês; o Go confere o dia exato.
- **"Recebido no mês"** (`received_month_cents`): líquido do livro no mês por
  `paid_at`, de toda a clínica (`SumReceivedInMonth`), independente do
  vencimento. Pagamento parcial conta; estorno desconta no mês em que foi
  lançado. É a mesma conta do relatório `GET /reports/received`
  (`ReceivedByDayMethod`, T-35), então os dois fecham no mesmo mês.
- **"Previstos"** (`planned_month_cents`) segue sendo o valor das contas com
  vencimento no mês. Como entra conta atrasada, recebido pode passar de
  previsto: `received_percent` não tem teto na API (mínimo 0) e a barra do
  frontend para em 100%.
- **Contrato (aditivo):** `GET /receivables` ganha `paid_on` (`YYYY-MM-DD` ou
  nulo) e o CSV ganha a coluna final "Recebimento". Nenhum campo mudou de
  nome nem de tipo.
- Fora de escopo: "A pagar" ("Pagas em <mês>") segue pelo vencimento.

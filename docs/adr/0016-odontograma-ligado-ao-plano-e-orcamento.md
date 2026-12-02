# ADR 0016 — Odontograma ligado ao plano de tratamento e ao orçamento

**Status:** aceita (01/12/2026) · **Contexto:** JBK-167 (fatias JBK-191,
JBK-193 e JBK-194)

## Problema

O odontograma (`internal/odontogram`) e os domínios de plano de tratamento
(`internal/treatmentplans`) e orçamento (`internal/quotes`) não se falam. A
marcação planejada (vermelha) fica só no desenho: o dentista redigita o dente
no plano ou no orçamento e, quando o procedimento é feito, volta ao
odontograma para trocar a marcação para existente (azul).

A integração tem três partes, entregues em fatias:

1. **Marcar como realizado** (JBK-191): a marcação planejada passa a
   existente em um clique, com a consulta no histórico.
2. **Vincular** (JBK-193): da marcação planejada, criar o item do plano ou
   do orçamento com o dente já preenchido, guardando o vínculo.
3. **Conclusão automática** (JBK-194): concluir o item vinculado realiza a
   marcação.

As três precisam de uma direção de importação entre `odontogram`,
`treatmentplans`, `quotes` e `appointments` que não forme ciclo e não precise
de barramento de eventos (regras de dependência em
[architecture/backend.md](../architecture/backend.md#regras-de-dependência)).

## Decisão

### Direção de dependências

```
appointments ← odontogram → patients                  (já existe)
treatmentplans → odontogram                           (JBK-193/194)
quotes → odontogram                                   (JBK-193)
```

- `odontogram` continua importando só `patients` e `appointments` (confere
  que a consulta citada é do paciente). **Nunca importa `treatmentplans` nem
  `quotes`**: o odontograma não sabe que existe plano ou orçamento.
- Quem conhece o vínculo é o lado do plano e do orçamento. `treatmentplans`
  e `quotes` usam o **service** de `odontogram` (nunca o repository), como
  já usam o de `patients`. Não há ciclo: `odontogram` não importa nenhum dos
  dois, e `treatmentplans → quotes` (ADR 0005) segue igual.
- Sem hook nem evento: a ação que conclui o item chama o odontograma
  diretamente, na mesma transação.

### 1. Marcar como realizado (JBK-191)

- `POST /api/v1/patients/{id}/odontogram/marks/{mark_id}/perform`, corpo
  opcional `{"appointment_id": "<uuid>"|null}`. Papéis `admin` e `dentist`;
  `reception` recebe 403, como nas demais escritas do odontograma.
- A marcação muda de `planned` para `existing` **na mesma linha** (mesmo
  `id`, dente, face e tipo) e o histórico ganha um evento
  `planned → existing` com o `appointment_id`, se houver.
- A regra mora no modelo (`Mark.Perform`); o service trava o paciente, lê a
  marcação com `clinic_id` e grava a troca e o evento na mesma transação.
  Usa as queries existentes (`GetOdontogramMark`, `UpsertOdontogramMark`,
  `InsertOdontogramEvent`): sem migração.
- Erros, no padrão do projeto ([api-conventions.md](../api-conventions.md)):
  - marcação que não está `planned` (já realizada ou criada como
    existente): **409** `conflict`, sem evento;
  - marcação inexistente, de outro paciente ou de outra clínica, ou paciente
    de outra clínica: **404** (regra de isolamento: por id, outra clínica é
    404, nunca 409);
  - `appointment_id` de outro paciente, de outra clínica ou inexistente:
    **422** com `fields.appointment_id`, sem evento.
- O `PUT /marks` continua aceitando a troca de situação; o `/perform` é a
  ação explícita, que recusa o que não está planejado e é o ponto que as
  fatias seguintes reutilizam.
- Na tela, o botão "Marcar como realizado" fica na linha de cada marcação
  planejada do painel do dente, sem confirmação. Quando o odontograma é
  aberto da consulta (`?appointment=` na ficha, prop `appointmentId` do
  `PatientOdontogram`), a consulta vai no corpo.

### 2. Vincular marcação a plano ou orçamento (JBK-193)

- Coluna nova e opcional `odontogram_mark_id uuid` em `treatment_plan_items`
  e `quote_items`, com `on delete set null`: a marcação pode ser removida ou
  substituída no odontograma (o histórico dela continua em
  `odontogram_events`), e o item não pode ficar preso a ela.
- O cliente cria o item pelos endpoints do plano ou do orçamento, mandando
  `odontogram_mark_id`. O service de `treatmentplans`/`quotes` confere pelo
  service de `odontogram` que a marcação é da clínica (do token) e do
  paciente do plano/orçamento e está `planned`; senão, 422. O dente do item
  vem da marcação.
- O orçamento gerado do plano copia o vínculo do item no
  `SyncPlanDraft` (ADR 0005), sem chamar o odontograma de novo.

### 3. Conclusão automática do item (JBK-194)

- Ao concluir um item de plano vinculado (hoje, `RegisterSession`, que marca
  o item feito numa consulta), `treatmentplans` chama, na mesma transação, um
  método do service de `odontogram` que recebe o `*db.Queries` da transação
  (como `quotes.SyncPlanDraft`) e realiza a marcação com o `appointment_id`
  da sessão.
- Na conclusão automática, marcação já existente ou removida **não é erro**:
  o dentista pode ter marcado à mão antes. Só o `/perform` manual responde
  409.
- Desfazer a sessão (`UndoSession`) **não** volta a marcação para
  planejada: nada clínico é desfeito em silêncio; o dentista ajusta no
  odontograma, com evento no histórico.
- Orçamento avulso não tem conclusão por item; o vínculo dele serve à
  rastreabilidade e à criação sem redigitar o dente.

## Alternativas descartadas

- `odontogram` importar `treatmentplans` para concluir o item ao realizar a
  marcação: cria o caminho inverso do item concluído realizando a marcação e
  forma ciclo.
- Hook registrado em `internal/server` (como `OnPlanQuote`): só se justifica
  quando o sentido natural da chamada é o inverso da importação. Aqui quem
  conclui o item chama o odontograma, no sentido da importação.
- Guardar `treatment_plan_item_id` em `odontogram_marks`: põe no odontograma
  conhecimento do plano e exige uma coluna por destino (plano, orçamento).
- Reutilizar só o `PUT /marks` com `status: existing`: aceita qualquer
  marcação (cria a que não existe) e não distingue "realizar o planejado" de
  "registrar o que já existia".

## Consequências

- As regras de dependência passam a citar `odontogram → appointments,
  patients` e, a partir da JBK-193, `treatmentplans → odontogram` e
  `quotes → odontogram`.
- A JBK-193 traz a única migração da integração (as duas colunas acima),
  com `Down` que as remove.

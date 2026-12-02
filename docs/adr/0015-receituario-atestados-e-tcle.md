# ADR 0015 — Documentos clínicos emitidos: receituário, atestado e TCLE

**Status:** aceita (29/11/2026) · **Contexto:** JBK-165 (fatias JBK-187, JBK-189, JBK-190, JBK-192)

## Problema

Além do termo de atendimento (`signatures`), o dentista emite no dia a dia
receituário, atestado/declaração de comparecimento e termo de consentimento
(TCLE). Cada um é um PDF com dados da clínica, do paciente e do dentista
(nome e CRO), guardado no histórico de documentos do paciente. O trabalho
vem em quatro fatias; esta decisão vale para todas, e a fatia 1 (JBK-187)
implementa só o receituário simples.

## Decisão

### Pacote novo: `internal/clinicaldocs`

Não estende `documents` nem `signatures`.

- `documents` guarda arquivos (metadados, storage, URL assinada, acesso por
  papel). Regras de receita, atestado e termo não são dele.
- `signatures` é o termo de atendimento: nasce no hook de status da consulta
  e tem trilha de auditoria própria. O TCLE vai reaproveitar a assinatura
  (fatia 4), mas receita e atestado não têm nada disso.
- Um pacote por assunto mantém `documents` pequeno e deixa cada fatia
  mudar só `clinicaldocs`.

### Direção das dependências

`clinicaldocs` usa o **service** de outros domínios, nunca repository ou
handler:

```
clinicaldocs → documents, patients, users, clinics, appointments
```

Ninguém importa `clinicaldocs` (só `internal/server`, que monta o router).
O compilador impede ciclos: `documents` não conhece `clinicaldocs`. O PDF
é gravado por `documents.Service.CreateIssued`, na mesma transação do
registro (o arquivo vai ao storage por último, como em `CreateSigned`).

### Modelo de dados

Uma tabela, `clinical_documents`, para os três tipos:

| Coluna | Para quê |
|--------|----------|
| `kind` | `prescription`, `certificate` ou `consent_term` (check no banco) |
| `subtype` | receita: `simple`/`controlled`; atestado: `attendance`/`rest`; termo: o modelo |
| `document_id` | o PDF em `patient_documents` (FK composta com `clinic_id`, único) |
| `appointment_id` | consulta opcional (FK composta com `clinic_id`) |
| `dentist_id`, `dentist_name`, `dentist_cro` | emissor; nome e CRO são **copiados** na emissão |
| `content` (`jsonb`) | conteúdo do tipo: receita traz `items` e `notes`; atestado, dias/horas e CID; termo, o texto revisado |
| `issued_by`, `issued_at` | quem emitiu e quando |

Por que `jsonb` e não uma tabela por tipo: o conteúdo só é lido para montar
o PDF e mostrar o que foi emitido, nunca filtrado nem somado no SQL. Cada
tipo valida o seu conteúdo no service (`normalize`). Uma tabela por tipo
repetiria `clinic_id`, emissor, PDF e consulta três vezes.

Por que copiar nome e CRO: o documento emitido não pode mudar se o cadastro
do dentista mudar depois. O PDF já gerado é a prova; o registro bate com ele.

### O PDF é um documento do paciente da categoria `issued`

`patient_documents.category` ganha `issued`: PDF gerado pela API para
documento clínico emitido.

- **Visível só a `admin` e `dentist`.** A recepção não lista nem baixa
  (404, como qualquer categoria que o papel não vê). Se uma fatia futura
  liberar algo à recepção (a declaração de comparecimento, pela JBK-165),
  ela decide isso como uma categoria própria ou uma regra por tipo.
- **Imutável:** o cliente não envia nem exclui (`Document.Generated()`),
  e o `ArchivePatientDocument` recusa `issued`. Documento emitido errado
  se corrige emitindo outro.
- Download, URL assinada de curta duração e log de acesso são os de
  `documents`; nada novo.

### Permissões

`admin` e `dentist` emitem; `reception` recebe 403 (`auth.RequireRole` na
rota; o service confere o papel de novo). O dentista emite só em seu nome. O
admin informa `dentist_id`: o emissor precisa ser dentista ativo da mesma
clínica (404 se o usuário é de outra clínica). Sem CRO cadastrado, a emissão
falha com 422 `dentist_without_cro` e nenhum PDF é gerado.

### Rotas

Uma por tipo, sob o paciente. Fatia 1: `POST /patients/{id}/prescriptions`.
O PDF aparece em `GET /patients/{id}/documents` e baixa por
`GET /documents/{id}/download`. Nenhuma rota de leitura nova: o registro
estruturado é, por ora, só para emissão e auditoria.

### Dado pessoal

Nome do paciente, itens e observações vão só ao banco e ao PDF, nunca a log,
atributo de transação ou mensagem de erro. Os erros de validação citam o
campo, não o valor.

## Alternativas descartadas

- **Estender `documents`:** mistura regra de negócio clínica com
  armazenamento de arquivo; cada fatia mexeria num pacote que todo mundo usa.
- **Estender `signatures`:** o nome promete assinatura e trilha; receita e
  atestado não têm nenhuma das duas.
- **Só `patient_documents`, sem tabela estruturada:** perde o conteúdo
  (itens, dias de repouso, CID) e o vínculo com o dentista e a consulta.
- **Uma tabela por tipo:** ver "Por que `jsonb`".

## Consequências

- Fatias 2 a 4 adicionam rota, `normalize` e renderizador de PDF em
  `clinicaldocs`, sem nova tabela: `kind` já aceita os três tipos e
  `subtype` não tem check no banco (cada tipo valida o seu no service).
- A lista de dependências entre domínios em
  [architecture/backend.md](../architecture/backend.md#regras-de-dependência)
  ganha `clinicaldocs → documents, patients, users, clinics, appointments`.

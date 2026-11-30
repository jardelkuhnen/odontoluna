# Convenções da API, autenticação e papéis

Detalhe das antigas §7 e §8 do [`AGENTS.md`](../AGENTS.md). O isolamento por
clínica (multi-tenancy) é regra inviolável e fica no próprio AGENTS.md.

## Autenticação

- Login com e-mail e senha → access token (15 min) + refresh token (7 dias,
  rotacionado e guardado com hash no banco).
- Claims: `sub` (user_id), `clinic_id`, `role`.
- Papéis fixos: `admin`, `dentist`, `reception`.
- Proteção de rota: `r.With(auth.RequireRole(auth.Admin, auth.Dentist))`.
- Não existe permissão granular. Para criar, abrir ADR.

## Papéis por área

| Área | admin | dentist | reception |
|------|:-----:|:-------:|:---------:|
| Clínica, equipe, salas | ✅ | — | — |
| Atendimento automático (prazo, provedor e modelo) | ✅ | — | — |
| Pacientes | ✅ | ✅ | ✅ |
| Anamnese e alertas clínicos do paciente (ver) | ✅ | ✅ | ✅ |
| Anamnese do paciente (editar) | ✅ | ✅ | — |
| Documentos do paciente — clínicos (exames, raio-X) | ✅ | ✅ | — |
| Documentos do paciente — administrativos (RG, termos) | ✅ | ✅ | ver e enviar |
| Documentos do paciente — termo de atendimento (assinado ao concluir a consulta; imutável) | ✅ | ✅ | ver |
| Documentos do paciente — emitidos (receituário; PDF imutável) | ✅ | ✅ | — |
| Emitir receituário (`POST /patients/{id}/prescriptions`) | ✅ (informa o dentista) | ✅ (em seu nome) | — |
| Excluir documento do paciente | ✅ | ✅ | — |
| Agenda | ✅ | ✅ | ✅ |
| Nota da visita | ✅ | ✅ | — |
| Catálogo | ✅ | leitura | leitura |
| Orçamentos | ✅ | ✅ | leitura |
| Pagamentos e estornos | ✅ | leitura | ✅ |
| Financeiro: contas a receber (lista, resumo, exportação) | ✅ | — | ✅ |
| Parcelas do orçamento (ver / definir) | ✅ | leitura | ✅ |
| Financeiro: contas a pagar | ✅ | — | — |
| Estoque (materiais, entrada, ajuste) | ✅ | leitura | ✅ |
| Ficha técnica do procedimento | ✅ | leitura | leitura |
| Reabrir consulta concluída | ✅ | ✅ | — |
| Relatórios (inclui receita por mês) | ✅ | — | — |
| Ocupação da agenda (gráficos) | ✅ | ✅ | ✅ |

## Rotas e formato

- Base: `/api/v1/<recurso>` em inglês, plural, `kebab-case`
  (`/api/v1/patients`, `/api/v1/appointments/{id}/status`).
- JSON em `snake_case`.
- Envelopes:

```json
{ "data": { ... } }
{ "data": [ ... ], "meta": { "page": 1, "page_size": 20, "total": 134 } }
{ "error": { "code": "validation_error", "message": "Dados inválidos",
             "fields": { "cpf": "CPF inválido" } } }
```

- Paginação: `?page=1&page_size=20` (máx. 100). Busca: `?q=`.
- Status: `200` GET/PUT/PATCH, `201` POST, `204` DELETE, `400` requisição
  malformada, `401` sem autenticação, `403` papel sem acesso, `404` não
  encontrado (inclusive de outra clínica), `409` conflito de estado, `422`
  validação.
- Mensagens de erro para o usuário em pt-BR; `code` em inglês.

## Tipos

- **Dinheiro:** inteiro em **centavos** (`int64`) no banco e na API
  (`"total_cents": 150000`). Nunca `float`.
- **Datas:** instantes em RFC 3339 UTC (`created_at`); datas sem hora em
  `YYYY-MM-DD` (`birth_date`). Exibição no fuso `America/Sao_Paulo`.
- **Documentos:** CPF, CNPJ e CEP guardados sem pontuação (normalizados por
  `platform/br`); formatação no frontend. CPF e CEP só têm dígitos; o CNPJ
  pode ser alfanumérico (IN RFB 2.229/2024), guardado em maiúsculas.
- IDs: UUID.

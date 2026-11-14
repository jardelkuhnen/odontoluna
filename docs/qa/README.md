# QA ponta a ponta (Gherkin)

Cenários de regressão do app, escritos em Gherkin pt-BR em
[`features/`](./features/). Quem executa é o agente de QA
[`qa-e2e`](../../.claude/agents/qa-e2e.md), no navegador, com a skill
`playwright-skill`, contra a API e o seed reais. Decisão em
[`docs/adr/0004-qa-gherkin-por-agente.md`](../adr/0004-qa-gherkin-por-agente.md).

Os cenários descrevem o comportamento esperado. Se o app diverge, ou é bug do
app ou o cenário ficou desatualizado; o relatório diz qual.

## Antes de rodar

```bash
docker compose up -d
make -C api migrate seed
```

| Variável | Padrão | Uso |
|----------|--------|-----|
| `TARGET_URL` | `http://localhost:3000` | app web (em worktree: `http://localhost:$WEB_PORT`) |
| `MAILPIT_URL` | `http://localhost:8025` | e-mails de cadastro e senha (em worktree: `$MAILPIT_UI_PORT`) |
| `TEST_PASSWORD` | — | senha dos usuários do seed (AGENTS.md §12); nunca fixa no script |

Usuários do seed (`api/cmd/cli/seed/seed_clinic.go`), todos da clínica
**Clínica Odontológica Demo**:

| Papel | E-mail | Nome |
|-------|--------|------|
| admin | `admin@demo.odontoluna.dev` | Ricardo Almeida Souza |
| dentist | `dentista@demo.odontoluna.dev` | Mariana Costa Oliveira |
| reception | `recepcao@demo.odontoluna.dev` | Juliana Nascimento Rocha |

O seed também cria salas (“Consultório 1”, “Consultório 2”), horário
(seg–sex 08–12 e 13–18, sáb 08–12), pacientes (ex.: “Ana Beatriz Martins”,
“Carlos Eduardo Pereira”) e consultas de segunda a quinta da **semana do
seed**, em vários status.

**Semana do seed:** a semana de segunda a domingo que contém o dia em que o
seed rodou. Num domingo é a semana que **começa no dia seguinte**
(`mondayOf` em `api/cmd/cli/seed/seed_appointments.go`), enquanto a agenda
abre na semana de hoje; então, num domingo, clique em “Próxima semana” para
chegar a ela. Só as consultas que já passaram quando o seed rodou ficam
“Concluída” e têm nota da visita. Se nenhuma passou (seed rodado no domingo
ou na segunda cedo), os cenários que pedem uma consulta concluída do seed
saem ⏭️ com esse motivo.

## Como pedir uma rodada

Ao agente `qa-e2e`:

- “rode o QA completo” → todos os `.feature`;
- “rode `@smoke`” → só cenários com a tag;
- “rode `agenda.feature`” → um arquivo;
- “rode `@reception` sem `@email`” → combinação de tags.

## Regras que valem em todo cenário

Não se repetem nos `.feature`; o agente aplica sempre:

1. Depois de cada `goto`, esperar `networkidle` (sem isso o clique chega antes
   da hidratação do Nuxt).
2. Nenhum erro no console do navegador e nenhuma resposta `5xx` da API. A
   exceção é a resposta `4xx` que o próprio passo espera (ex.: o `401` de
   “o login é recusado”) e o erro de console que ela gera.
3. Captura de cada tela visitada em desktop (1440×900) e celular (390×844).
4. “Vejo a mensagem X” vale para texto na tela, alerta (`role="alert"`) ou
   toast.
5. Dado criado pelo cenário leva o sufixo da rodada `QA-<AAAAMMDDHHMM>`
   (ex.: “Paciente QA-202610181530”). A rodada não depende de banco limpo nem
   de outra rodada, e um cenário não depende de outro.
6. `<rodada>` nos passos é esse sufixo; `<agora>` é o instante da execução.

## Como escrever cenários

- Cabeçalho `# language: pt` e palavras-chave em português: `Funcionalidade`,
  `Contexto`, `Cenário`, `Esquema do Cenário`, `Exemplos`, `Dado`, `Quando`,
  `Então`, `E`, `Mas`.
- Passos declarativos (o que o usuário faz e vê), com os **textos exatos da
  UI** entre aspas: rótulos, botões, títulos, mensagens. Confira no código de
  `web/app/pages` e `web/app/components` antes de escrever.
- Um arquivo por área; `Contexto` com o login do papel.
- Tags:

| Tag | Significado |
|-----|-------------|
| `@smoke` | rodada rápida, fluxo principal da área |
| `@admin` `@dentist` `@reception` | papel que executa |
| `@isolamento` | separação entre clínicas (AGENTS.md §6) |
| `@email` | depende do mailpit |
| `@escreve` | cria ou altera dados |

- Tela nova ou comportamento alterado: a mesma tarefa acrescenta ou atualiza o
  `.feature` da área (AGENTS.md §13). Orçamentos e pagamentos entram quando
  tiverem tela (T-31, T-36).

## Relatório

O agente grava em `/tmp/qa-<rodada>/` os scripts, as capturas e o
`report.md`:

```markdown
# QA <rodada> — <TARGET_URL> — <commit>

| Feature | Cenário | Resultado |
|---------|---------|-----------|
| pacientes | Cadastrar paciente com CPF válido | ✅ |
| agenda | Marcar consulta | ❌ |

## ❌ agenda › Marcar consulta
- Passo: Então vejo a mensagem "Consulta agendada"
- Esperado: toast "Consulta agendada"
- Obtido: modal continua aberto com "Horário indisponível"
- Classificação: bug do app | cenário desatualizado — <evidência>
- Captura: /tmp/qa-<rodada>/agenda-marcar-consulta-desktop.png
- Console/rede: <erros>
```

Resultados: ✅ passou, ❌ falhou, ⏭️ pulado (com o motivo, ex.: mailpit fora do
ar).

# ADR 0009 — Provedor e modelo de IA por clínica no orquestrador

**Status:** aceita (07/11/2026) · **Contexto:** [JBK-107](https://linear.app/jbksystems/issue/JBK-107), revisão do Tech Lead no [PR 86](https://github.com/jardelkuhnen/odontoluna/pull/86)

## Problema

A tela de Configurações grava provedor e modelo por clínica
(`assistantsettings`), mas o `assist.Orchestrator` recebia um único
`ai.Provider` na construção e não lia a escolha. O campo era salvo sem
efeito, o que a JBK-107 proíbe. Faltava também dizer à tela, sem mentir,
o que o servidor faz com a escolha.

## Decisão

- **A escolha manda.** `assist.New` recebe um `ProviderSource`
  (`func(ctx, clinicID) (ai.Provider, error)`), não um provedor. A
  implementação de produção é `ClinicProviders.For`: lê a escolha atual com
  `assistantsettings.Service.Resolve`, troca provedor, modelo e chave da
  `ai.Config` base pelos da clínica e chama `ai.New`. Não há cache: salvar na
  tela vale na mensagem seguinte. A `ai.Config` base só empresta limites
  (tentativas, timeout, tokens); `AI_PROVIDER`, `AI_MODEL` e `AI_API_KEY`
  não são lidos.
- **Clínica pelo servidor.** O orquestrador chama a fonte com
  `Identity.ClinicID()`, que vem de `selfschedule.Resolve` a partir do
  destino validado. O texto do paciente, o frontend e o modelo não escolhem
  a clínica nem o provedor. A consulta só acontece quando a mensagem vai ao
  modelo: aceite, recusa e identificação não dependem de provedor.
- **Camadas.** `assist` usa o *service* de `assistantsettings` (nunca o
  repository). `assistantsettings` não importa `ai` nem `assist`; os nomes de
  provedor continuam literais com teste de contrato. `ProviderSource` é um
  tipo função, não interface: há duas implementações (produção e dublê de
  teste) sem criar um tipo por implementação.
- **Chaves.** Duas variáveis opcionais, `AI_CLAUDE_API_KEY` e
  `AI_GEMINI_API_KEY`, lidas por `platform/config` e entregues a
  `assistantsettings.Credentials`. Uma chave por provedor, porque a escolha
  é por clínica e uma `AI_API_KEY` única serviria só a um deles. A chave nunca
  vai ao frontend, ao JSON, ao `String()` nem ao log; só sai por
  `Resolved.APIKey()` para montar o provedor.
- **Sem chave, falha segura.** Claude ou Gemini escolhidos e sem chave do
  provedor: `ClinicProviders.For` devolve `ErrProviderUnavailable`, nada é
  construído (logo, nenhuma rede) e o orquestrador responde com
  `msgUnsafe` e `OutcomeHandoff` (recepção). Não cai no simulador: o paciente
  receberia uma resposta que não é a escolha da clínica, e o admin pensaria
  que o provedor funciona. O log leva só `provider_unavailable` ou
  `provider_setup_failed`, nunca o texto do erro.
- **A tela diz a verdade.** `GET/PUT /api/v1/clinic/assistant` passam a
  devolver `integration: {state, channel_active}`. O `state` vem da mesma
  regra (`stateOf`) que o orquestrador usa:
  `simulator`, `missing_credentials` ou `credentials_present`.
  `channel_active` é sempre `false`: não existe transporte de WhatsApp. Não
  há campo para o admin ligar o canal, e salvar não o liga.
- **Efeito em simulação.** Nenhuma chamada paga é necessária para provar a
  ligação: os testes trocam `ClinicProviders.build` por um construtor que
  registra a `ai.Config` recebida e devolve um `ai.Simulator`.

## Fora desta decisão

Transporte e ativação do WhatsApp, e a montagem do orquestrador em
`internal/server` (falta o transporte que o chame; instanciá-lo agora seria
um objeto sem uso). Validação do identificador do modelo contra o provedor
(continua só no formato, ADR 0007). Qualquer chamada a Claude ou Gemini reais:
segue condicionada a orçamento aprovado.

## Consequências

- `internal/assist` já importava `internal/ai` e seus SDKs; passa a importar
  também `assistantsettings`. Quando o transporte montar o orquestrador em
  `internal/server`, o binário da API leva os SDKs (peso descrito no ADR 0007).
  Hoje nada em `internal/server` importa `assist`.
- `assist.New` mudou de assinatura (recebe `ProviderSource`). Não havia
  chamador em produção.
- Dois processos com chaves diferentes mostram estados diferentes na tela.
  A chave vem do ambiente de cada processo; a tela mostra o do processo que
  respondeu.
- Variáveis de ambiente novas (opcionais): `AI_CLAUDE_API_KEY`,
  `AI_GEMINI_API_KEY`. Não entram no `docker-compose.yml` nem no
  `render.yaml`; quem for ativar o canal as define no ambiente do servidor.

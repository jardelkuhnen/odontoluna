# ADR 0007 — SDKs oficiais do Claude e do Gemini atrás da interface neutra

**Status:** aceita (07/11/2026) · **Contexto:** [JBK-103](https://linear.app/jbksystems/issue/JBK-103), registro do que a [JBK-102](https://linear.app/jbksystems/issue/JBK-102) já colocou na `main` pelo [PR 80](https://github.com/jardelkuhnen/odontoluna/pull/80)

## Problema

O atendimento por mensagem precisa chamar um modelo e receber texto ou
pedidos de função. O provedor (Claude ou Gemini) e o modelo mudam por
configuração. O [ADR 0006](0006-autoatendimento-agenda.md) deixa a agenda
independente do canal e do modelo; este registro cobre só a escolha das
bibliotecas que falam com os dois provedores.

O `AGENTS.md` §3 prefere a biblioteca padrão do Go, e o §14 pede ADR
antes de uma dependência nova. As duas dependências entraram no PR 80.
Este ADR é o registro dessa escolha, com as versões que estão no
`api/go.mod` e no `api/go.sum` em 07/11/2026 (`go.mod` alterado pela
última vez no commit `83bdc08`).

## Decisão

O pacote `api/internal/ai` fala com os provedores pelos SDKs oficiais,
ambos Apache-2.0:

| Módulo | Versão em `api/go.mod` | Publicado |
|--------|------------------------|-----------|
| `github.com/anthropics/anthropic-sdk-go/v2` | `v2.7.0` | 2026-11-05 |
| `google.golang.org/genai` | `v1.77.0` | 2026-10-29 |

Os dois aceitam um `http.Client` injetável. Os testes do pacote usam um
`http.RoundTripper` falso: o SDK serializa e decodifica, e nada é
enviado a uma rede. Este ADR não descreve comportamento observado numa
API paga.

- **Claude.** `newClaude` cria `anthropic.NewClient` com a chave e
  `option.WithMaxRetries(0)`. A chamada é `client.Messages.New`. O
  código importa `github.com/anthropics/anthropic-sdk-go/v2` e
  `.../option`. Não importa os pacotes `bedrock`, `vertex` nem `aws`
  desse módulo.
- **Gemini.** `newGemini` cria `genai.NewClient` com
  `genai.BackendGeminiAPI` e a chave. A chamada é
  `client.Models.GenerateContent`, com `CandidateCount: 1`, e só o
  primeiro candidato é lido. Não é o backend Vertex. O construtor usa
  `context.Background()`: a montagem do cliente não segue o contexto da
  requisição. `New` pode falhar nessa montagem; o construtor do Claude
  não devolve erro.
- **Simulador.** `ProviderSimulator` não importa SDK, não usa chave e
  não abre rede. Passa pela mesma validação e pelas mesmas tentativas.
  `Echo` e `Scripted` são dublês de teste. Não reproduzem Claude nem
  Gemini.
- **Política comum.** `guarded.Generate` valida a conversa, aplica o
  limite de entrada, o timeout de cada tentativa, as tentativas com
  espera exponencial e a validação da saída. Os retries próprios dos
  dois SDKs ficam desligados (no Gemini, `RetryOptions` permanece nil).
  Assim uma atualização do SDK não passa a repetir a chamada por conta
  própria.
- **Sem modelo padrão e sem descoberta.** `Config.Model` é obrigatório
  para Claude e Gemini. O pacote não lista modelos. Nome errado só
  aparece na chamada ao provedor.
- **Seleção.** `AI_PROVIDER` vale `claude`, `gemini` ou `simulator`.
  Chave e modelo vêm de `Config`. A chave não entra em `slog` nem em
  `fmt` (`LogValue` e `String`).

### Isolamento

Nenhum tipo público de `api/internal/ai` (`types.go`) referencia um tipo
de SDK. No código de produção, o SDK da Anthropic é importado em
`claude.go` e o `genai` em `gemini.go`. `unit_test.go` também importa os
dois, para a tabela de motivos de parada e para um erro de exemplo.
Quem orquestra depende de `Provider`:

```go
type Provider interface {
    Generate(ctx context.Context, req Request) (*Response, error)
}
```

Trocar a implementação interna de um adaptador, inclusive reescrevê-lo
com `net/http`, mantém `Request`, `Response` e `Provider`. O orquestrador
não importa os módulos acima.

```mermaid
flowchart LR
  subgraph fora ["Fora deste ADR"]
    WA["WhatsApp, transporte futuro"]
    ORQ["Orquestração futura, JBK-104"]
    AG["Agenda, ADR 0006"]
  end
  subgraph pacote ["api/internal/ai, entregue na JBK-102"]
    IFACE["Provider.Generate, tipos neutros"]
    GUARD["guarded: validação, limites, tentativas"]
    CL["claude.go e SDK Anthropic v2.7.0"]
    GE["gemini.go e SDK genai v1.77.0"]
    SIM["simulator.go, sem SDK"]
  end
  WA -.-> ORQ
  AG -.-> ORQ
  ORQ -->|"Request / Response"| IFACE
  IFACE --> GUARD
  GUARD --> CL
  GUARD --> GE
  GUARD --> SIM
  CL --> APICl["API HTTP do Claude"]
  GE --> APIGe["API HTTP do Gemini"]
```

Linhas tracejadas são integração futura. Este ADR não define o
orquestrador, o webhook, o envio pelo WhatsApp nem as regras da agenda.

## Contrato aprovado: estado opaco e `RoleTool`

O contrato da JBK-102 pedia conversa mínima, resultados de função
ligados ao id, e saída com texto e/ou chamadas (id, nome, argumentos
JSON), motivo de parada e consumo quando houver. Dois acréscimos foram
aprovados com o PR 80 e estão no código.

### `ProviderState`

`Message.ProviderState` e `Response.ProviderState` são `[]byte`. O
orquestrador guarda o valor e o reenvia na mensagem do assistente, sem
interpretar. O caminho previsto é `Response.AssistantMessage()`.

O envelope, montado em `guard.go`, é JSON:

```json
{"provider": "claude", "data": []}
```

`provider` é `claude` ou `gemini`. `decodeState` devolve falso quando o
campo está vazio, o JSON não é esse envelope, o `provider` é outro ou o
`data` não decodifica no tipo daquele adaptador. Nesse caso o adaptador
reconstrói o turno com os campos neutros (`Text`, `ToolCalls`).

- **Claude.** `data` é uma lista de blocos locais `{thinking, signature}`
  ou `{redacted}`. Só existe estado quando a resposta trouxe bloco de
  raciocínio. Na volta, esses blocos vão no início do turno do
  assistente; em seguida o adaptador acrescenta o texto e as chamadas
  dos campos neutros. O texto da resposta ao chamador não inclui o
  raciocínio.
- **Gemini.** `data` é o JSON de `[]*genai.Part` e só é gravado quando
  alguma parte tem `thoughtSignature`. Na volta, se a lista decodifica
  e não está vazia, o adaptador envia essas partes e não relê `Text`
  nem `ToolCalls` da mesma mensagem. Partes com `thought: true` não
  entram em `Response.Text`. Lista vazia cai nos campos neutros.

O formato de `data` é detalhe do adaptador. Para o orquestrador os bytes
são opacos. O estado do Gemini acompanha as tags JSON de `genai.Part`
da v1.77.0 (`thoughtSignature` entre elas). Uma troca de SDK que mude
essas tags faz o `decodeState` falhar e a próxima chamada seguir só com
os campos neutros, sem a assinatura.

### `RoleTool`

O resultado de cada chamada vai numa mensagem `RoleTool`, no
`ToolResult` com `CallID`, `Content` e `IsError`. Não vai no texto do
usuário. A validação, antes de qualquer rede, exige:

- toda chamada do último assistente tem resultado, e o `CallID` é um id
  ainda pendente;
- o conteúdo do resultado não é vazio;
- a mensagem de ferramenta não leva texto nem novas chamadas;
- ids de chamada são únicos na conversa;
- a conversa termina em usuário ou em ferramenta.

Várias mensagens `RoleTool` seguidas viram um único turno de usuário
antes da próxima mensagem de usuário ou de assistente.

A ligação pelo id existe no contrato neutro. No fio, os adaptadores
divergem:

- **Claude.** Cada resultado vira um bloco `tool_result` com
  `tool_use_id` igual ao `CallID`, o conteúdo em string e `is_error`
  quando `IsError` é verdadeiro. Argumentos vazios saem como `{}`.
- **Gemini.** O fio não carrega o id. O adaptador guarda, ao ver o
  assistente, o nome e a ordem de cada `CallID`. Os resultados são
  reordenados para essa ordem, mesmo que o chamador os tenha entregue
  fora de ordem ou em mensagens separadas. O corpo é
  `{"output": "<conteúdo>"}` ou, se `IsError`, `{"error": "<conteúdo>"}`.
  Se a resposta do Gemini omite o id da chamada, o adaptador cria
  `call_<n>`, com `n` igual à quantidade de chamadas já vistas na
  conversa mais a posição na resposta. Um id repetido em relação ao
  histórico é recusado na validação da saída.

## Alternativas descartadas

- **`net/http` direto, sem SDK.** Nenhuma dependência nova. O pacote
  passaria a manter URL, autenticação, blocos de conteúdo, assinaturas
  de raciocínio, esquema de função e classificação de erro HTTP dos dois
  provedores. Os SDKs oficiais já entregam blocos tipados, erro HTTP
  tipado e cliente HTTP injetável, que é o que os testes usam. O custo
  fica isolado em `claude.go` e `gemini.go`: um dos dois pode ser
  reescrito sobre `net/http` depois, sem mudar `Provider`.
- **Um único provedor.** A configuração precisa escolher Claude, Gemini
  ou o simulador. Um só SDK deixaria o outro caminho de fora.
- **Vertex, Bedrock ou outro backend do mesmo módulo.** O Gemini está
  fixo em `BackendGeminiAPI`. O Claude usa o cliente da API pública. Os
  subpacotes `bedrock`, `vertex` e `aws` do SDK da Anthropic não são
  importados por `api/internal/ai`, e o tidy não acrescentou
  `google.golang.org/api`, `github.com/modelcontextprotocol/go-sdk` nem
  `github.com/aws/aws-sdk-go-v2/config`, que o `go.mod` daquele SDK
  declara para esses outros pacotes. O `aws-sdk-go-v2` que já estava no
  módulo é o do armazenamento S3, anterior a esta decisão.
- **Biblioteca única de vários provedores.** Outra dependência, e as
  diferenças de fio (id da chamada, assinatura, motivo de parada)
  continuariam tendo de ser normalizadas aqui.
- **Deixar o retry a cargo de cada SDK.** A política ficaria diferente
  entre Claude, Gemini e o simulador, e um upgrade poderia repetir a
  chamada duas vezes. A repetição fica em `guarded`.

## Consequências

### Peso das dependências

O PR 80 acrescentou as duas linhas diretas e 24 módulos indiretos, com
137 linhas a mais em `api/go.sum`. Versões abaixo são as selecionadas em
`api/go.mod`, conferidas no `api/go.sum`.

O import de um pacote Go compila o pacote inteiro, não só a função
chamada.

- O pacote raiz do SDK da Anthropic inclui `message.go` e `option`
  (`tidwall/gjson`, `tidwall/sjson`), `schemautil.go`
  (`invopop/jsonschema`) e `betawebhook.go`
  (`standard-webhooks/.../libraries`). O caminho de requisição importa
  `go.opentelemetry.io/otel/trace`. Os módulos OpenTelemetry já estavam
  no `go.mod`; este PR não os acrescentou nem mudou a versão.
- O pacote `genai` importa `cloud.google.com/go/auth`,
  `.../auth/credentials`, `.../auth/httptransport` e o subpacote
  `interactions`, mesmo na chamada `GenerateContent` com chave de API.
  `types.go` importa `cloud.google.com/go/civil`, pacote que está dentro
  do módulo `cloud.google.com/go` v0.116.0. `live.go`, no mesmo pacote,
  importa `github.com/gorilla/websocket`. O produto não chama Live.
- `github.com/eliben/go-sentencepiece` está no `go.mod` do genai v1.77.0
  e não está no `api/go.mod`: o pacote `tokenizer` não é importado.

Módulos indiretos acrescentados:

| Módulo | Versão selecionada |
|--------|--------------------|
| `cloud.google.com/go` | `v0.116.0` |
| `cloud.google.com/go/auth` | `v0.18.2` |
| `cloud.google.com/go/compute/metadata` | `v0.9.0` |
| `github.com/bahlo/generic-list-go` | `v0.2.0` |
| `github.com/buger/jsonparser` | `v1.1.2` |
| `github.com/golang/groupcache` | `v0.0.0-20210331224755-41bb18bfe9da` |
| `github.com/google/go-cmp` | `v0.7.0` |
| `github.com/google/s2a-go` | `v0.1.9` |
| `github.com/googleapis/enterprise-certificate-proxy` | `v0.3.11` |
| `github.com/googleapis/gax-go/v2` | `v2.17.0` |
| `github.com/gorilla/websocket` | `v1.5.3` |
| `github.com/invopop/jsonschema` | `v0.14.0` |
| `github.com/pb33f/ordered-map/v2` | `v2.3.1` |
| `github.com/standard-webhooks/standard-webhooks/libraries` | `v0.0.1` |
| `github.com/tidwall/gjson` | `v1.18.0` |
| `github.com/tidwall/match` | `v1.1.1` |
| `github.com/tidwall/pretty` | `v1.2.1` |
| `github.com/tidwall/sjson` | `v1.2.5` |
| `go.opencensus.io` | `v0.24.0` |
| `go.yaml.in/yaml/v4` | `v4.0.0-rc.2` |
| `golang.org/x/net` | `v0.58.0` |
| `google.golang.org/genproto/googleapis/rpc` | `v0.0.0-20260831171406-18b4a7587f8a` |
| `google.golang.org/grpc` | `v1.83.2` |
| `google.golang.org/protobuf` | `v1.36.12` |

O `go.mod` do genai v1.77.0 pede, no mínimo, `cloud.google.com/go/auth`
v0.9.3 e `google.golang.org/grpc` v1.66.2. O tidy do PR 80 selecionou
auth v0.18.2 e grpc v1.83.2. O `go.mod` do grpc v1.83.2 exige auth
v0.18.2. As versões que valem para o build são as da tabela. Este ADR
não afirma que os mínimos escritos no SDK compilam o `genai` v1.77.0.

`grpc`, `protobuf` e `cloud.google.com/go/auth` entram no grafo mesmo
com `BackendGeminiAPI` e chave no cabeçalho. O peso grande desta decisão
é esse grafo do Gemini, mais o pacote raiz do SDK da Anthropic (JSON,
esquema e webhook no mesmo pacote Go).

### Manutenção

- Subir a versão de um SDK é mudança deliberada de `api/go.mod` /
  `api/go.sum`. A suíte `go test ./internal/ai` cobre a fiação com
  transporte falso, sem chave real e sem rede. Uma versão nova pode
  mudar o JSON de `genai.Part` e o formato de erro; o estado opaco
  antigo do Gemini deixa de decodificar e a chamada seguinte segue sem
  assinatura.
- Manter `WithMaxRetries(0)` no Claude e `RetryOptions` nil no Gemini.
  Religar o retry do SDK soma com o de `guarded`.
- Provedor novo é outro arquivo atrás de `Provider`, com os mesmos
  testes de contrato. Tipos públicos continuam sem importar SDK.
- O orquestrador, o `server` e `selfschedule` não importam estes
  módulos. A agenda segue o [ADR 0006](0006-autoatendimento-agenda.md).

### O que os dois provedores compartilham no contrato

Os dois devolvem `Response` com texto, `ToolCalls`, `StopReason`,
`Usage` quando o mapeamento abaixo produz um, e `Attempts`. Nomes de
função passam pela mesma expressão, descrita no código como a
interseção do que os dois aceitam:
`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`. O esquema precisa ser um objeto JSON;
`type`, se vier, é `"object"`. Esquema vazio vira objeto sem
propriedades. Palavras extras do esquema seguem no pedido: no Claude,
fora de `properties` e `required`, vão em `ExtraFields`; no Gemini o
objeto inteiro vai em `parametersJsonSchema`.

A chave sai no cabeçalho que o SDK monta, conferido pelo teste de
contrato com transporte falso: Claude em `Authorization: Bearer <chave>`,
Gemini em `X-Goog-Api-Key`.

Limites da `Config`, iguais para os três provedores, com o padrão entre
parênteses: saída de 1 a 16000 tokens (2048); entrada em bytes
(200000); timeout por tentativa (30s); de 1 a 10 tentativas (3); espera
de 500ms até 5s. O teto 16000 é `maxOutputTokensLimit` em `config.go`.
O comentário nesse arquivo atribui o teto ao SDK da Anthropic sem
streaming. No SDK v2.7.0, `CalculateNonStreamingTimeout` (chamado por
`Messages.New`) devolve erro quando a duração estimada passa de 10
minutos — uma hora vezes `max_tokens` dividido por 128000 — ou quando
`max_tokens` passa de `constant.ModelNonStreamingTokens` para um id de
modelo listado ali (8192, nos ids opus desse mapa). 16000 fica abaixo
da conta dos 10 minutos e acima desses 8192. Para um id desse mapa, a
`Config` aceita 16000 e o `Messages.New` falha antes do HTTP. Esse erro
não é `*anthropic.Error`; `claudeError` o devolve cru e `guarded` o
classifica como `ErrInvalidResponse` com detalhe `undecodable
response`. O mesmo teto da `Config` vale para o Gemini e para o
simulador. Não há streaming. O teto local não descreve o máximo da API
do Gemini.

O limite de entrada soma bytes de sistema, texto, estado opaco,
nomes, argumentos, resultados e definições. Não é contagem de tokens.
O pacote não tokeniza.

Erros públicos são os `Err*` de `errors.go`. A mensagem do provedor e o
texto da conversa não entram no `Error` nem no log. O log leva
provedor, modelo, tentativa, duração, motivo de parada, quantidade de
chamadas e tokens.

## Compatibilidade entre provedores

O orquestrador fala com qualquer `Provider` pelo mesmo `Request` e o
mesmo `Response`. O fio, o motivo de parada, o consumo e o estado opaco
continuam os de cada adaptador. Os testes que sustentam o que segue
usam transporte HTTP falso.

**Motivo de parada.** O mapa perde detalhe.

| Saída do provedor | `StopReason` |
|-------------------|--------------|
| Claude `end_turn` e `stop_sequence` | `end_turn` |
| Claude `tool_use` | `tool_use` |
| Claude `max_tokens` e `model_context_window_exceeded` | `max_tokens` |
| Claude `refusal` | `refusal` |
| Claude `pause_turn` e qualquer outro valor | `other` |
| Gemini `STOP` ou `FINISH_REASON_UNSPECIFIED`, com chamada | `tool_use` |
| Gemini `STOP` ou `FINISH_REASON_UNSPECIFIED`, sem chamada | `end_turn` |
| Gemini `MAX_TOKENS` | `max_tokens` |
| Gemini `SAFETY`, `BLOCKLIST`, `PROHIBITED_CONTENT`, `SPII`, `RECITATION` | `refusal` |
| Gemini bloqueio do prompt, sem candidatos | `refusal` |
| Gemini `OTHER`, `LANGUAGE` e qualquer outro valor | `other` |

`MALFORMED_FUNCTION_CALL` do Gemini não vira `StopReason`: é
`ErrInvalidResponse` com nova tentativa, até `MaxAttempts`. Resposta
sem texto, sem chamada e com motivo que não seja `max_tokens` nem
`refusal` também é `ErrInvalidResponse`, sem nova tentativa. Chamada
cortada por `max_tokens` é inválida.

**Consumo.** No Claude, `Usage` copia `input_tokens` e `output_tokens`.
Cache, geo, tier e `output_tokens_details` ficam de fora. O comentário
do tipo `Usage` no SDK v2.7.0 descreve `output_tokens` como o total
usado na cobrança, com o detalhamento só para observabilidade; o
adaptador não separa raciocínio. No Gemini, `Usage` é nil quando não há
`usageMetadata`. `InputTokens` é `promptTokenCount`. `OutputTokens` é a
soma de `candidatesTokenCount` e `thoughtsTokenCount`. Os dois
`Usage` medem coisas diferentes.

**Tentativas.** 429 é `ErrRateLimited` e pode repetir. 401 e 403 são
`ErrAuth` e não repetem. 413 é `ErrContextTooLarge`. 408 é `ErrTimeout`
e pode repetir. 5xx, inclusive 529, é `ErrUnavailable` e pode repetir.
Outro 4xx é `ErrBadRequest` e não repete. `Retry-After` só é lido no
Claude, e só se o valor for um inteiro de segundos; data HTTP vale como
ausente. O valor entra na espera e continua limitado a `RetryMaxDelay`.
O erro do Gemini (`APIError`) traz código e mensagem, sem os
cabeçalhos, então o adaptador não lê `Retry-After` nesse provedor. O
teste de contrato pula esse caso no Gemini.

**Estado e troca de provedor.** Estado com outro `provider` no envelope
é ignorado. O teste manda um turno de texto com envelope `outro` e
confere que essa assinatura não sai no corpo, e que o texto neutro sai.
A suíte para aí: um turno de ferramenta nascido no outro provedor, e a
resposta da API real a esse histórico, ficam de fora.

Seguir no mesmo provedor e reenviar `AssistantMessage()` devolve os
blocos de raciocínio do Claude e as partes assinadas do Gemini. Se o
chamador alterar `Text` ou `ToolCalls` e mantiver o `ProviderState`, o
Claude envia o raciocínio guardado mais o texto e as chamadas já
alterados; o Gemini, com partes não vazias no estado, envia as partes
guardadas e ignora a alteração. Trocar o `Config.Model` no meio da
conversa não é conferido contra o estado: a assinatura vai do mesmo
jeito.

**Funções.** Dois pedidos Gemini com o mesmo nome se distinguem, no
fio, pela ordem das chamadas, não pelo id. O id sintético `call_<n>`
só existe quando a resposta não trouxe id. Se esse texto coincidir com
um id já usado na conversa, a validação da saída recusa a resposta. O
teste cobre a sequência `call_1`, `call_2`, `call_3` quando todas as
respostas omitem o id.

**O que esta decisão não estabelece.** Comportamento do modelo, aceite
pela API real de um histórico montado no outro provedor, equivalência
de custo em tokens, streaming, Vertex, Bedrock, listagem de modelos e
o teto de saída que a API do Gemini aceitaria acima de 16000. A
homologação com provedor real continua condicionada a orçamento
aprovado, como na JBK-102. Nenhuma chamada paga foi feita para escrever
este ADR.

## Fora desta decisão

- Orquestração da conversa, limite total de ações de agenda e testes
  dessa conversa: [JBK-104](https://linear.app/jbksystems/issue/JBK-104).
  Esse trabalho usa `Provider` e o simulador; não importa SDK e não
  altera este registro.
- Identidade, confirmação e escrita na agenda:
  [ADR 0006](0006-autoatendimento-agenda.md) e
  [JBK-101](https://linear.app/jbksystems/issue/JBK-101).
- Transporte e envio pelo WhatsApp, cadastro de destinos e tela de
  configuração.
- Copilot da equipe descrito em [features.md](../features.md). É outro
  uso de modelo, ainda sem este pacote.

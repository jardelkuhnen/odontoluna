# ADR 0010 — Chamada à IA fora da transação: reserva curta com token e prazo

**Status:** aceita (07/11/2026), implementada na JBK-108 · **Contexto:** [JBK-108](https://linear.app/jbksystems/issue/JBK-108), em cima da sessão persistente ([ADR 0008](0008-sessao-de-conversa.md)), da agenda ([ADR 0006](0006-autoatendimento-agenda.md)) e do provedor por clínica ([ADR 0009](0009-provedor-por-clinica.md))

## Problema

`Orchestrator.Handle` chama `Repository.WithLocked`, que abre uma transação,
faz `select … for update` na linha de `assist_sessions` e só faz commit depois
de `handleLocked` terminar. Dentro desse intervalo está `provider.Generate`,
até `MaxIterations` vezes, limitado só por `MaxDuration` (20 s). Consequências
com provedor real:

- a transação (e a conexão do pool que a sustenta) fica ocupada durante a
  espera pelo modelo; `Resolve`, `Propose*` e `Confirm` ainda abrem **outras**
  conexões do mesmo pool, então cada mensagem consome duas ou mais;
- a trava de linha faz a próxima mensagem da mesma conversa esperar pela IA
  da anterior sem necessidade de banco;
- um pool pequeno trava com poucas conversas lentas.

O que a trava de linha realmente protege hoje é só isto: **uma mensagem por
conversa por vez**, com o estado da sessão lido e gravado sem intercalação.
`Confirm` e `Propose*` não participam dessa transação (usam o pool do
`selfschedule`); a unicidade da confirmação já vem de `ClaimConfirmation`
([ADR 0006](0006-autoatendimento-agenda.md)). Então a exclusão mútua pode sair
do banco-como-mutex e virar um dado: uma reserva com dono e prazo.

## Decisão

Trocar a transação longa por uma **reserva (lease) na própria linha da
sessão**: um token aleatório e um prazo, gravados em instruções curtas e
únicas. Nada fica aberto no banco enquanto o processo espera o modelo.

1. **Reserve** (uma instrução `UPDATE … RETURNING`, sem `for update`, sem
   transação): grava `processing_token = <uuid novo>` e
   `processing_until = agora + TTL` **somente se** a linha está livre
   (`processing_token is null or processing_until <= agora`). Devolve a sessão
   (já descartada se vencida, como hoje). Linha ocupada: `ErrSessionBusy`
   internamente, tratado pela política de ordenação abaixo.
2. **Processar fora do banco.** `handleLocked` (replay, `Resolve`, aceite ou
   recusa, `converse`, `Generate`, `Propose*`, `Confirm`) roda sem transação e
   sem trava. A sessão é uma cópia em memória; o dono da reserva é o único
   autorizado a gravá-la.
3. **Revalidar nos pontos de decisão.**
   - *Antes de executar qualquer ação:* depois de cada resposta do modelo que
     traz chamadas de função (antes de executá-las), e antes de `Confirm`, o
     dono faz **Renew** (`UPDATE … WHERE token = <meu>`; zero
     linhas = reserva perdida) e, depois de `Generate`, chama `Resolve` de novo
     exigindo o mesmo `clinic_id` e o mesmo `patient_id`. Reserva perdida ou
     identidade diferente: nenhuma chamada do modelo é executada, nada é
     gravado, e o processamento termina (`ErrSessionConflict` no primeiro caso;
     encaminhamento à recepção no segundo).
   - *Antes de persistir:* **Commit** é uma transação curta (só instruções
     locais, nenhuma espera externa) que grava o estado com
     `WHERE id = … AND clinic_id = … AND processing_token = <meu> AND version = <lida>`,
     reescreve os ids de chamada, zera `processing_token/until` e incrementa
     `version`. Zero linhas = `ErrSessionConflict`: o resultado obsoleto é
     descartado, não sobrescreve estado mais novo.
4. **Release** (`UPDATE … WHERE token = <meu>`): quando o processamento termina
   com erro, pânico ou abandono, devolve a linha sem alterar o estado. Se o
   Release falhar, a reserva expira sozinha.
5. **Finalização com contexto destacado.** Commit e Release usam
   `context.WithoutCancel(ctx)` com teto de 5 s. Timeout de `MaxDuration` ou
   cancelamento do chamador não deixam a reserva presa nem perdem a resposta já
   calculada (`finish` já devolve o que foi proposto até ali).

`TTL = MaxDuration + 15 s`: cobre o pior processamento legítimo (o contexto da
mensagem já é limitado por `MaxDuration`) mais a finalização. O `Renew` depois
de cada `Generate` estende o prazo, mas o TTL já não depende dele. Um
heartbeat em segundo plano **não** existe: seria goroutine e conexão a mais
para um limite que o contexto já impõe.

O relógio dos prazos é o do orquestrador (`WithClock`), passado por parâmetro,
como nos prazos da sessão. Os testes avançam o relógio para vencer reservas
sem `sleep`.

### Máquina de estados

A *reserva* é derivada de duas colunas; "vencida" não é estado gravado.

```mermaid
stateDiagram-v2
  [*] --> Livre: Ensure (insert … on conflict do nothing)
  Livre --> Reservada: Reserve (token novo, prazo = agora + TTL)
  Reservada --> Reservada: Renew (mesmo token)
  Reservada --> Livre: Commit ou Release (token confere)
  Reservada --> Vencida: prazo passou, ninguém tomou
  Vencida --> Livre: Commit ou Release do dono antigo (token ainda confere)
  Vencida --> Reservada: Reserve de outro processo (token novo; o antigo fica cercado)
  Livre --> [*]: DeleteExpired (sessão vencida)
  Vencida --> [*]: DeleteExpired (sessão vencida)
```

Regras:

- Só **Reservada com prazo futuro** impede outro `Reserve`. `Vencida` aceita
  `Reserve`; o token novo invalida o antigo: `Renew`, `Commit` e `Release` do
  dono antigo afetam 0 linhas e ele para (cercamento / *fencing*).
- Dono antigo que **não** foi substituído ainda pode `Renew`/`Commit` (o token
  continua igual): ninguém tocou no estado, então gravar é seguro.
- `DeleteExpired` não apaga linha com reserva ativa
  (`processing_until > agora`). Linha vencida e sem reserva ativa continua sendo
  apagada pela retenção, então nada fica preso indefinidamente.
- Conteúdo da sessão (`awaiting_name`, proposta pendente, ids de chamada,
  última resposta) segue o [ADR 0008](0008-sessao-de-conversa.md), inalterado.

### Fluxo de uma mensagem

```mermaid
sequenceDiagram
  autonumber
  participant T as Transporte (futuro)
  participant O as Orchestrator.Handle
  participant DB as Postgres (assist_sessions)
  participant S as selfschedule
  participant P as Provedor de IA

  T->>O: Handle(turn)
  O->>S: DestinationClinic
  loop até obter a reserva ou estourar MaxDuration
    O->>DB: Reserve (1 UPDATE, sem transação)
    DB-->>O: sessão, ou 0 linhas (ocupada: espera 20 a 250 ms)
  end
  Note over O,DB: nenhuma transação e nenhuma trava de linha daqui em diante
  O->>O: replay? (mesma mensagem da última resposta)
  O->>S: Resolve (identidade)
  alt aceite explícito da proposta pendente
    O->>DB: Renew (token é meu?)
    O->>S: Confirm (uso único, revalida agenda)
  else conversa com o modelo
    O->>P: Generate (bloqueio aqui NÃO prende banco)
    P-->>O: texto ou chamadas de função
    Note over O,DB: só se vieram chamadas: revalida antes de executá-las
    O->>DB: Renew (token é meu?)
    O->>S: Resolve de novo (mesma clínica e paciente?)
    O->>S: Propose* / consultas (revalidam agenda)
  end
  O->>DB: Commit (transação curta: estado + libera reserva)
  O-->>T: Reply
  Note over O,DB: erro, pânico ou abandono: Release; se falhar, a reserva vence sozinha
```

### Política de ordenação da mesma conversa

Conversa = clínica + canal + destino + telefone normalizado (a chave da sessão).

- **No máximo uma mensagem em processamento por conversa.** As outras ficam
  esperando em memória (nenhuma conexão, nenhuma transação): tentam `Reserve`
  de novo com espera crescente de 20 ms a 250 ms, até o `MaxDuration` do
  próprio `Handle`. Passou disso: `ErrSessionBusy`, **nada aplicado**, e o
  transporte pode reentregar com segurança.
- **A ordem é a de aquisição da reserva, sem fila estrita.** A trava de linha
  antiga formava uma fila quase FIFO no Postgres; o `Reserve` por consulta
  repetida não. Mensagens enviadas em rajada podem ser tratadas fora da ordem
  de chegada. Isso já era verdade entre processos sem coordenação e não muda a
  segurança: aceite só vale sobre a proposta pendente da sessão e a
  confirmação é de uso único. Ordem estrita por conversa, se o canal exigir
  (por exemplo pelo horário do evento), é do transporte, que ainda não existe,
  e fica fora desta decisão.
- **Conversas diferentes nunca esperam umas pelas outras:** a reserva é por
  linha, e nenhuma trava é compartilhada.
- **Reentrega idêntica enquanto a primeira ainda processa** espera a reserva
  como qualquer outra mensagem; ao obtê-la encontra o hash e a resposta já
  gravados e devolve a mesma resposta sem chamar o modelo nem `Confirm`. Se a
  primeira morreu antes do Commit, nada foi gravado e a reentrega é tratada
  como mensagem nova (ver recuperação).

### Idempotência e confirmação de uso único

Nada disso muda de dono; a reserva só impede que duas execuções intercalem.

- **Reentrega idêntica:** continua sendo `messageFingerprint` + `lastReply` na
  sessão (ADR 0008), agora lida depois de obter a reserva.
- **Ids de chamada executados:** continuam em `assist_session_calls`, regravados
  no Commit. Quem perde a reserva não regrava.
- **Confirmação:** `Confirm` segue fora das funções do modelo e só corre com
  aceite explícito sobre a proposta pendente da sessão. A garantia de uso único
  continua sendo `ClaimConfirmation` (`UPDATE … WHERE used_at IS NULL AND
  expires_at > agora`), que não depende da reserva: mesmo que duas execuções
  chegassem a `Confirm` juntas, só uma ganha. A reserva só diminui a
  probabilidade e o `Renew` antes de `Confirm` corta a execução de quem já
  perdeu a reserva.
- **Disponibilidade de agenda:** `Propose*` e `Confirm` revalidam horário,
  prazo e estado da consulta com o relógio de agora, como no ADR 0006.
  Inalterado. A janela do `Generate` não "congela" um horário.
- **Provedor e modelo por clínica:** `ProviderSource` continua sendo chamada
  com o `clinic_id` da identidade, uma vez por mensagem que vai ao modelo
  ([ADR 0009](0009-provedor-por-clinica.md)). Salvar a escolha na tela vale na
  mensagem seguinte; uma chamada já em voo termina com o provedor que escolheu.

### Recuperação

| Falha | Efeito | Recuperação |
|-------|--------|-------------|
| `Generate` lento, travado ou com timeout | Nenhuma transação aberta. O contexto vence em `MaxDuration`; `finish` devolve o que existe (proposta ou encaminhamento) | Commit com contexto destacado grava a resposta e libera; a reentrega idêntica recebe a mesma resposta (comportamento do ADR 0008, inalterado) |
| Erro do provedor | Igual: encaminhamento à recepção, como hoje | Igual |
| Cancelamento do chamador | O contexto do processamento é cancelado; a finalização usa contexto destacado | Reserva liberada; resposta gravada para a reentrega |
| Worker morre antes do Commit | Nada gravado; a linha fica reservada até `processing_until` | Depois do prazo (no máximo `MaxDuration + 15 s`, 35 s no padrão) o próximo `Reserve` assume com token novo. `Propose` que ele tivesse criado vira confirmação órfã sem ponteiro: inofensiva, vence em 10 min |
| Worker morre depois de `Claim`/`Confirm` e antes do Commit | A agenda pode ter mudado; a sessão ainda aponta a proposta | **Nunca reaplica:** o `Claim` já está consumido, então o próximo aceite recebe "Essa confirmação já foi usada. Nada foi alterado de novo." (`ErrConfirmationUsed`) |
| Worker lento perde a reserva (outro assumiu) | `Renew` ou `Commit` afetam 0 linhas → `ErrSessionConflict` | Nenhuma ação executada depois da perda; nada sobrescrito; o transporte pode reentregar |
| `Release` falha | Reserva presa até o prazo | Vence sozinha |
| `DeleteExpired` durante processamento | Não apaga linha com reserva ativa | — |
| Banco indisponível em `Reserve` | Erro de infraestrutura, nada aplicado | Retentativa do transporte |

Riscos residuais, aceitos e documentados:

1. **Pausa longa entre o `Renew` e a ação** (processo parado por mais que o TTL
   exatamente nessa janela): duplicata continua impossível (uso único), mas a
   ação pode rodar depois de uma mensagem mais nova do paciente que tenha
   cancelado a proposta. Reduzir isso exigiria cercar o `Confirm` dentro do
   `selfschedule`, que esta entrega preserva.
2. **Confirmação consumida e Commit perdido:** a agenda está certa, mas a
   resposta ao paciente é a de "já foi usada". Um marcador durável de
   intenção (`confirming`) eliminaria a ambiguidade; foi descartado por
   custo e por não haver transporte que entregue a resposta ainda. Reabrir se
   a homologação mostrar o caso.

### Contrato futuro: pausa e retomada por humano (NÃO implementado)

Esta decisão **não** implementa pausa nem retomada. Ela só deixa o ponto de
encaixe:

- A pausa será um estado **da sessão** gravado pelo transporte ao receber o
  evento de atendimento humano (JBK-100). Quem o grava usa a mesma linha e as
  mesmas regras de token: `Reserve` devolve a sessão com a marca de pausa, e o
  processamento não chama o modelo nem executa ação.
- `Renew` (a revalidação depois de `Generate`) passará a falhar com a marca de
  pausa. Assim, uma resposta de IA em voo quando a recepção assumiu é
  descartada, não enviada.
- Ao pausar, a proposta pendente é descartada. Aceite depois da retomada não
  confirma o que foi proposto antes.
- Retomada é uma ação explícita que limpa a marca. Não existe retomada
  automática por tempo.

Nada disso existe no código, no schema ou na API depois desta entrega.

## O que muda no schema

Uma migração, criada com `make -C api migration name=assist_session_reservation`
(versão por timestamp, `Down` funcional), em `assist_sessions`:

```sql
alter table assist_sessions
  add column processing_token uuid,
  add column processing_until timestamptz,
  add constraint assist_sessions_lease_pair
    check ((processing_token is null) = (processing_until is null));
```

`Down`: remove a constraint e as duas colunas. Linhas existentes ficam livres
(`null`), sem backfill. Sem tabela nova e sem índice novo: a reserva é sempre
acessada pela chave única `(clinic_id, channel, destination, phone)`.

Queries de `db/queries/assist.sql` (todas continuam com `clinic_id`):

- novas: `ReserveAssistSession` (`update … where chave and livre … returning`),
  `RenewAssistSession` e `ReleaseAssistSession` (ambas `… and processing_token = @token`);
- alteradas: `UpdateAssistSession` e `DeleteAssistSession` passam a exigir
  `processing_token = @token`, e `UpdateAssistSession` zera a reserva;
  `DeleteExpiredAssistSessions` ignora linha com `processing_until > @now`;
- removida: `LockAssistSession` (`for update`).

`make -C api sqlc` regera `internal/db`. Aplicar só no banco local ou nos
testes (`make -C api migrate`); nunca `migrate-remote`.

Código: `assist.Repository` troca `WithLocked` por `Reserve` e um tipo
`Reservation` com `Renew`, `Commit` e `Release`; `Orchestrator.Handle` faz a
espera e a finalização; `internal/server` não muda (nada o instancia, ADR 0009).
Como ainda não há chamador em produção, não há implantação convivendo com a
versão antiga do `select … for update`.

## Alternativas descartadas

- **Duas transações com a trava só no começo e no fim** (carregar com
  `for update`, commit, `Generate`, `for update` de novo e comparar `version`).
  Nesse intervalo nada impede outra mensagem da mesma conversa de rodar em
  paralelo: dois `Generate` pagos, duas propostas, e o perdedor só descobre ao
  gravar. É controle otimista sem exclusão: a reentrega idêntica em voo
  chamaria o provedor duas vezes. Não cumpre "proteção contra repetição" sem
  retrabalho.
- **`pg_advisory_lock` de sessão** durante o `Generate`. Prende uma conexão do
  pool até o fim do `Generate` (o lock é da conexão). É exatamente o problema.
- **Mutex ou `singleflight` em memória por conversa.** Não vale entre
  processos nem sobrevive a restart; é o defeito que o ADR 0008 resolveu.
- **Fila de mensagens com worker assíncrono (outbox).** Resolve ordem e
  retentativa, mas exige o transporte, o envio assíncrono e outra tabela.
  Cresce além do problema e adianta decisões do canal ainda não validado
  (JBK-100). Reavaliar com o transporte.
- **Tabela de reservas separada de `assist_sessions`.** Duas linhas para manter
  coerentes e um join na reserva, sem ganho: a reserva já pertence à
  conversa e `DeleteExpired` já limpa a linha.
- **Reserva só com prazo, sem token.** Não cerca o dono antigo: quem perdeu a
  reserva ainda gravaria por cima do novo. O token é o que faz o `Commit`
  recusar resultado obsoleto.
- **Heartbeat em segundo plano.** Goroutine e conexão periódica para
  sustentar um prazo que o `MaxDuration` do contexto já limita.
- **Retornar `ErrSessionBusy` imediatamente.** Simples, mas muda o contrato:
  hoje a segunda mensagem espera e é atendida. Esperar com teto preserva isso
  e deixa a reentrega idêntica receber a resposta gravada sem o transporte
  reenviar.
- **Marcador `confirming` antes de `Confirm`.** Ver risco residual 2.

## Como cada critério será provado

Testes determinísticos, offline, com `ai.Simulator`/provedor falso que bloqueia
em canal e relógio injetado. Os de integração usam Postgres real
(`testutil.NewDB`, um banco por teste).

| Critério da JBK-108 | Prova (`api/internal/assist`) |
|---------------------|-------|
| 1. Sem transação nem trava durante a espera | `TestGenerateBlockedHoldsNoTransactionLockOrConnection`: `Generate` bloqueado num pool com `MaxConns = 1`. `pool.Stat().AcquiredConns() == 0`; `pg_stat_activity` (outra conexão) sem backend com `xact_start` nem `idle in transaction`; `select … for update nowait` na linha da sessão passa; duas outras conversas (mesma clínica e outra clínica) concluem pela mesma e única conexão (`NewConnsCount() == 1`) |
| 2. Revalidação e resultado obsoleto | `TestStaleWorkerNeitherActsNorOverwritesNewerState` (relógio vence a reserva, outra mensagem assume, o `Generate` antigo volta: `ErrSessionConflict`, zero ação, estado novo intacto); `TestIdentityChangedDuringGenerateDoesNotAct`; `TestRepositoryFencesReplacedOwner`; unidade: `TestConfirmDoesNotActWithoutReservation`, `TestConverseStopsBeforeActingWhenReservationLost`, `TestConverseIdentityChangedHandsOff`. Agenda: as suítes de `selfschedule` e `TestConfirmationSpoofExpiryReplayAndNotice` seguem verdes |
| 3. Isolamento, concorrência, repetição, uso único | `TestReservationIsolationBetweenClinics` e `TestReservationTokenIsScopedToClinic` (`testutil.TwoClinics`); `TestSameConversationSerializesAndInFlightRedeliveryReplays` (4 entregas idênticas em voo: 2 chamadas ao modelo, 1 proposta, mesma resposta); `TestDifferentMessagesOfSameConversationAreOrderedByReservation`; `TestConcurrentConfirmIsSingleUse` (existente) |
| 4. Timeout, falha, cancelamento, reinício | `TestTimeoutFailureCancelAndPanicReleaseReservation` (quatro casos); `TestCrashedWorkerReservationExpires`; `TestBusyConversationTimesOutWithoutEffect`; `TestWorkerDeathAfterConfirmationNeverReappliesOperation`; `TestExpiredButUnreplacedOwnerCanStillCommit`; `TestDeleteExpiredSkipsActiveReservation` |
| 5. Offline e conversas independentes | Todos usam `ai.Simulator`/dublês e relógio injetado, sem rede; as conversas independentes concluem com o `Generate` da primeira preso (critério 1) |
| 6. Contratos preservados | Suítes existentes de `assist` e `selfschedule` sem alteração de asserção; `Limits`, `Reply`/`Outcome` e `Confirm` intactos |

Testes de unidade (funções puras, sem banco): `leaseTTL`, `reserveBackoff`,
`sameIdentity` e o comportamento de `confirm`/`converse` com as revalidações.
Mutação ≥ 80% no diff.

## Fora desta decisão

Transporte e ativação do WhatsApp, webhook, ordem estrita por conversa,
pausa/retomada humana (só o contrato acima), fila assíncrona, heartbeat,
marcador de intenção para `Confirm`, mudança em `selfschedule.Confirm` ou em
`Limits`, e qualquer chamada a provedor real.

## Consequências

- A conexão volta ao pool antes do `Generate`. Cada mensagem passa a ocupar o
  banco só em instruções curtas: `Reserve`, `Renew`, `Commit` (uma transação
  curta) e as consultas do `selfschedule`.
- Uma mensagem a mais por conversa não pesa no banco enquanto espera; pesa só
  em memória e em consultas leves de reserva (no máximo uma a cada 250 ms por
  mensagem esperando).
- Perde-se a fila implícita da trava de linha (política de ordenação acima).
- Há duas colunas novas e quatro queries novas ou alteradas; `LockAssistSession`
  deixa de existir. O ADR 0008, seção "Concorrência", passa a ser regida por
  este: a linha não é mais travada durante a mensagem.
- Falha de worker deixa a conversa indisponível por no máximo
  `MaxDuration + 15 s`, em vez de depender do rollback do banco.

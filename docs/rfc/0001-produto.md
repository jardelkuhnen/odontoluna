# RFC: Construir um SaaS odontológico para o Brasil, em Go, a partir de um MVP derivado do DentalPin

| Campo | Valor |
|-------|-------|
| **Impacto** | ALTO — define a linguagem, a arquitetura, o mercado e o modelo de negócio do produto; envolve dados de saúde (LGPD) e uma questão de licença |
| **Status** | IN PROGRESS |
| **Repositório** | `github.com/jardelkuhnen/odontoluna` |
| **Driver** | _A definir_ — autor do roadmap |
| **Approver(s)** | _A definir_ |
| **Contributors** | _A definir_ — dev backend Go, dev frontend Nuxt, assessoria jurídica (licença e LGPD), contador (NFS-e) |
| **Informed** | _A definir_ |
| **Prazo da decisão** | _A definir_ |
| **Criado em** | 2026-09-24 |
| **Última atualização** | 2026-09-24 |
| **Referências** | [Roadmap MVP em Go](../roadmap.md) · [Roadmap de reescrita completa](./0001-anexo-roadmap-reescrita-completa.md) · [Funcionalidades de negócio](../features.md) · [Design system](../design-system.md) · [ADR 0004 — licença BSL](https://github.com/martinezsalmeron/dentalpin/blob/main/docs/adr/0004-bsl-license.md) |

### Histórico de revisões

| Versão | Data | Mudança |
|--------|------|---------|
| v1 | 2026-09-24 | Rascunho: reescrita do backend em Go mantendo o contrato da API (recomendava migração incremental "Strangler Fig"). |
| v2 | 2026-09-24 | Motivação corrigida (linguagem e complexidade, não desempenho). Objetivo passa a ser um **produto novo, mais simples, a partir de um MVP**. Decisões incorporadas: mercado **Brasil**, frontend **Nuxt novo fiel ao design atual**, hospedagem **SaaS**, validação inicial com **dados de demonstração pt-BR**. Adicionado o risco de **licença BSL**. |
| v3 | 2026-09-24 | Decisão do Driver: **seguir com o SaaS**. O produto é próprio: código escrito do zero, DentalPin usado só como **referência funcional e visual** (regra de "não copiar", seção 2.1). |
| v4 | 2026-09-24 | Decisão do Driver: **cópia do DentalPin permitida** (código, componentes, design, dados de seed, docs), adaptada às convenções do `AGENTS.md`. A regra de "não copiar" foi removida; o risco de licença foi **aceito pelo Driver** e passa a ser pré-condição do lançamento comercial (seção 2.1). Repositório: `odontoluna`. |

> **Escopo.** Decidir se e como construir o novo produto. O plano de entregas
> está em [roadmap.md](../roadmap.md); detalhes de
> implementação ficam para TDDs.

---

## 1. Contexto

### Estado atual

O DentalPin é um monolito modular em **FastAPI (Python) + Nuxt**, com
arquitetura de plugins: 23 módulos, ~74 mil linhas de Python, ~374
endpoints, ~95 tipos de evento, 66 migrações em branches por módulo, RBAC
com namespaces e curingas, barramento de eventos e registro de módulos
instaláveis. É voltado principalmente à Espanha (IVA, Verifactu/AEAT), mas
já tem tradução pt-BR e dados de demonstração brasileiros (BRL, CNPJ/CPF,
telefones +55).

### Problema

1. **Linguagem:** a equipe não domina Python. Manter e evoluir o código atual
   é lento e arriscado.
2. **Complexidade:** a arquitetura foi desenhada para um ecossistema de
   plugins e para o mercado espanhol. Boa parte dela (registro de módulos,
   contrato de módulo, barramento de eventos, RBAC com curingas, Verifactu)
   não é necessária para lançar um produto no Brasil.
3. **Desempenho não é o problema.** A escolha de Go é por domínio da equipe e
   simplicidade, não por velocidade.

### Objetivo

Criar um **produto SaaS para clínicas odontológicas brasileiras**, em **Go**,
usando o DentalPin como **referência** de domínio e de design, começando por
um MVP pequeno e crescendo em entregas curtas.

### Decisões já tomadas (entradas deste RFC)

| Tema | Decisão |
|------|---------|
| Mercado | **Somente Brasil** |
| Frontend | **App novo em Nuxt + Nuxt UI**, seguindo **fielmente o design atual** do DentalPin (cópia permitida) |
| Hospedagem | **SaaS** (várias clínicas em uma mesma instalação) |
| Validação inicial | **Dados de demonstração pt-BR** do DentalPin (`demo_data.py`, `catalog/seed.py`), portados para Go, no lugar de uma clínica piloto real |

### Se não decidirmos

- A equipe continua dependente de um código que não domina.
- O roadmap de reescrita completa (12 fases) recria toda a complexidade atual
  antes de colocar qualquer coisa em produção.

---

## 2. ⚠️ Bloqueio: licença do DentalPin

O DentalPin é licenciado sob **BSL 1.1** ([ADR 0004](https://github.com/martinezsalmeron/dentalpin/blob/main/docs/adr/0004-bsl-license.md)).
A concessão de uso permite uso em produção **exceto** "oferecer a terceiros
um serviço gerenciado comercial de gestão de clínicas odontológicas
substancialmente similar ao SaaS do DentalPin". Cada versão só vira Apache
2.0 **quatro anos** após o lançamento.

Este RFC propõe exatamente um SaaS comercial de gestão odontológica, e o plano
reaproveita partes do DentalPin (componentes e design do frontend, dados de
demonstração, regras de negócio, textos de i18n). Reescrever em Go **não
elimina automaticamente** o risco: componentes Vue, CSS, dados de seed e
textos copiados continuam sendo código/conteúdo licenciado.

Observações:
- Este repositório não contém o arquivo `LICENSE` citado no README; os termos
  acima vêm do ADR 0004 e precisam ser confirmados no repositório original.
- Isto não é parecer jurídico.

**Consequência para o plano:** o desenvolvimento (uso fora de produção) pode
seguir, mas **o lançamento comercial fica bloqueado** até uma destas saídas:

| Saída | Efeito no plano |
|-------|-----------------|
| A. Licença comercial ou autorização por escrito do licenciante | Permitiria copiar código e componentes |
| B. Produto próprio: nada copiado; funcionalidades e ideias como referência | Frontend, seed e textos feitos do zero; visual reproduzido com código próprio |
| C. Esperar a conversão para Apache 2.0 das versões usadas | Inviável para o prazo do MVP |

### 2.1 Decisão do Driver (v4)

**Seguir com o SaaS copiando do DentalPin o que for útil** — código Vue e
TypeScript, estilos e tokens do design system, textos, dados de demonstração,
regras de negócio e documentação —, sempre adaptado às convenções do
`AGENTS.md` (monolito simples em Go, sem módulos, eventos ou RBAC com
curingas).

- O desenvolvimento (uso fora de produção) é permitido pela BSL.
- **Risco aceito pelo Driver:** operar comercialmente um SaaS com código
  copiado do DentalPin se enquadra na restrição da BSL. Antes do lançamento
  comercial é preciso resolver a licença — saída A (licença comercial ou
  autorização do licenciante) ou substituir o que foi copiado.
- Isto não é parecer jurídico.

---

## 3. Premissas

| # | Premissa | Confiança | Gatilho de invalidação |
|---|----------|-----------|------------------------|
| 1 | A licença do DentalPin é resolvida antes do lançamento comercial (seção 2.1) | **Baixa** (não iniciado) | Licenciante nega autorização e não há tempo para substituir o código copiado |
| 2 | A equipe domina (ou vai dominar rapidamente) Go e Vue/Nuxt | Média | Curva de aprendizado atrasa a Fase 0 em mais de 2 semanas |
| 3 | Há ao menos 1 dev dedicado em tempo integral | Média | Dedicação parcial (prazos dobram) |
| 4 | O fluxo paciente → agenda → orçamento → pagamento é suficiente para uma clínica começar a usar | Média | Primeiras clínicas exigem prontuário/odontograma ou nota fiscal antes de adotar |
| 5 | Os dados de demonstração pt-BR representam bem o uso real | **Baixa** | Primeira clínica real revela fluxos não cobertos — por isso uma clínica real é recomendada logo após o MVP |
| 6 | O MVP pode operar sem emissão de NFS-e | Média | Clínicas-alvo exigem nota fiscal integrada desde o início |
| 7 | Os componentes e o design do DentalPin podem ser copiados para um app Nuxt único, sem a estrutura de layers | Alta | Componentes dependem de forma profunda da estrutura de layers |

---

## 4. Critérios de decisão

| Prioridade | Critério | Descrição | Peso |
|------------|----------|-----------|------|
| 1 | Conformidade legal | Licença de uso compatível com SaaS comercial; LGPD para dados de saúde (dados pessoais sensíveis) | **Obrigatório** |
| 2 | Isolamento entre clínicas | Em SaaS, um vazamento entre clínicas é inaceitável | **Obrigatório** |
| 3 | Domínio da stack pela equipe | Backend em Go; frontend em Vue/Nuxt | **Obrigatório** |
| 4 | Tempo até o MVP em uso | Semanas até uma clínica operar o dia no sistema | Alto |
| 5 | Simplicidade | Complexidade proporcional ao que o produto faz hoje; fácil de entender para quem chega | Alto |
| 6 | Adequação ao Brasil | CPF/CNPJ, CEP, BRL, PIX, NFS-e, convênios, fuso | Alto |
| 7 | Fidelidade ao design atual | Mesmo visual e comportamento das telas do DentalPin | Médio |
| 8 | Capacidade de evoluir | Adicionar funcionalidades sem reescrever a base | Médio |
| 9 | Compatibilidade com o DentalPin | Mesma API ou mesmo schema | Baixo |

**Regra:** a opção recomendada atende aos obrigatórios e tem a melhor
pontuação em Alto e Médio.

---

## 5. Dados relevantes

- **Tamanho do DentalPin:** 23 módulos, ~374 endpoints, ~95 eventos, 66
  migrações, 115 arquivos de teste, ~48 páginas Nuxt.
- **O que já existe para o Brasil no DentalPin:** tradução `pt.json`; dados de
  demonstração pt-BR com 1 clínica (CNPJ, São Paulo, BRL), 5 usuários, 15
  pacientes, catálogo com preços em BRL, planos, ~10 orçamentos, ~35
  consultas, faturas e pagamentos.
- **Design:** documentado em [design-system.md](../design-system.md) (tokens,
  cores, densidade, tipografia) e [ui-redesign-calm.md](https://github.com/martinezsalmeron/dentalpin/blob/main/docs/technical/ui-redesign-calm.md).
- **O que falta para o Brasil:** validação de CPF/CNPJ, busca de CEP, PIX,
  NFS-e, convênios odontológicos, regras de prontuário (CFO) e LGPD.

---

## 6. Opções consideradas

### Opção 1: Reescrita completa em Go ([anexo](./0001-anexo-roadmap-reescrita-completa.md))

Reproduzir em Go toda a arquitetura (módulos, eventos, RBAC com curingas,
migrações por módulo) e todas as funcionalidades, mantendo o contrato da API.

- **Prós:** paridade funcional total; plano já escrito.
- **Contras:** recria a complexidade que motivou a mudança (critério 5); nada
  em produção por muitos meses (critério 4); herda o foco espanhol (IVA,
  Verifactu) que precisaria ser removido depois (critério 6).
- **Custo:** GRANDE — 13–22 pessoa-mês. **Risco:** ALTO.

> A opção "migração incremental (Strangler Fig)" da v1 foi descartada: ela só
> faz sentido quando se quer manter o contrato e o schema atuais, o que deixou
> de ser objetivo.

### Opção 2: Produto novo em Go a partir de um MVP ([roadmap.md](../roadmap.md)) ⭐ Recomendada

Monolito Go simples (pacotes por domínio, sem barramento de eventos nem
registro de módulos), multi-tenancy por `clinic_id`, três papéis fixos,
frontend Nuxt novo fiel ao design atual, adaptado ao Brasil desde o início.
MVP: clínica e pacientes → agenda → catálogo e orçamentos → pagamentos.
Complexidade adicional só entra por gatilhos documentados.

- **Prós:** MVP em ~11–16 semanas; base pequena e compreensível; Brasil
  desde o primeiro dia; cada entrega vai para produção.
- **Contras:** sem paridade com o DentalPin por meses; algumas decisões
  simples (papéis fixos) vão precisar evoluir; o código copiado do frontend
  precisa ser adaptado à estrutura de app único.
- **Custo:** MÉDIO até o MVP (~3–4 pessoa-mês); o restante é incremental.
  **Risco:** MÉDIO (concentrado em licença e isolamento SaaS).

### Opção 3: Fork do DentalPin em Python, simplificado

Remover módulos que não servem ao Brasil, adaptar cadastros e lançar.

- **Prós:** caminho mais curto para ter muitas funcionalidades; zero reescrita.
- **Contras:** falha no critério obrigatório 3 (equipe não domina Python);
  mantém a arquitetura complexa (critério 5); mesma pendência de licença.
- **Custo:** PEQUENO no início, alto na manutenção. **Risco:** ALTO.

### Opção 4: Não fazer nada

Continuar com o DentalPin como está.

- **Prós:** nenhum custo imediato.
- **Contras:** não atende aos critérios 1, 3 e 6; não existe produto próprio.

### Comparação

| Critério | Peso | Op. 1 Reescrita completa | Op. 2 MVP em Go | Op. 3 Fork Python | Op. 4 Nada |
|----------|------|--------------------------|-----------------|-------------------|------------|
| Conformidade legal | Obrigatório | ⚠️ licença pendente | ⚠️ licença pendente (risco aceito, seção 2.1) | ⚠️ licença pendente | ❌ |
| Isolamento entre clínicas | Obrigatório | ✅ | ✅ (com testes por consulta) | ✅ | ✅ |
| Domínio da stack | Obrigatório | ✅ | ✅ | ❌ | ❌ |
| Tempo até MVP | Alto | Muitos meses | ~11–16 semanas | Semanas | — |
| Simplicidade | Alto | Baixa | Alta | Baixa | Baixa |
| Adequação ao Brasil | Alto | Adaptação posterior | Desde o início | Adaptação posterior | Não |
| Fidelidade ao design | Médio | Alta | Alta | Total | Total |
| Capacidade de evoluir | Médio | Alta | Alta (por gatilhos) | Média | — |
| Compatibilidade com DentalPin | Baixo | Alta | Nenhuma | Total | Total |

### Recomendação

**Opção 2.** É a única que atende ao critério de domínio da stack com
simplicidade alta, e vence nos critérios de peso alto (tempo até MVP,
simplicidade, Brasil). A licença (seção 2.1) afeta todas as opções que
reaproveitam o DentalPin e fica como pré-condição do lançamento comercial.

---

## 7. Consequências das decisões tomadas

### 7.1 Mercado Brasil

**Entra no MVP:**
- Cadastro de paciente com CPF (validado, opcional para menores), data de
  nascimento, telefone/WhatsApp +55, e-mail, endereço com CEP.
- Clínica com CNPJ (ou CPF do profissional autônomo), CRO do responsável
  técnico e dos dentistas.
- Moeda BRL, fuso `America/Sao_Paulo`, formatos brasileiros de data e número.
- Formas de pagamento: PIX, dinheiro, cartão de débito, cartão de crédito
  (com número de parcelas), boleto, transferência.
- Interface **somente pt-BR** (textos podem partir do `pt.json` do DentalPin).

**Sai do escopo:** IVA, Verifactu/AEAT, séries de faturação espanholas.

**Pós-MVP, com decisão própria:**
- **NFS-e:** emissão pelo padrão nacional ou pelo município da clínica,
  provavelmente via provedor de API de notas (a avaliar). Validar com contador.
- **Convênios odontológicos:** tabelas de preço por convênio, guias e padrão
  TISS/TUSS. Decidir se o produto atende clínicas que trabalham com convênio.
- **Prontuário (CFO) e LGPD:** prazo de guarda do prontuário, assinatura
  digital de registros clínicos e termos de consentimento — validar com
  jurídico antes das entregas de histórico clínico e odontograma.

### 7.2 SaaS

O SaaS torna o isolamento entre clínicas **obrigatório desde a Fase 0**, mas
não exige a complexidade do DentalPin:

| Tema | Decisão para o MVP |
|------|--------------------|
| Isolamento | `clinic_id` em toda tabela de negócio; `clinic_id` vem do token; toda consulta `sqlc` recebe `clinic_id` como parâmetro; **teste de isolamento para cada consulta nova** (dados de duas clínicas, acesso cruzado deve falhar) |
| Defesa extra | Row-Level Security do PostgreSQL avaliada no TDD da Fase 0 (custo baixo com `SET LOCAL`, mas adiciona uma camada a entender) |
| Cadastro | **Autoatendimento:** nova clínica se cadastra, cria o admin e recebe o catálogo padrão |
| Senhas | Recuperação de senha por e-mail e verificação de e-mail — **e-mail transacional entra no MVP** (envio direto via provedor SMTP, sem fila) |
| Usuário × clínica | Cada usuário pertence a uma clínica (multi-clínica fica para depois) |
| Cobrança da assinatura | Fora do MVP: clínicas iniciais em período de teste; cobrança recorrente (PIX/cartão via gateway) é a primeira entrega pós-MVP antes de cobrar |
| Operação | Banco gerenciado com backup e teste de restauração, monitoramento de erros e disponibilidade, logs sem dados pessoais |
| LGPD | Termos de uso, política de privacidade, contrato de operador de dados com a clínica, exportação e exclusão dos dados de uma clínica ao encerrar a conta |

### 7.3 Frontend novo, fiel ao design atual

- Nuxt + Nuxt UI + TypeScript em **um único app** (sem layers por módulo).
- Design system copiado do DentalPin: tokens, cores, tipografia,
  `app.config.ts` e regras de [design-system.md](../design-system.md).
- Telas e componentes copiados das telas equivalentes do DentalPin e
  adaptados: API nova, papéis fixos, campos do Brasil, sem slots de módulo.
- **Critério de pronto de cada tela:** comparação visual (captura Playwright)
  com a tela equivalente do DentalPin rodando com os dados de demonstração.

### 7.4 Validação com os dados de demonstração pt-BR

- Dados de `demo_data.py` (pt) e `catalog/seed.py` (preços BRL) do DentalPin
  portados para um comando de seed em Go (`cmd/cli seed demo`): clínica em
  São Paulo, equipe, ~15 pacientes, catálogo em BRL, consultas, orçamentos e
  pagamentos.
- O seed segue o escopo de cada entrega: no MVP, clínica, usuários, pacientes,
  catálogo, consultas, orçamentos e pagamentos. Odontograma, planos e faturas
  entram com as entregas correspondentes.
- Os 5 papéis da demo são mapeados para os 3 do MVP: admin → `admin`;
  dentista e higienista → `dentist`; assistente e recepcionista → `reception`.
- Dados completados com CPFs válidos gerados, CEPs e CRO dos dentistas.
- **Limitação:** dados sintéticos validam telas e regras, não o uso real
  (Premissa 5). Recomenda-se uma clínica real logo após o MVP.

---

## 8. Resumo do roadmap (detalhe em [roadmap.md](../roadmap.md))

| Etapa | Conteúdo | Duração (1 dev) |
|-------|----------|-----------------|
| Fase 0 — Esqueleto | Go + Nuxt, auth, papéis fixos, `clinic_id` + testes de isolamento, design system, CI, seed | 2–3 semanas |
| M1 — Clínica e pacientes | Cadastro SaaS da clínica, recuperação de senha, equipe, salas, pacientes (CPF/CEP) | 2–3 semanas |
| M2 — Agenda | Calendário, estados da consulta, paciente rápido, nota da visita, horário da clínica | 2–3 semanas |
| M3 — Catálogo e orçamentos | Catálogo BRL, orçamento, impressão | 2–3 semanas |
| M4 — Pagamentos | PIX/cartão/parcelas, saldo, estorno, extrato, recebido no mês | 1–2 semanas |
| Lançamento | Backup, monitoramento, revisão de segurança, documentos LGPD | 1–2 semanas |
| **Total até o MVP** | | **≈ 11–16 semanas** |

Pós-MVP: cobrança da assinatura, histórico clínico, odontograma, documentos,
lembretes por e-mail/WhatsApp, planos de tratamento, NFS-e, convênios,
relatórios e demais funcionalidades, em entregas de 1–3 semanas.

---

## 9. Plano de ação

| Ação | Dono | Prazo | Status |
|------|------|-------|--------|
| Criar o repositório `odontoluna` com `AGENTS.md` | Driver | 2026-09-24 | DONE |
| Resolver a licença do DentalPin (autorização/licença comercial ou substituição do código copiado) | Driver + jurídico | Antes do lançamento comercial | NOT STARTED |
| Escolher a licença do OdontoLuna | Driver | Antes do lançamento | NOT STARTED |
| Definir Driver, Approvers e prazo de decisão | Autor | _A definir_ | NOT STARTED |
| Validar com jurídico: LGPD (dados sensíveis de saúde) e regras de prontuário do CFO | Driver + jurídico | Antes do lançamento | NOT STARTED |
| Validar com contador: NFS-e e se o MVP pode operar sem ela | Driver | Antes do lançamento | NOT STARTED |
| Decidir se o produto atende clínicas com convênio | Driver | Antes do pós-MVP | NOT STARTED |
| TDD da Fase 0 (estrutura, isolamento, RLS sim/não, auth, seed) | Dev backend | Início da Fase 0 | NOT STARTED |
| ADR: "Produto novo em Go com MVP; complexidade por gatilhos" | Driver | Após aprovação | NOT STARTED |
| Conseguir uma clínica real para usar o sistema após o MVP | Driver | Durante M3–M4 | NOT STARTED |

---

## 10. Resultado (Outcome)

_A preencher após a decisão._

**Decisão:** _—_ · **Data:** _—_ · **Decidido por:** _—_

**Justificativa:** _—_

**Condições / ressalvas:** _—_

---

## Apêndice A — Cobertura funcionalidade → entrega

Todas as funcionalidades de
[features.md](../features.md),
com a entrega em que entram no novo produto. Números `P#` referem-se à
tabela pós-MVP do [roadmap.md](../roadmap.md).

| Área | Funcionalidade | Entrega | Adaptação Brasil / observação |
|------|----------------|---------|-------------------------------|
| Acesso, clínica e equipe | Configuração inicial da clínica | M1 | Vira cadastro SaaS de nova clínica |
| | Login e sessão de usuário | Fase 0 | + recuperação de senha (M1) |
| | Dados da clínica | M1 | CNPJ/CPF, CRO, endereço com CEP |
| | Gestão de usuários e profissionais | M1 | Papéis fixos; CRO por dentista |
| | Controle de permissões por papel | Fase 0 (papéis fixos) / P16 (permissões finas) | — |
| | Gabinetes | M1 | — |
| | Gestão de módulos | — | **Não se aplica**; opcionais viram flags da clínica |
| Pacientes | Cadastro de pacientes | M1 | CPF, CEP, +55 |
| | Busca e listagem | M1 | Busca por nome, CPF e telefone |
| | Arquivamento | M1 | — |
| | Criação rápida pela agenda | M2 | — |
| | Ficha do paciente | M1 (cresce a cada entrega) | — |
| | Linha do tempo do paciente | P8 | — |
| Histórico clínico | Histórico médico | P1 | Validar regras CFO/LGPD |
| | Alergias e medicamentos | P1 | — |
| | Contato de emergência e responsável legal | P1 | — |
| | Notas clínicas | M2 (nota da visita) / P14 (completas) | — |
| Diagnóstico | Odontograma | P2 | — |
| | Histórico do odontograma | P2 | — |
| | Registro de tratamentos realizados | P3 | — |
| | Periodontograma | P18 | — |
| Planos de tratamento | Criação, ciclo de vida, sessões, caixa de entrada, sincronização com orçamento | P9 | — |
| Orçamentos | Criação de orçamentos | M3 | Sem IVA; BRL |
| | Envio e aceite pelo paciente | P7 | — |
| | Aceite com assinatura na clínica | P7 | — |
| | Renegociação e versões | P7 | — |
| | Ciclo de vida do orçamento | M3 (simples) / P7 (completo) | — |
| | PDF do orçamento | M3 (impressão) / P7 (PDF) | — |
| Agenda | Calendário de consultas | M2 | — |
| | Fluxo da consulta | M2 | — |
| | Nota da visita | M2 | — |
| | Horário de funcionamento | M2 (simples) / P5 (exceções e feriados) | Feriados nacionais |
| | Horários dos profissionais | P5 | — |
| Retornos | Lista, tentativas, vínculo com consulta, sugestões | P10 | — |
| Catálogo | Catálogo de tratamentos | M3 | Preços em BRL do seed do DentalPin |
| | Categorias | M3 | — |
| | Tipos de IVA | — | **Removido** |
| Pagamentos | Registro de pagamentos | M4 | PIX, cartão com parcelas, boleto |
| | Realocação | P11 | — |
| | Reembolsos | M4 (estorno simples) | — |
| | Extrato do paciente | M4 | — |
| Faturamento | Emissão de faturas / PDF / notas de crédito / séries | P13 | **Substituído por NFS-e** |
| | Verifactu | — | **Removido** |
| | Exportação para contabilidade | P12 (com relatórios) | Formato a definir com contador |
| Documentos e imagens | Documentos do paciente | P4 | — |
| | Galeria, antes/depois | P15 | — |
| | Anexos em outros registros | P14 | — |
| Comunicação | Notificações por e-mail, modelos, preferências, histórico | P6 | Consentimento conforme LGPD |
| | WhatsApp | P17 | Canal prioritário no Brasil |
| Relatórios | Painel e relatórios | M4 (recebido no mês) / P12 | — |
| Assistente de IA | Copilot, pendências, supervisão | P19 | Mascaramento de dados pessoais (LGPD) |
| Migração de dados | Importação de outro sistema | P20 | Sistemas brasileiros a definir |
| **Novo** | Cobrança da assinatura SaaS | P0 | PIX/cartão via gateway |
| **Novo** | Convênios odontológicos | P22 (se aprovado) | TISS/TUSS |

## Recursos

- [Roadmap MVP em Go](../roadmap.md)
- [Roadmap de reescrita completa](./0001-anexo-roadmap-reescrita-completa.md)
- [Funcionalidades de negócio](../features.md)
- [Design system](../design-system.md) · [Redesenho calmo](https://github.com/martinezsalmeron/dentalpin/blob/main/docs/technical/ui-redesign-calm.md)
- [ADR 0004 — licença BSL 1.1](https://github.com/martinezsalmeron/dentalpin/blob/main/docs/adr/0004-bsl-license.md)
- [Multi-tenancy no DentalPin](https://github.com/martinezsalmeron/dentalpin/blob/main/docs/technical/multi-tenancy.md)

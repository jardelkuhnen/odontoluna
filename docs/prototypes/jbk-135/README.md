# JBK-135 · Menu agrupado e barra inferior (protótipo)

> **PROTÓTIPO DESCARTÁVEL. Não implementa a feature e não deve ser mesclado.**
> Não altera `layouts/default.vue`, rotas, API nem banco. É um HTML estático
> que usa os tokens reais (`web/app/assets/css/tokens.css`) para a decisão do
> refinamento. Depois da decisão, a implementação nasce de `develop` em outra
> branch e este PR é fechado.

## Como abrir

Sem build, sem servidor:

```bash
open docs/prototypes/jbk-135/index.html
```

Redimensione a janela: abaixo de 768 px aparecem a barra inferior e a gaveta;
de 768 px para cima, a barra lateral (de 768 a 1023 px ela nasce recolhida, como
no app). A faixa amarela do topo troca **papel**, **grupos** (abertos ou
recolhíveis) e **tema**. Parâmetros de URL úteis: `?role=reception`,
`?mode=collapsible`, `?theme=dark`, `?drawer=1`, `?rail=1`.

## Situação real hoje (o texto da issue está defasado)

- O menu já tem **11 itens**, não 9: Início, Agenda, Pacientes, Planos,
  Estoque, Orçamentos, Catálogo, Financeiro, Relatórios, Recebimentos e
  Configurações.
- **JBK-129 já está concluída** (Done, PRs #105 a #108). "Financeiro" existe,
  com as abas "A receber" e "A pagar" (esta só para admin). Não há mais
  "entrega do JBK-129" a coordenar.
- O que está aberto é o **PR #126** (JBK-133, busca global ⌘K, base `develop`),
  que cria `web/app/utils/navigation.ts` com `NAV_ITEMS` (lista plana) e
  `visibleTo()` e faz o menu lateral e a paleta lerem a mesma lista.

## Capturas

| Desktop 1440×900 | |
|---|---|
| Admin, Contas ativa | ![](capturas/desktop-admin-financeiro.png) |
| Recepção (sem Recebimentos/Relatórios/Configurações) | ![](capturas/desktop-reception.png) |
| Dentista (grupo Financeiro some) | ![](capturas/desktop-dentist.png) |
| Barra recolhida (tablet) | ![](capturas/desktop-admin-rail.png) |
| Variante recolhível (alternativa) | ![](capturas/desktop-admin-collapsible.png) |
| Tema escuro | ![](capturas/desktop-admin-dark.png) |

| Celular 390×844 | | |
|---|---|---|
| Admin, barra | ![](capturas/mobile-admin-barra.png) | Gaveta ![](capturas/mobile-admin-gaveta.png) |
| Item da gaveta ativo (Estoque): "Menu" acende | ![](capturas/mobile-admin-estoque-menu-ativo.png) | Recepção ![](capturas/mobile-reception-barra.png) |
| Dentista, barra (Planos no lugar de Contas) | ![](capturas/mobile-dentist-barra.png) | Dentista, gaveta ![](capturas/mobile-dentist-gaveta.png) |
| Gaveta, tema escuro | ![](capturas/mobile-admin-gaveta-escuro.png) | |

Verificação do protótipo (Playwright, Chromium): 13 capturas sem erro de
console nem rolagem horizontal; barra com 4 itens + "Menu" nos 3 papéis; grupo
Financeiro ausente para o dentista; gaveta abre, fecha ao navegar e acende
"Menu" quando a tela ativa não está na barra; grupo recolhe no modo recolhível.

## Recomendações (um ponto de cada vez)

### 1. Grupos e "Recebimentos"

Início fica solto no topo. Três grupos:

| Grupo | Itens (papéis) |
|---|---|
| **Atendimento** | Agenda, Pacientes, Planos, **Orçamentos** (todos) |
| **Financeiro** | **Contas** (admin, recepção), Recebimentos (admin), Relatórios (admin) |
| **Clínica** | Catálogo, Estoque (todos), Configurações (admin) |

Desvios do rascunho da issue, e por quê:

- **Orçamentos vai para Atendimento**, não para Financeiro. É o dentista quem
  monta o orçamento a partir do plano; a recepção só lê. Com Orçamentos no
  Financeiro, o dentista (que não acessa finanças) veria um grupo
  "Financeiro" com um único item de orçamento.
- **O item "Financeiro" vira "Contas"** (continua em `/finance`, com as abas "A
  receber" e "A pagar"). Grupo e item com o mesmo nome ficam redundantes e
  "Financeiro" não cabe como rótulo curto na barra inferior. A página
  mantém o título "Financeiro". Custo: textos da busca (#126) e
  `docs/qa/features/financeiro.feature` mudam junto. Se preferirem não
  renomear, o grupo pode se chamar "Dinheiro" ou "Cobrança".
- **Relatórios** (`/reports`, só admin) fica em Financeiro: a maior parte são
  gráficos de receita. Se entrarem mais relatórios não financeiros, vira
  grupo próprio.
- **Recebimentos não vira aba do Financeiro agora.** (a) O papel é outro:
  Contas é admin + recepção, Recebimentos é só admin; a recepção ficaria com
  uma aba só (sem sentido de abas). (b) Os dados são outros: Contas é por
  vencimento, Recebimentos é por data de pagamento (JBK-118). (c) A JBK-129
  (decisão 7, confirmada em 15/11) manteve "Recebimentos continua no menu como
  está". Reavaliar só se Financeiro ganhar uma aba de relatórios para o admin.
- "Contas a pagar" não é item de menu: é a aba "A pagar" dentro de Contas.

### 2. Barra inferior (4 itens + "Menu")

Quatro destinos + o botão "Menu" = 5 posições (limite recomendado para barra
inferior; alvos de ~78 px de largura por 64 px de altura).

**Uma única lista de prioridade, filtrada pelo papel, pega os 4 primeiros que
o papel pode abrir:** `Agenda, Pacientes, Orçamentos, Contas, Planos`.

| Papel | Barra |
|---|---|
| Admin | Agenda · Pacientes · Orçamentos · Contas |
| Recepção | Agenda · Pacientes · Orçamentos · Contas |
| Dentista | Agenda · Pacientes · Orçamentos · Planos |

Muda por papel só porque o dentista não vê Contas; sem configuração por papel,
sem tabela de preferências. **Esta é uma hipótese de uso, não medida:** o app
não tem analítica. Início fica fora da barra (acessível pelo logo e no topo da
gaveta). O cabeçalho do celular troca o botão hambúrguer pelo logo, porque o
"Menu" da barra assume esse papel.

Gaveta: **folha que sobe de baixo** (alcance do polegar), no lugar do
`USlideover` lateral. Mostra o **mapa completo e agrupado**, igual ao desktop,
com os 4 itens da barra marcados "na barra". A repetição é proposital: a
pessoa aprende um único mapa. Quando a tela ativa só existe na gaveta
(ex.: Estoque), o botão "Menu" acende com ponto, para não parecer que nada está
selecionado.

### 3. Grupos: sempre abertos

**Recomendado: sempre abertos.** No máximo 11 itens em 3 grupos cabem numa
tela de 900 px sem rolagem (ver captura). Recolher esconderia o destino
atrás de um toque extra e criaria estado persistido (qual grupo está fechado)
para resolver um problema que não existe. A barra recolhida (64 px) mostra
só ícones, com um filete entre grupos no lugar do rótulo. O modo recolhível
está no protótipo (faixa amarela) só para comparação. Se algum dia o menu
passar de ~15 itens, reabrir a decisão.

### 4. Item e grupo ativos, com calma

- **Item ativo:** o que já existe hoje, pílula `--color-primary-soft` com texto
  `--color-primary-soft-text`. Nenhuma cor nova, sem barra lateral, sem
  negrito.
- **Grupo ativo:** só o rótulo do grupo passa de `--color-text-muted` para
  `--color-text`. Sem fundo, sem ícone, sem borda.
- **Barra inferior:** ícone dentro de uma pílula `--color-primary-soft`, rótulo
  em `--color-primary-soft-text` e peso 600; inativos em `--color-text-muted`.
- Rótulos de grupo em **muted, não subtle**: `--color-text-subtle` sobre
  `--color-surface-muted` não passa de 3:1 (falha o AA para texto de 12 px).
- Regra de item ativo: a mesma do layout atual (rota exata ou subrota, salvo
  se outro item mais específico casar), o que mantém `/settings/procedures`
  (Catálogo) e `/reports/received` (Recebimentos) sem acender
  Configurações/Relatórios.
- Transições ≤150 ms e `prefers-reduced-motion` respeitado.

### 5. Coordenação com JBK-129 e PR #126

- **JBK-129:** já concluída. Nada a esperar; só o rótulo "Financeiro" → "Contas"
  (ponto 1) mexe no que ela entregou.
- **PR #126:** é o ponto de atenção. Ele move a lista de itens para
  `web/app/utils/navigation.ts`. **Não implementar a JBK-135 antes de ele
  mesclar**, para não refazer o menu duas vezes nem criar conflito em
  `layouts/default.vue` e `navigation.ts`.
- **Depois do #126**, a JBK-135 troca a fonte única por grupos e mantém o
  contrato da paleta intacto:

  ```ts
  export interface NavGroup { id: string, label: string, items: NavItem[] }
  export const NAV_GROUPS: NavGroup[] = [/* Atendimento, Financeiro, Clínica */]
  export const NAV_ITEMS: NavItem[] = [HOME, ...NAV_GROUPS.flatMap(g => g.items)]
  ```

  Assim a busca ⌘K continua lendo `NAV_ITEMS` e `visibleTo()` sem mudança. O
  que entra de novo: `groupsFor(role)` e `barFor(role)` como funções puras
  (testáveis com teste de unidade e mutação, §11), o componente da barra
  inferior e a gaveta em folha. O protótipo (`index.html`, funções `groupsFor`
  e `barFor`) já tem a lógica de referência.
- Alternativa se o #126 demorar: fazer a JBK-135 por cima da branch do #126.
  Evitar as duas coisas ao mesmo tempo em `default.vue`.

### 6. Filtro por papel

O filtro continua sendo `item.roles` + `useAuth().hasRole()` (o backend garante
o acesso). **Primeiro filtra os itens, depois descarta o grupo vazio**:
`groups.map(g => ({...g, items: visible(g.items)})).filter(g => g.items.length)`.
Resultado no protótipo: dentista vê Atendimento e Clínica (sem Financeiro);
recepção vê os três grupos, com Financeiro de um item só (Contas); admin vê
tudo. O mesmo filtro alimenta a barra inferior e a gaveta, então nenhuma
superfície mostra item que o papel não abre.

## Para a implementação (fora deste PR)

- Sem tocar em rota nem backend: é só `web/app/utils/navigation.ts`,
  `web/app/layouts/default.vue` e um componente de barra inferior.
- O `main` precisa de espaço para a barra: `padding-bottom` de 64 px +
  `env(safe-area-inset-bottom)`. O `LowStockAlert` é `fixed top-16 right`,
  então não colide com a barra.
- Gaveta: `USlideover side="bottom"` serve; checar foco preso, Esc e
  `aria-modal`.
- Verificar no navegador (§10) nos 3 papéis, 1440×900 e 390×844, e atualizar
  `docs/qa/features` das telas que mudam de rótulo.

## Limites deste protótipo

- Dados e telas são de exemplo; só a navegação é real.
- A ordem da barra por papel é hipótese; vale revisar com uso real.
- Fonte Inter não é carregada (usa a fonte do sistema), então as larguras de
  texto podem variar um pouco do app.

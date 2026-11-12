# Plano de tarefas — Vista 3D do odontograma

Terceira vista do odontograma do paciente, ao lado de Arcada e Compacta:
crânio e arcadas em 3D com as mesmas marcações, e a estrutura de cada dente
em corte. Este arquivo quebra a entrega em tarefas para agentes; cada tarefa
vira uma issue no Linear.

- **Regras de execução:** [`AGENTS.md`](../../AGENTS.md) §13 (pronto quando)
  e §14 (trabalho com agentes), como no [plano do MVP](mvp-tasks.md). Toda
  tarefa herda o critério de pronto geral; abaixo estão só os específicos.
- **Mock** = protótipo da vista, "Odontograma 3D OdontoLuna"
  (<https://claude.ai/artifact/6QnueUbsqHa9kkFsZ9QKug>, privado do autor). É
  a fonte de cópia, como o DentalPin é no plano do MVP. O código-fonte
  está em [`odontograma-3d-mock/`](odontograma-3d-mock/README.md) (O3D-02).
- **Tamanho:** P ≤ 1 dia · M 1–3 dias · G 3–5 dias (tempo de agente + revisão).
- **Bloqueada por:** a tarefa só começa depois que essas estiverem mescladas
  na `main`.
- **Sem mudança de API, banco ou seed.** A vista lê as mesmas
  `OdontogramMark` de `GET /patients/{id}/odontogram`, e a edição continua no
  `ToothPanel`.

## Escopo

**Entra nesta entrega**

- Opção `3D` no cartão do odontograma (`PatientOdontogram`), para a dentição
  permanente.
- Crânio, maxila e mandíbula articulada. Osso sólido, em raio-X (raízes
  visíveis dentro do osso) ou oculto. Abertura da boca. Vistas prontas:
  perspectiva, frente, direita, esquerda, oclusal superior, oclusal inferior
  e crânio inteiro.
- Todas as marcações de hoje desenhadas em 3D (tabela em
  [Contratos](#contratos)).
- Seleção de dente e de face por toque, mouse e teclado, ligada ao
  `ToothPanel` que já existe.
- Estrutura do dente em corte: esmalte, dentina, polpa e canais, cemento,
  ligamento periodontal, osso alveolar e gengiva.
- Apresentação ao paciente com a vista 3D.
- Modos claro e escuro pelos tokens, e aviso quando o WebGL não abre.

**Fica fora** (cada item é uma entrega própria)

- Dentição decídua e mista em 3D.
- Modelos anatômicos reais no lugar da geometria gerada por código.
- Histórico do odontograma em 3D e periodontograma.
- Tipos novos de marcação (ex.: tratamento de canal): pedem mudança de API.

## Decisões

Aceitas em 2026-11-10 com a opção **A** em D1 a D4, registradas no
[ADR 0011](../adr/0011-odontograma-3d.md) (`AGENTS.md` §14). Abaixo ficam as
alternativas, para o caso de revisão.

### D1 · Motor de desenho

- **A (recomendada): WebGL direto, portado do mock.** Sem dependência nova.
  O motor do mock tem cerca de 570 linhas, shaders incluídos; o que é regra
  fica em funções puras. O custo é manter shaders, seleção por cor e tampas
  de corte.
- **B: three.js, com ou sem TresJS.** Carregador de GLB, raycaster e
  controles prontos. É dependência nova, o bundle da vista cresce, e os
  shaders das zonas de face continuam sendo nossos.
- **Se for B:** O3D-06, O3D-07 e O3D-09 são reescritas sobre a biblioteca.
  Faz mais sentido se D2 for B já nesta entrega.

### D2 · Anatomia

- **A (recomendada nesta entrega): geometria gerada por código.** Dentes
  paramétricos e osso por campo de distância. Sem arquivos e sem licença de
  terceiros: o mock foi escrito para este projeto. É aproximada: serve de
  ilustração, não de exame.
- **B: modelos reais (GLB).** Mais fiéis. Pedem fonte com licença
  compatível, armazenamento, carregador e o mapa de cada malha para o dente
  FDI e as faces.
- **Se for B:** O3D-04 e O3D-05 viram importação de modelos, e D1 tende a B.

### D3 · Onde mora o código e como é testado

- Regras em funções puras em `web/app/utils/odontogram3d/`, com teste de
  unidade e de mutação.
- Código que fala com a GPU em `web/app/utils/odontogram3d/gl/`, **fora da
  mutação** e coberto por E2E. É exceção à §11 do `AGENTS.md`: não há GPU
  nos testes de unidade.
- **Sem a exceção:** o código de GPU precisa de um WebGL falso nos testes
  de unidade, que testa as chamadas e não a imagem.

### D4 · Dentição na vista 3D

- Só permanentes. Com decíduos ou misto, a vista mostra um aviso com atalho
  para os permanentes.
- **Se entrar agora:** decíduos pedem medidas e curvas próprias na O3D-04, e
  a dentição mista pede decidir como desenhar as duas juntas.

## O que o mock mostra e o que não mostra

- Roda em Chromium sem interface, com WebGL por software, em 390×844 e
  1280×900, nos modos claro e escuro: carga sem erros, seleção por toque e
  por teclado, vistas, corte e apresentação. **Não foi testado em aparelho
  real.**
- Medidas em Node, na máquina de teste (não é um celular):

  | Parte | Vértices | Triângulos | Geração |
  |-------|---------:|-----------:|--------:|
  | Dentes (16 tipos) | 9.582 | 18.976 | ~70 ms |
  | Crânio (grade de 2,0 mm) | 38.204 | 76.432 | 0,6 a 2,5 s |
  | Mandíbula (grade de 1,6 mm) | 10.612 | 21.224 | 0,35 a 2,2 s |
  | Estrutura de um molar (7 camadas) | 25.224 | — | ~65 ms |

  O tempo do osso variou bastante entre execuções na mesma máquina; é o
  ponto a medir primeiro (O3D-10). O JavaScript do mock tem 120 KB sem
  minificar (38 KB em gzip).
- Limites conhecidos, para não repetir no app:
  - A anatomia é aproximada, o crânio mais que os dentes.
  - Crânio e mandíbula saem com uma aresta não-variedade de cada lado, onde
    duas superfícies se encostam na mesma célula da grade. Não afeta o
    desenho, e o osso não entra no corte.
  - No corte, arestas internas no mesmo plano deixam linhas de 1 px em
    alguns ângulos.
  - O número do dente some por heurística (dente de costas para a câmera),
    sem teste de oclusão.
  - O painel do dente do mock é só leitura. No app a edição já existe no
    `ToothPanel`.

## Arquitetura

```
web/app/
  utils/
    odontogram.ts                 # ganha a vista '3d' (O3D-08)
    odontogram3d/                 # funções puras: unidade + mutação
      math.ts                     # vetores e matrizes 4×4
      mesh.ts                     # malhas indexadas, normais, orientação
      teeth.ts                    # 16 tipos de dente, implante, bráquete, banda
      layout.ts                   # curva das arcadas, os 32 dentes, abertura
      faces.ts                    # ponto da coroa → face
      sdf.ts                      # campos de distância e surface nets
      bone.ts                     # crânio e mandíbula
      scene.ts                    # marcações + seleção → lista de desenho
      camera.ts                   # câmera orbital, vistas prontas, enquadramento
      anatomy.ts                  # camadas do dente e plano de corte (O3D-09)
      gl/                         # único código que fala com a GPU
        shaders.ts
        renderer.ts
  components/odontogram/
    Odontogram3D.client.vue       # palco, rótulos e controles; só no cliente
    ToothLayersLegend.vue         # legenda das camadas (O3D-09)
  pages/
    _odontogram3d.vue             # bancada de desenvolvimento, como _design.vue
web/tests/
  unit/utils/odontogram3d/*.test.ts
  nuxt/components/Odontogram3D.test.ts
  e2e/odontogram3d.spec.ts
```

- **Regra fica em função pura.** Tudo que decide algo (qual face, qual cor,
  o que desenhar, para onde a câmera vai) mora em `utils/odontogram3d/` e é
  testado em Node. `gl/` só executa a lista de desenho.
- **Uma regra, um lugar.** A divisão das faces existe em TypeScript
  (`faces.ts`) e em GLSL (`shaders.ts`, no desenho e na seleção). Os
  limiares saem das mesmas constantes, e um E2E compara as duas (O3D-07).
- **Só no cliente e sob demanda.** `Odontogram3D.client.vue` é carregado com
  `<LazyOdontogram3D>` quando a vista é escolhida. O SSR da ficha não muda:
  a vista padrão continua sendo a Arcada.
- **Sem auto-import novo.** Os módulos de `utils/odontogram3d/` são
  importados pelo caminho (`~/utils/odontogram3d/teeth`). A pasta não tem
  `index.ts`, para não despejar dezenas de nomes no auto-import do Nuxt.
- **Cores só por token.** O palco lê os tokens com `getComputedStyle` e relê
  quando o modo de cor muda.

## Contratos

### Componente

```ts
// components/odontogram/Odontogram3D.client.vue
defineProps<{
  marks: OdontogramMark[]
  selectedTooth?: number | null
  selectedSurface?: OdontogramSurface | null
  /** Apresentação ao paciente: gira e aproxima, mas não seleciona. */
  readonly?: boolean
}>()

defineEmits<{
  /** `surface` é null quando o toque cai na raiz. */
  select: [tooth: number, surface: OdontogramSurface | null]
  /** Toque fora de qualquer dente. */
  clear: []
}>()
```

É o formato de `OdontogramArch`, sem `dentition` (D4). `PatientOdontogram`
já aceita face nula em `select(tooth, surface = null)`.

### Marcação → desenho

| Marcação | Na vista 3D |
|----------|-------------|
| `cavity`, `restoration`, `sealant` (por face) | Zona da face na cor da situação: listras, sólido e pontos, como na Arcada |
| `crown` | Coroa tingida na cor da situação, com anel na margem e glifo |
| `absent` | Dente translúcido com o glifo |
| `implant` | Parafuso e pilar na cor da situação no lugar da raiz; coroa translúcida enquanto é planejado; glifo |
| `extraction_indicated` | Dente tingido na cor da situação, com glifo |
| `bracket` | Bloco na face vestibular, na cor da situação |
| `band` | Anel em volta da coroa, na cor da situação |

Situação: `existing` usa `--color-info-accent` e `planned` usa
`--color-danger-accent`, como em `statusColor()`. Os glifos são os de
`OdontogramGlyph`, por cima do dente, e somem quando o dente está encoberto.

### Faces

`faceAt(normal, point, crown)` devolve a `OdontogramSurface` de um ponto da
coroa, no referencial local do dente (+X distal, +Y oclusal, +Z vestibular):

- **Paredes:** pela direção da superfície. Vestibular ou lingual quando a
  normal aponta mais em Z do que em X; mesial (−X) ou distal (+X) no resto.
- **Mesa oclusal de pré-molares e molares:** as cinco zonas do diagrama 2D
  (quadrado central e quatro trapézios). Assim uma marcação mesial ou distal
  continua visível de cima, mesmo com o dente vizinho encostado.
- **Incisivos e caninos:** `occlusal` (rótulo "Incisal") é a borda: os 16%
  finais da altura da coroa.

Os quadrantes 2 e 4 são o espelho dos quadrantes 1 e 3. A matriz do dente
espelha, então "distal = +X" vale para os 32 dentes.

## Mapeamento para o Linear

| Linear | Origem neste arquivo |
|--------|----------------------|
| Projeto | A definir (entrega pós-MVP do odontograma) |
| Issue | Cada `O3D-NN` (título = `O3D-NN · Título`) |
| Descrição | Bloco da tarefa (copiar, adaptar, arquivos, contrato, pronto quando) |
| Labels | tipo (`frontend`, `docs`), tamanho (`P`, `M`, `G`) |
| Relações | "Bloqueada por" → *blocked by* |

## Recursos compartilhados

Arquivos de todos, ou que mais de uma tarefa toca. Só mudam na tarefa que
os lista.

| Recurso | Tarefa | Regra |
|---------|--------|-------|
| `web/app/assets/css/tokens.css` | O3D-07, O3D-09 | Só acrescenta tokens, em `:root` e em `.dark`; não altera os existentes |
| `web/stryker.config.mjs` | O3D-07 | Uma linha em `mutate`: `'!app/utils/odontogram3d/gl/**'` (D3) |
| `web/playwright.config.ts` | O3D-07 | Só se o Chromium do Playwright não abrir WebGL: `--enable-unsafe-swiftshader` em `launchOptions.args` |
| `web/app/utils/odontogram.ts` | O3D-08 | Acrescenta `'3d'` e `viewSupportsDentition`; nada mais muda |
| `PatientOdontogram.vue`, `OdontogramPresentation.vue` | O3D-08 | Terceiro ramo da vista; Arcada e Compacta ficam como estão |
| `Odontogram3D.client.vue` | O3D-07, O3D-09 | A O3D-09 acrescenta o modo de estrutura e não mexe no modo de arcada |
| `web/app/components/ui/*` | — | Nenhuma tarefa altera. O `SegmentedControl` não desabilita opção: o aviso de dentição usa `EmptyState` |
| `docs/design-system.md` | O3D-11 | Só a §7.2 |

---

## Visão geral

| ID | Título | Tipo | Tam. | Bloqueada por |
|----|--------|------|------|---------------|
| O3D-01 | ADR da vista 3D | docs | P | — (humano decide) |
| O3D-02 | Código do mock no repositório | docs | P | — |
| O3D-03 | Base: vetores, matrizes e malhas | frontend | P | O3D-01, O3D-02 |
| O3D-04 | Dentes, arcada e faces | frontend | M | O3D-03 |
| O3D-05 | Osso: crânio e mandíbula | frontend | M | O3D-04 |
| O3D-06 | Cena e câmera | frontend | M | O3D-04 |
| O3D-07 | Renderizador e componente `Odontogram3D` | frontend | G | O3D-05, O3D-06 |
| O3D-08 | Integração na ficha e na apresentação | frontend | M | O3D-07 |
| O3D-09 | Estrutura do dente em corte | frontend | G | O3D-07 |
| O3D-10 | Medição em aparelhos reais | frontend | M | O3D-08, O3D-09 |
| O3D-11 | Documentação | docs | P | O3D-08 |

Em sequência são de 15 a 29 dias. Com as paralelas, o caminho mais longo
(01 → 03 → 04 → 05 → 07 → 09 → 10) fica entre 11 e 21 dias.

### Paralelismo possível

```
O3D-01 ─┬─ O3D-03 ── O3D-04 ─┬─ O3D-05 ─┬─ O3D-07 ─┬─ O3D-08 ─┬─ O3D-10
O3D-02 ─┘                    └─ O3D-06 ─┘          │          └─ O3D-11
                                                   └─ O3D-09 ─── O3D-10
```

A vista só aparece para o usuário na O3D-08. Até lá o código entra na
`main` sem ser usado por nenhuma tela.

---

## Tarefas

### O3D-01 · ADR da vista 3D
- **Tipo:** docs · **Tamanho:** P · **Bloqueada por:** — · **Responsável:**
  humano decide, agente redige · **Situação:** feita (ADR 0011, JBK-112)
- **Escopo:** registrar D1 a D4 com contexto, decisão, alternativas e
  consequências, no formato dos ADRs existentes.
- **Arquivos:** `docs/adr/NNNN-odontograma-3d.md` (próximo número livre na
  `main`; hoje 0011) e a linha dele em `docs/adr/README.md`.
- **Pronto quando:** ADR aceito. Se D1 ou D2 saírem diferentes do
  recomendado, este plano é revisto antes de a O3D-03 começar.

### O3D-02 · Código do mock no repositório
- **Tipo:** docs · **Tamanho:** P · **Bloqueada por:** — · **Situação:**
  concluída junto com este plano
- **Escopo:** trazer o código-fonte do mock para servir de fonte de cópia.
  É referência, não código de produção: fica fora de `web/`, do lint e da CI.
- **Arquivos:** `docs/plan/odontograma-3d-mock/` com `src/page.html`,
  `src/styles.css`, `src/js/*.js` (oito arquivos), `build.js` e um
  `README.md` curto.
- **Pronto quando:** `node build.js` gera um `dist/index.html` que abre no
  navegador sem servidor, e o README diz o que é cada arquivo.

### O3D-03 · Base: vetores, matrizes e malhas
- **Tipo:** frontend · **Tamanho:** P · **Bloqueada por:** O3D-01, O3D-02
- **Copiar do mock:** `js/00-math.js`; de `js/20-teeth.js`, `MeshBuilder`,
  `finishMesh`, `computeNormals`, `mapMesh` e `mergeMeshes`.
- **Adaptar:** TypeScript strict, com os tipos `Vec3`, `Mat4` e `Mesh`. O
  mock já segue o estilo do ESLint do projeto (sem ponto e vírgula, aspas
  simples).
- **Arquivos:** `web/app/utils/odontogram3d/{math,mesh}.ts`,
  `web/tests/unit/utils/odontogram3d/{math,mesh}.test.ts`.
- **Pronto quando:** inversa × matriz dá a identidade; a matriz de normais
  está certa para uma matriz espelhada; `finishMesh` vira para fora um cubo
  dado ao contrário (volume assinado positivo); um auxiliar de teste
  `isClosed(mesh)` (cada aresta em exatamente dois triângulos) passa nos
  sólidos de exemplo. É a primeira tarefa a medir o tempo do teste de
  mutação (ver [Testes e verificação](#testes-e-verificação)).

### O3D-04 · Dentes, arcada e faces
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** O3D-03
- **Copiar do mock:** o resto de `js/20-teeth.js` (medidas dos 16 tipos,
  coroas, raízes, implante, bráquete, banda, curvas das arcadas,
  `layoutTeeth`, `jawMatrix`, `crownParams`); de `js/40-engine.js`, `faceAt`.
- **Adaptar:** `js/10-data.js` não é copiado: é o porte de
  `utils/odontogram.ts` para o mock. Aqui valem os utilitários do app.
- **Arquivos:** `web/app/utils/odontogram3d/{teeth,layout,faces}.ts` e os
  testes de cada um.
- **Contrato:** `layoutTeeth()` devolve os 32 dentes permanentes com número
  FDI, medidas e a matriz dente → arcada; `jawMatrix(graus)` gira a
  mandíbula no eixo dos côndilos; `faceAt` como em [Faces](#faces).
- **Pronto quando:**
  - Os 16 tipos geram coroa e raízes como malhas fechadas, com teste de
    caracterização por tipo (vértices, triângulos, caixa envolvente, volume).
  - São 32 dentes; os dos quadrantes 2 e 4 têm matriz espelhada; cada
    dente esquerdo é o espelho do direito; vizinhos ficam a meia soma das
    larguras, com tolerância.
  - Tabela-verdade de `faceAt`: paredes pela normal, as cinco zonas na mesa
    oclusal e a borda incisal dos anteriores.
  - `jawMatrix(0)` é a identidade, e abrir a boca baixa a borda dos
    incisivos inferiores.

### O3D-05 · Osso: crânio e mandíbula
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** O3D-04
- **Copiar do mock:** `js/30-skull.js` (primitivas, `surfaceNets`, alvéolos
  a partir das raízes, crânio e mandíbula).
- **Arquivos:** `web/app/utils/odontogram3d/{sdf,bone}.ts` e testes.
- **Pronto quando:**
  - Cada primitiva tem casos de tabela: ponto dentro, na superfície e fora.
  - `surfaceNets` numa esfera de 20 mm com grade de 2 mm: malha fechada,
    simétrica em X e com volume a até 3% do analítico (o mock dá 98,9%).
  - Crânio e mandíbula: simétricos, sem aresta de borda (as arestas
    não-variedade do mock são toleradas) e com contagem de vértices dentro
    de uma faixa.
  - Os 48 ápices de raiz ficam dentro do osso, como no mock.
  - O tempo de geração em Node vai na descrição do PR.

### O3D-06 · Cena e câmera
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** O3D-04
- **Copiar do mock:** de `js/50-scene.js`, `PRESETS`, `toothMaterial`,
  `refreshInfo`, a ordem de desenho de `renderArch`, `labelRank` e a
  navegação por setas de `onKey`; de `js/40-engine.js`, `OrbitCamera`.
- **Adaptar:** no mock a decisão e o desenho estão misturados. Aqui a
  decisão vira dado: `buildArchFrame` devolve o que desenhar e em que passe,
  sem tocar em WebGL.
- **Arquivos:** `web/app/utils/odontogram3d/{scene,camera}.ts` e testes.
- **Contrato:**
  ```ts
  type BoneMode = 'solid' | 'xray' | 'none'

  buildArchFrame(input: {
    marks: OdontogramMark[]
    selectedTooth: number | null
    selectedSurface: OdontogramSurface | null
    hoverTooth: number | null
    bone: BoneMode
    jawDegrees: number               // 0 a 26
    only: 'upper' | 'lower' | null   // vistas oclusais
    palette: Palette                 // cores lidas dos tokens
  }): ArchFrame                      // passes opaco e translúcido, osso, rótulos e glifos

  nextTooth(current: number | null, key: ArrowKey): number
  ```
- **Pronto quando:** um caso por tipo de marcação e situação (9 × 2)
  conferindo malha, material e passe; dente ausente no passe translúcido;
  implante planejado com coroa translúcida; dente e face selecionados; as
  vistas oclusais escondem a outra arcada; `nextTooth` cobre as pontas das
  fileiras e a troca de arcada; o enquadramento cabe em tela alta (390×844)
  e larga (1440×900).

### O3D-07 · Renderizador e componente `Odontogram3D`
- **Tipo:** frontend · **Tamanho:** G · **Bloqueada por:** O3D-05, O3D-06
- **Copiar do mock:** `js/40-engine.js` (shaders, `Renderer`, seleção por
  cor); de `js/50-scene.js`, os eventos de toque, mouse e teclado e os
  rótulos; de `page.html`, `styles.css` e `js/70-ui.js`, o palco e os
  controles.
- **Adaptar:**
  - Controles com `SegmentedControl`, `UButton`, `USlider` e `USwitch`;
    glifos com `OdontogramGlyph`; aviso com `EmptyState`.
  - Tokens novos em `tokens.css`: `--color-odo-root` e `--color-odo-bone`,
    com os valores claro e escuro do mock.
  - Os números FDI viram botões (`data-testid="tooth-label-36"`): alvo fácil
    no celular e âncora estável para os testes.
  - O osso é gerado depois da primeira imagem, em fatias, como no mock.
  - Bancada `pages/_odontogram3d.vue`, só em desenvolvimento e pública como
    `_design.vue`: a vista com marcações de todos os tipos, o último
    `select` emitido e âncoras de teste sobre cada dente (o componente
    expõe `screenOf(tooth)`).
- **Arquivos:** `web/app/utils/odontogram3d/gl/{shaders,renderer}.ts`,
  `web/app/components/odontogram/Odontogram3D.client.vue`,
  `web/app/pages/_odontogram3d.vue`, `web/app/assets/css/tokens.css`,
  `web/stryker.config.mjs`, `web/tests/nuxt/components/Odontogram3D.test.ts`,
  `web/tests/e2e/odontogram3d.spec.ts` (e `web/playwright.config.ts`, se
  preciso).
- **Contrato:** o de [Componente](#componente).
- **Pronto quando:**
  - Sem WebGL (é o caso do `happy-dom`), o componente mostra o aviso e não
    quebra: teste de componente.
  - E2E na bancada: o palco pinta (o pixel do centro difere do fundo);
    clicar na âncora de um dente de cada tipo emite `select` com o dente
    certo, face vestibular na vista de frente e oclusal na vista oclusal,
    igual ao que `faceAt` prevê; setas e Enter funcionam; trocar osso,
    abertura e vista não gera erro no console.
  - O chunk da vista não entra no carregamento inicial da ficha e fica em
    até 50 KB em gzip.
  - Capturas da bancada em 1440×900 e 390×844, claro e escuro, comparadas
    com o mock.

### O3D-08 · Integração na ficha e na apresentação
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** O3D-07
- **Escopo:**
  - `OdontogramView` ganha `'3d'` e `VIEW_LABELS['3d'] = '3D'`. Como
    `VIEW_OPTIONS` sai das chaves de `VIEW_LABELS`, a opção aparece sozinha
    no `SegmentedControl`.
  - `viewSupportsDentition(view, dentition)`: a vista 3D só aceita
    `permanent` (D4).
  - `PatientOdontogram.vue`: terceiro ramo com `<LazyOdontogram3D>`,
    `@select="select"` e `@clear="selected = null"`. Com dentição decídua ou
    mista, `EmptyState` ("A vista 3D mostra só os dentes permanentes") com a
    ação "Ver permanentes". A dica sob o mapa ganha o texto da vista 3D e
    diz que o modelo é ilustrativo.
  - `OdontogramPresentation.vue`: prop `view` (padrão `'arch'`). Com `'3d'`
    mostra `Odontogram3D` em `readonly`.
- **Arquivos:** `web/app/utils/odontogram.ts`,
  `web/app/components/odontogram/{PatientOdontogram,OdontogramPresentation}.vue`,
  `web/tests/unit/utils/odontogram.test.ts`,
  `web/tests/nuxt/components/PatientOdontogram.test.ts`,
  `web/tests/e2e/odontogram3d.spec.ts`.
- **Pronto quando:**
  - Escolher um dente na vista 3D abre o `ToothPanel` desse dente com a
    face em foco.
  - Marcar uma face pelo painel muda a cor da face no 3D sem recarregar.
  - A recepção vê e não edita.
  - A apresentação abre na vista que estava ativa.
  - Arcada e Compacta ficam sem mudança: os testes atuais continuam verdes.
  - E2E na ficha com a API simulada no navegador, como em `auth.spec.ts`.
  - Verificação com a `playwright-skill` na ficha do paciente do aparelho
    fixo do seed (`demoOdontogram`), em 1440×900 e 390×844.

### O3D-09 · Estrutura do dente em corte
- **Tipo:** frontend · **Tamanho:** G · **Bloqueada por:** O3D-07
- **Copiar do mock:** `js/60-anatomy.js`; de `js/50-scene.js`,
  `enterStructure`, `renderStructure` e `setCut`; de `js/40-engine.js`,
  `drawCap`; de `js/70-ui.js`, os controles do corte e a lista de camadas.
- **Adaptar:** oito tokens `--color-anat-*` em `tokens.css`, com os valores
  claro e escuro do mock. A entrada fica no palco 3D (botão "Ver estrutura
  do dente" quando há dente selecionado), para o `ToothPanel` não mudar.
  Dente ausente ou com implante não abre a estrutura.
- **Arquivos:** `web/app/utils/odontogram3d/anatomy.ts`,
  `web/app/components/odontogram/{Odontogram3D.client,ToothLayersLegend}.vue`,
  `web/app/assets/css/tokens.css` e os testes de unidade, de componente e
  E2E.
- **Contrato:** `buildAnatomy(spec)` devolve as sete camadas como malhas
  fechadas; `defaultCut(tooth)` devolve o plano que melhor mostra o dente:
  mésio-distal nos molares (passando pelas raízes vestibulares nos
  superiores) e vestíbulo-lingual nos demais.
- **Pronto quando:**
  - Nos 16 tipos, toda camada é malha fechada (o corte por stencil depende
    disso) e a caixa envolvente de cada camada interna fica dentro da
    externa: polpa na dentina, dentina no esmalte mais cemento. O mock
    passa nos dois.
  - Tabela de `defaultCut`.
  - E2E na bancada: abrir a estrutura, mover a profundidade e destacar uma
    camada, sem erro no console.
  - Sem stencil, o corte usa o desenho de reserva do mock.
  - Capturas em 1440×900 e 390×844, claro e escuro.

### O3D-10 · Medição em aparelhos reais
- **Tipo:** frontend · **Tamanho:** M · **Bloqueada por:** O3D-08, O3D-09 ·
  **Responsável:** humano mede (precisa dos aparelhos), agente ajusta
- **Escopo:** medir na bancada e na ficha em pelo menos um Android
  intermediário, um iPhone e um notebook sem placa de vídeo dedicada.
- **Metas propostas** (ainda sem medida em aparelho):

  | Medida | Meta |
  |--------|------|
  | Dentes na tela depois de escolher a vista | até 0,5 s |
  | Osso pronto | até 2,5 s no celular intermediário |
  | Girar o modelo | 30 quadros por segundo ou mais |
  | Voltar do segundo plano | a vista se refaz sozinha depois de perder o contexto WebGL |

- **Se não bater, nesta ordem:** limitar a densidade de pixels a 1,5;
  passar a grade do osso de 2,0 para 2,5 mm; gerar o osso em Web Worker;
  pré-gerar o osso em arquivo estático.
- **Pronto quando:** tabela de medidas no PR e os ajustes mesclados.

### O3D-11 · Documentação
- **Tipo:** docs · **Tamanho:** P · **Bloqueada por:** O3D-08
- **Escopo:** `docs/features.md` (Odontograma: vista 3D e estrutura do
  dente) e `docs/design-system.md` §7.2, que ainda descreve as variáveis
  antigas `--odontogram-*`: trocar pelos tokens em uso (`--color-odo-*`) e
  pelos novos.
- **Pronto quando:** os dois arquivos descrevem o que está na `main`.

---

## Testes e verificação

| Camada | Onde | Como |
|--------|------|------|
| Funções puras (`utils/odontogram3d/`, menos `gl/`) | `tests/unit/utils/odontogram3d/` | Vitest em Node; entram na mutação, que já cobre `app/utils/**` |
| Componente | `tests/nuxt/components/` | Sem WebGL no `happy-dom`: aviso, controles e eventos |
| Desenho, seleção e gestos | `tests/e2e/odontogram3d.spec.ts` | Playwright na bancada (sem API) e na ficha (API simulada) |
| Tela | `playwright-skill` | Ficha → Odontograma → 3D e apresentação, em 1440×900 e 390×844 |

- **Geometria e mutação.** Código numérico só morre em teste que fixa o
  resultado. Cada gerador de malha ganha um teste de caracterização: número
  de vértices e de triângulos, caixa envolvente, volume e malha fechada,
  com tolerância. Os valores de referência saem do mock.
- **Tempo da mutação.** O Stryker roda a suíte inteira por mutante
  (`coverageAnalysis: 'all'`), e a geometria gera muitos mutantes. Rodar só
  no código da tarefa
  (`npm run test:mutation -- --mutate 'app/utils/odontogram3d/teeth.ts'`) e
  medir já na O3D-03. Se o tempo ficar inviável, dividir a tarefa em PRs
  menores antes de pensar em exceção.
- **Comparação visual.** O DentalPin não tem tela equivalente
  (`AGENTS.md` §13). A comparação é com o mock e com a vista Arcada do mesmo
  paciente: as mesmas marcações nas mesmas faces.

## Riscos

| Risco | O que fazer |
|-------|-------------|
| O desempenho em celular real é desconhecido: o mock só rodou com WebGL por software | O3D-10, com metas e a ordem dos cortes |
| A regra das faces existe em TypeScript e em GLSL e pode divergir | Constantes compartilhadas e o E2E da O3D-07 |
| A geometria aproximada pode ser lida como exame do paciente | A dica da vista e a apresentação dizem que o modelo é ilustrativo (O3D-08); modelos reais são a D2-B |
| Perda do contexto WebGL em segundo plano, no celular | O mock guarda a geometria em memória e refaz os buffers; conferir na O3D-10 |
| O palco captura o toque e atrapalha a rolagem da página no celular | Altura do palco limitada, como no mock; conferir na verificação em 390×844 |
| Tempo do teste de mutação | Ver [Testes e verificação](#testes-e-verificação) |

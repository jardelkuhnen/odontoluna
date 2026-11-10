# ADR 0011 — Vista 3D do odontograma

- **Status:** aceito
- **Data:** 2026-11-10
- **Issue:** JBK-112 (épico: JBK-111)

## Contexto

O odontograma do paciente tem duas vistas: Arcada e Compacta. Queremos uma
terceira, em 3D, com o crânio, as arcadas, as mesmas marcações e a
estrutura de cada dente em corte (esmalte, dentina, polpa, cemento,
ligamento, osso e gengiva). O plano está em
[`docs/plan/odontograma-3d.md`](../plan/odontograma-3d.md) e o protótipo em
[`docs/plan/odontograma-3d-mock/`](../plan/odontograma-3d-mock/README.md).

A vista não muda API, banco nem seed: lê as mesmas `OdontogramMark`, e a
edição continua no painel do dente. Faltava decidir quatro pontos que
mudam a forma do código e das tarefas seguintes (O3D-03 em diante).

## Decisão

**D1 · Motor de desenho: WebGL direto, sem biblioteca.** O código do mock
(cerca de 570 linhas de motor, shaders incluídos) é portado para
TypeScript. Nenhuma dependência nova entra no `web/package.json`. As regras
(qual face, qual cor, o que desenhar, para onde a câmera vai) ficam em
funções puras; só o código de `gl/` fala com a GPU.

**D2 · Anatomia: geometria gerada por código.** Dentes paramétricos (16
tipos) e osso por campo de distância, como no mock. Não há arquivo de modelo
nem licença de terceiros. A anatomia é aproximada e ilustrativa: serve para
mostrar ao paciente e localizar marcações, não como exame. A interface diz
isso.

**D3 · Onde mora o código e como é testado.**

- Funções puras em `web/app/utils/odontogram3d/`, com teste de unidade
  (Vitest, em Node) e de mutação (Stryker), como o resto de `app/utils/`.
- Código que fala com a GPU em `web/app/utils/odontogram3d/gl/`, **fora do
  teste de mutação** (uma linha `'!app/utils/odontogram3d/gl/**'` em
  `web/stryker.config.mjs`, na O3D-07) e coberto por E2E no Chromium.
- É uma exceção ao `AGENTS.md` §11, que pede eficácia de mutação ≥ 80% em
  todo código com lógica alterado: não há GPU nos testes de unidade.
- O restante do `AGENTS.md` vale sem mudança: um único app Nuxt, componentes
  de tela no design system, cores só por tokens, textos em pt-BR.

**D4 · Dentição: só permanentes.** Com dentição decídua ou mista, a vista
3D mostra um aviso com atalho para os permanentes. Os decíduos têm medidas
e curvas próprias e ficam para outra entrega.

## Alternativas

- **D1: three.js (com ou sem TresJS).** Traz carregador de GLB, raycaster e
  controles prontos. É dependência nova, aumenta o pacote da vista, e os
  shaders das zonas de face e o corte por stencil continuam sendo nossos.
  Faria sentido junto com modelos reais (D2-B).
- **D2: modelos anatômicos reais (GLB).** Mais fiéis, mas pedem fonte com
  licença compatível, armazenamento, carregador e o mapa de cada malha para
  o dente FDI e as faces. É uma entrega própria, e puxaria o D1 para a
  biblioteca.
- **D3: WebGL falso nos testes de unidade.** Permitiria medir a mutação do
  código de GPU, mas os testes confeririam as chamadas e não a imagem. O
  E2E com imagem real (O3D-07) protege melhor o que importa.
- **D4: decíduos e misto já nesta entrega.** Dobra o trabalho de geometria
  da O3D-04 e exige decidir como desenhar as duas dentições juntas.

## Consequências

- Sem dependência nova: nada para aprovar no PR por esse motivo, e o
  pacote da vista cresce só com o nosso código. A meta é até 50 KB em gzip,
  fora do carregamento inicial (a vista é carregada sob demanda e só no
  cliente).
- Mantemos shaders, seleção por cor e tampas de corte. Se esse custo
  crescer, ou se os modelos reais virarem prioridade, este ADR é revisto e
  a troca para three.js passa a ser o caminho (O3D-06, O3D-07 e O3D-09 seriam
  reescritas sobre a biblioteca; as funções puras de dentes, arcada e faces
  continuam valendo).
- O código de `gl/` não passa pelo critério de mutação. Em troca, cada
  gerador de malha tem teste de caracterização (vértices, triângulos,
  caixa envolvente, volume, malha fechada), e a regra das faces existe em
  TypeScript e em GLSL, com os mesmos limiares e um E2E que compara as duas.
- O desempenho em celular real é desconhecido: o mock só rodou com WebGL por
  software. A O3D-10 mede em aparelhos e traz a ordem dos cortes
  (densidade de pixels, grade do osso, Web Worker, osso pré-gerado).
- A vista 3D não aceita decíduos nem misto. O atalho para os permanentes
  evita uma tela vazia.
- O tempo do teste de mutação da geometria é um risco: rodar só no código da
  tarefa e, se ficar inviável, dividir a tarefa em PRs menores antes de
  pedir nova exceção.

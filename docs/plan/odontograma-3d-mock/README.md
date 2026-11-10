# Mock da vista 3D do odontograma

Protótipo interativo da vista 3D, fonte de cópia do
[plano de tarefas](../odontograma-3d.md). É referência, não código de
produção: fica fora de `web/`, do lint e da CI, e não é importado pelo app.

## Como abrir

```bash
node build.js            # gera dist/index.html (abre direto no navegador)
node build.js --debug    # idem, com window.__odonto.screenOf(dente) para testes
```

Sem dependências e sem servidor. `dist/` não vai para o git.

## Arquivos

| Arquivo | Conteúdo | Vai para (tarefa) |
|---------|----------|-------------------|
| `src/js/00-math.js` | Vetores e matrizes 4×4 | `math.ts` (O3D-03) |
| `src/js/10-data.js` | Porte de `utils/odontogram.ts` e marcações de demonstração | Não é copiado: o app já tem isso |
| `src/js/20-teeth.js` | Malhas, 16 tipos de dente, implante, bráquete, banda, arcadas | `mesh.ts` (O3D-03), `teeth.ts` e `layout.ts` (O3D-04) |
| `src/js/30-skull.js` | Campos de distância, surface nets, crânio e mandíbula | `sdf.ts` e `bone.ts` (O3D-05) |
| `src/js/40-engine.js` | Shaders, renderizador WebGL, seleção por cor, `faceAt`, câmera | `faces.ts` (O3D-04), `camera.ts` (O3D-06), `gl/` (O3D-07) |
| `src/js/50-scene.js` | Cena, vistas prontas, eventos, rótulos, modo de estrutura | `scene.ts` (O3D-06), componente (O3D-07, O3D-09) |
| `src/js/60-anatomy.js` | Camadas do dente e plano de corte | `anatomy.ts` (O3D-09) |
| `src/js/70-ui.js` | Controles, legenda, apresentação | Componente, com Nuxt UI (O3D-07, O3D-09) |
| `src/styles.css` | Tokens copiados de `tokens.css` e os novos (`--color-odo-root`, `--color-odo-bone`, `--color-anat-*`) | `tokens.css` (O3D-07, O3D-09) |
| `src/page.html` | Página do protótipo | Referência de layout |
| `build.js` | Junta tudo em `dist/index.html` | — |

Limites conhecidos do mock: ver "O que o mock mostra e o que não mostra" no
plano.

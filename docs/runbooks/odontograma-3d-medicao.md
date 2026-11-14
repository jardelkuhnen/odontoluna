# Medição da vista 3D em aparelho real (O3D-10)

Roteiro para medir o odontograma 3D em celular e notebook e decidir os
ajustes de desempenho. Metas e ordem dos cortes vêm da issue JBK-121 e de
`docs/plan/odontograma-3d.md` (O3D-10); decisões gerais em
`docs/adr/0011-odontograma-3d.md`.

O que está pronto: um painel de medição na própria vista, ligado por
`?perf=1`. Ele mede as quatro metas, descreve o aparelho e gera a linha da
tabela do PR. Sem `?perf=1` a vista é igual à de sempre.

## Metas

| Medida | Meta | O que o painel mostra |
|--------|------|-----------------------|
| Dentes na tela depois de escolher a vista | até 0,5 s | Da montagem da vista até o primeiro quadro com dentes já apresentado |
| Osso pronto | até 2,5 s no celular intermediário | Da montagem até o quadro que mostra o osso; entre parênteses, só a geração das malhas (crânio + mandíbula) |
| Girar o modelo | 30 quadros por segundo ou mais | Giro automático de 3 s a velocidade fixa: média de q/s e p95 do intervalo entre quadros |
| Voltar do segundo plano | a vista se refaz sozinha depois de perder o contexto WebGL | Teste de perda e restauração do contexto; mostra em quantos ms o primeiro quadro volta |

Limites da medida: o relógio parte da montagem do componente, então o
download do chunk da vista (carregado sob demanda) não entra; na primeira
abertura com cache limpo ele soma à percepção real. O tempo é lido no quadro
seguinte ao desenhado, com erro de até um quadro.

## Aparelhos

- Um Android intermediário (Chrome).
- Um iPhone (Safari).
- Um notebook sem placa de vídeo dedicada (Chrome ou Edge, com aceleração
  por hardware ligada; anote a GPU integrada).

## Onde abrir

| Onde | URL | Uso |
|------|-----|-----|
| **Ficha** (referência) | `<web do ambiente de teste>/patients/<id>?tab=odontogram&perf=1`, vista 3D | Build de produção, é o número que vale |
| Bancada | `http://<ip-do-computador>:3000/_odontogram3d?perf=1` com `cd web && npm run dev -- --host` | Só existe em desenvolvimento; os módulos do Vite são servidos sem pacote, então o tempo de "dentes na tela" sai pior que o real. Serve para comparar antes e depois de um ajuste, no aparelho |

Entre na ficha com o login de demonstração do ambiente de teste. A ficha
do paciente do aparelho fixo do seed (`demoOdontogram`) tem marcações de
vários tipos.

## Procedimento (repita em cada aparelho)

1. Feche as outras abas e apps; desligue a economia de energia; deixe o
   aparelho carregando ou com bateria acima de 50%; brilho fixo.
2. Abra a URL com `?perf=1`. O painel "Medição em aparelho" aparece abaixo
   da vista.
3. **Dentes e osso, a frio:** limpe o cache do site, recarregue e abra a
   vista 3D. Espere o texto "Gerando o crânio…" sumir. Anote os dois
   tempos.
4. **Dentes e osso, repetições:** troque para Arcada e volte para 3D (a vista
   é montada de novo). Faça 3 vezes e use a mediana.
5. **Girar:** com o osso pronto e sem tocar na tela, toque em "Medir giro
   (3 s)". Repita 3 vezes e use a mediana. Depois gire com o dedo por
   alguns segundos e registre a sensação (trava, engasga, fluido).
6. **Segundo plano:**
   - toque em "Simular perda do contexto": o painel mostra "voltou em N ms"
     e a vista precisa continuar desenhada e selecionável;
   - perda real: troque de app ou bloqueie a tela por cerca de 30 s e volte;
     registre se o modelo reapareceu sozinho (a perda real não é garantida;
     o navegador decide).
7. Preencha "Aparelho" (modelo e navegador) e toque em "Copiar". Cole a
   linha na tabela do PR. O painel também mostra GPU, WebGL, densidade de
   pixels e tamanho do canvas; copie esses dados junto.

Tabela do PR (o botão "Copiar" já inclui o cabeçalho):

```
| Aparelho | Dentes | Osso | Giro | Contexto |
| -- | --: | --: | --: | -- |
```

## Se uma meta não bater (nesta ordem, parando quando bater)

Cada passo é um commit e uma nova rodada de medida no mesmo aparelho.

1. **Densidade de pixels em 1,5:** `MAX_DPR` de 2 para 1,5 em
   `web/app/utils/odontogram3d/gl/viewer.ts`. Ataca o giro.
2. **Grade do osso de 2,0 para 2,5 mm:** `SKULL_STEP` em
   `web/app/utils/odontogram3d/bone.ts` (a da mandíbula, 1,6 mm, só se
   precisar; os testes de caracterização do osso mudam e são atualizados no
   mesmo commit). Ataca o osso pronto.
3. **Gerar o osso em Web Worker:** tira o travamento da tela durante a
   geração. Exige abrir ADR curto (padrão novo) e passar as malhas por
   transferência de buffers.
4. **Pré-gerar o osso em arquivo estático:** última opção; o osso deixa de
   ser calculado no aparelho. Também com ADR.

## Pendência: estrutura do dente (O3D-09)

A O3D-09 (JBK-120) ainda não existe. Quando ela entrar, repita a rodada com
a estrutura do dente aberta (corte por stencil, 7 camadas): abrir a
estrutura, mover a profundidade e girar. O painel mede o giro do modo
atual; para a estrutura, estenda a medida (o giro automático e o teste de
contexto valem para o modo de estrutura também) e acrescente uma linha à
tabela. O PR da O3D-10 só fecha com essa linha.

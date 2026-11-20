# Protótipo JBK-136: gráficos de receita e ocupação

**Protótipo descartável. Não mesclar.** Serve para o Jardel avaliar a ideia antes do refinamento.
Dados fictícios e fixos, sem API, endpoint nem migration.

- Página: `/prototipos/jbk-136` (`web/app/pages/prototipos/jbk-136.vue`), só em desenvolvimento, fora do menu.
- Componentes: `web/app/components/prototype/Proto*.vue`. Dados: `web/app/utils/prototypes/jbk136.ts`.
- Parâmetros na URL: `?v=a|b|c`, `state=loading|empty`, `table=1`, `period=6`, `occ=room`, `role=dentist|reception`.
- Rodar: `cd web && npm run dev` e abrir `http://localhost:3000/prototipos/jbk-136`.

## Variações

| | Onde | O que mostra | Capturas |
|---|---|---|---|
| **A** | Início | 3 cards: receita do mês (número, variação, sparkline), ocupação da semana (idem) e ocupação por sala. Receita some para dentista e recepção. | `a-inicio-cards-*` |
| **B** | Relatórios (admin) | Colunas de receita por mês (6 ou 12 meses) com detalhe do mês; ocupação por semana (barras empilhadas) ou por sala. | `b-relatorios-*` |
| **C** | Ocupação | Heatmap dia × hora ao lado das barras empilhadas por semana. | `c-ocupacao-*` |

Também capturados: estado carregando, estado vazio, tabela alternativa e tema escuro. Cada captura existe em desktop (1440 px) e celular (390 px); o tema escuro só em desktop.

## O que o protótipo já mostra sobre acessibilidade

- Variação com ícone, sinal e texto (`↗ +11,2%`), não só cor.
- Tabela alternativa sempre no DOM (`sr-only`), visível em "Ver como tabela".
- Colunas, semanas e células são botões focáveis; a faixa de detalhe usa `aria-live="polite"`.
- Contraste calculado a partir dos tokens: texto das células do heatmap passa AA nos dois temas (mínimo 4,82:1; as faixas de 75% ou mais usam tinta escura fixa).
- Marcas dos gráficos de barra: `--color-text-subtle` (3,0:1 contra o branco) e `--color-primary-hover` no atual (4,1:1). O tom suave do primário, mais calmo, dava 1,48:1 e não atende WCAG 1.4.11; é uma escolha para o Jardel.
- Sem animação, exceto o esqueleto de carregamento (`motion-safe`).
- **Não testado** com leitor de tela real.

## Recomendações para os 7 pontos em aberto

1. **Onde aparece:** nos dois, em duas entregas. Primeiro o painel em Relatórios (B), que define dados e componentes; depois os cards no Início (A), que reaproveitam tudo. No Início a ocupação serve a todos os papéis e a receita só ao admin.
2. **Biblioteca:** SVG/HTML próprio, sem dependência nova (e sem ADR). São quatro formas (sparkline, colunas, empilhadas, heatmap) e uma lista de medidores, cerca de 600 linhas no protótipo. Uma biblioteca ainda exigiria tema próprio contra os tokens e a tabela alternativa seria nossa de qualquer forma. Reavaliar se surgirem séries múltiplas, zoom ou exportação de imagem.
3. **Backend:** dois `GET`, sempre por `clinic_id` do token e com teste de isolamento. Receita: estender o pacote `reports` (já é só admin e já tem `/received`), por exemplo `/api/v1/reports/revenue-by-month?months=12`. Ocupação: fora de `reports`, para dentista e recepção poderem ver, por exemplo `/api/v1/appointments/occupancy?from=&to=&group=week|room|slot`. Agregar no fuso `America/Sao_Paulo` e devolver dinheiro em centavos e ocupação em horas.
4. **Receita:** pagamentos recebidos menos estornos, por data de recebimento em São Paulo. Mês em andamento comparado com o mesmo período do mês anterior, nunca com o mês fechado. Teste que confere a soma dos meses com o relatório `/reports/received` existente.
5. **Ocupação:** horas com consulta não cancelada ÷ horas de funcionamento das salas na janela. O horário de funcionamento já existe (`clinichours`, com faixas por dia, então o almoço fica de fora). Falta confirmar se há horário por sala; sem isso, todas as salas usam o da clínica. Semana em andamento conta só até hoje.
6. **Acessibilidade:** o que está acima, mais a regra de que todo gráfico novo leva a tabela alternativa e passa pelo cálculo de contraste antes do PR.
7. **Papéis:** receita só admin (§7, endpoint em `reports`). Ocupação para os três papéis, porque a agenda já é de todos.

## Perguntas para o Jardel decidir

1. Seguir com **Relatórios primeiro e Início depois**, ou só um dos dois?
2. Na ocupação, **barras por semana, heatmap ou os dois**? Sugestão: barras no painel (tendência), heatmap como segunda visão "Por horário", e no Início só número e sparkline.
3. **Dentista e recepção** veem a ocupação no Início? Sugestão: sim.
4. Mês em andamento: **comparar com o mesmo período** do mês anterior (sugestão) ou mostrar só meses fechados?
5. Mostrar **recebido e estornos** além da receita líquida? O protótipo mostra no detalhe do mês.
6. Barras antigas em **cinza** (atende 3:1, mais pesado) ou em **tom suave do primário** (mais calmo, não atende 3:1, valores sempre disponíveis na faixa de detalhe e na tabela)?
7. Período padrão: **12 meses** com opção de 6 (sugestão), ou 6 meses?
8. A ocupação por sala precisa respeitar **horário próprio de cada sala/dentista**, ou todas usam o horário da clínica?

## Fora do escopo deste protótipo

Backend, testes de unidade e de mutação (valem para a implementação real), seed e `.feature` de QA.

# Protótipo JBK-136: heatmap "Por horário"

**Protótipo descartável. Não mesclar.** Dados fictícios e fixos, sem API, endpoint nem migration.

- Página: `/prototipos/jbk-136-heatmap` (`web/app/pages/prototipos/jbk-136-heatmap.vue`), só em desenvolvimento, fora do menu.
- Componente: `web/app/components/prototype/ProtoHeatmap.vue`. Dados: `web/app/utils/prototypes/jbk136Heatmap.ts`.
- Parâmetros na URL: `?view=week|room|hour`, `state=loading|empty`, `table=1`.
- Rodar: `cd web && npm run dev` e abrir `http://localhost:3000/prototipos/jbk-136-heatmap`.

## O que é

Um quadro de horários pintado. Cada linha é uma hora do dia, cada coluna um dia da semana, e quanto mais escura a célula, mais ocupado aquele horário costuma estar (média das últimas 4 semanas). O número dentro da célula é a porcentagem.

Serve para ver **em qual dia e hora** a agenda fica vazia (bom para encaixes e retornos) ou lotada. As barras por semana, que já existem em Relatórios, mostram só se o total sobe ou cai.

## O que o protótipo mostra

- Uma terceira aba, "Por horário", ao lado de "Por semana" e "Por sala" no card "Ocupação da agenda" de Relatórios.
- O quadro, com a média de cada dia sob o nome do dia, legenda de faixas e o detalhe da célula ao passar o mouse, focar ou tocar.
- "Leitura rápida" ao lado (embaixo no celular): três horários mais vazios, três mais cheios, dia mais e menos cheio.
- Horário fechado (almoço, tarde de sábado) aparece como "—" cinza, diferente de "0% ocupado", e não entra na conta.
- Estados carregando e vazio, tabela alternativa ("Ver como tabela") e tema escuro.
- Acessibilidade: o número está em todas as células (a cor nunca é o único sinal); cada célula é um botão focável com `aria-label` ("terça 10h: 100% ocupado"); o contraste do texto das células passa AA nos dois temas (a tinta escura fixa nas faixas de 75% ou mais). Não testado com leitor de tela real.

## Como ficaria na implementação

- **API:** `GET /api/v1/occupancy/heatmap?weeks=4` (todos os papéis, como `/occupancy`), no pacote `occupancy`: para cada dia da semana e hora, minutos de consulta não cancelada dentro do horário de funcionamento ÷ minutos de funcionamento, somando todas as salas e as últimas semanas inteiras. Hora sem funcionamento volta como `null` (fechado). Mesmo fuso `America/Sao_Paulo` e mesmas regras do restante da ocupação.
- **Web:** a aba "Por horário" em `/reports`, reaproveitando `ChartState`, `ChartDataTable` e `useChartData`.

## Perguntas para decidir

1. Vale ter essa visão? Se sim, como aba "Por horário" em Relatórios (que é só admin)? Ela também poderia aparecer para dentista e recepção em algum lugar, já que a ocupação é de todos.
2. **Janela:** média das últimas 4 semanas (como no protótipo), ou 8, para acompanhar as barras?
3. **Por sala:** o quadro soma todas as salas. Quer poder filtrar por sala?
4. **Horário que começa e termina no meio da hora** (por exemplo 08:30): proponho contar cada hora pelos minutos abertos, e a célula mostra a ocupação desses minutos.
5. **Média do dia:** o sábado (só de manhã) fica com média alta por ter menos horas abertas; a média de cada dia só considera os horários abertos dele. Prefere tirar essa linha?
6. **Clicar numa célula** poderia abrir a Agenda naquele dia e hora (para encaixar alguém). Quer isso?

# language: pt
Funcionalidade: Relatórios (gráficos de receita e ocupação)
  Para ver a tendência da receita e quanto da agenda está ocupado
  Como administrador
  Quero gráficos de receita por mês e de ocupação da agenda, com tabela alternativa

  # Os valores dependem do dia e da semana em que o seed rodou, então os cenários conferem
  # estrutura e textos, não números. O seed só tem consultas na semana do seed e poucos
  # pagamentos: a maioria dos meses e das semanas anteriores aparece zerada, e a variação do
  # mês em andamento pode ser "sem base" (nada recebido no mesmo período do mês anterior).
  # Receita = pagamentos menos estornos, por data de recebimento (mesma regra de "Recebimentos").
  # Ocupação = minutos de consulta não cancelada dentro do horário de funcionamento ÷ minutos
  # de funcionamento das salas. O mês e a semana em andamento levam "*" no eixo.
  # "Por horário" é a média das últimas 4 semanas inteiras (a semana em andamento não entra),
  # somando todas as salas; no seed as consultas só existem na semana do seed, então as células
  # costumam aparecer em 0% ou perto disso. Domingo só aparece como coluna se a clínica abrir.

  @smoke @admin
  Cenário: Admin abre os gráficos pelo menu
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando clico em "Relatórios" no menu
    Então estou na página "/reports"
    E vejo o título "Relatórios"
    E vejo os cartões "Receita por mês" e "Ocupação da agenda"
    E o gráfico de receita mostra 12 colunas
    E o mês em andamento está selecionado e o detalhe começa com o nome do mês e "(até" o dia de hoje

  @admin
  Cenário: Selecionar um mês mostra o detalhe dele
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Quando clico na coluna do mês anterior ao atual
    Então o detalhe mostra "Receita líquida", "Recebido", "Estornos" e a variação "vs." o mês anterior
    E a variação tem ícone e sinal (+, − ou "sem base"), não só cor

  @admin
  Cenário: Alternar entre 6 e 12 meses
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Quando clico em "6 meses"
    Então o gráfico de receita mostra 6 colunas
    Quando clico em "12 meses"
    Então o gráfico de receita mostra 12 colunas

  @admin
  Cenário: Ocupação por semana e por sala
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Então o gráfico de ocupação mostra 8 semanas com a legenda "Ocupado" e "Livre"
    E o detalhe da semana em andamento diz "(até" o dia da semana de hoje
    Quando clico em "Por sala"
    Então vejo "Consultório 1" e "Consultório 2" com a porcentagem e "h" ocupadas

  @admin
  Cenário: Ocupação por horário (heatmap)
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Quando clico em "Por horário"
    Então vejo o quadro de horários com os dias "Seg", "Ter", "Qua", "Qui", "Sex" e "Sáb" e as horas de "08h" a "17h"
    E o horário de almoço "12h" aparece como "—" (fechado) em todos os dias
    E a tarde de sábado aparece como "—" (fechado)
    E cada célula aberta mostra a porcentagem ocupada como número e a legenda "% ocupado" mostra as cinco faixas e "fechado"
    E vejo a "Leitura rápida" com "Mais vazios", "Mais cheios" e "Dia mais e menos cheio"

  @admin
  Cenário: Detalhe de uma célula do heatmap
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    E que clico em "Por horário"
    Quando passo o mouse, ou toco, na célula de "terça 10h"
    Então o detalhe começa com "Terça, 10h" e mostra a porcentagem e as horas ocupadas "nas últimas 4 semanas, somando as salas"
    Quando clico na célula de "segunda 12h"
    Então o detalhe diz "fora do horário de funcionamento"

  @admin
  Cenário: Heatmap pelo teclado
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    E que clico em "Por horário"
    Quando percorro o quadro com a tecla Tab
    Então cada célula recebe foco visível e o detalhe muda para a célula focada

  @admin
  Cenário: Heatmap como tabela
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    E que clico em "Por horário"
    Quando clico em "Ver como tabela"
    Então o quadro some e vejo a tabela "Ocupação por dia da semana e hora" com a coluna "Hora" e uma coluna por dia
    E o horário fechado aparece como "fechado"

  @admin
  Cenário: Falha só no heatmap
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que a API de "/occupancy/heatmap" falha
    Quando acesso "/reports" e clico em "Por horário"
    Então o cartão mostra "Não foi possível carregar" e o botão "Tentar de novo"
    E as abas "Por semana" e "Por sala" e o gráfico de receita continuam funcionando

  @admin
  Cenário: Ver como tabela
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Quando clico em "Ver como tabela"
    Então os gráficos somem e vejo a tabela de receita com as colunas "Mês", "Recebido", "Estornos", "Receita líquida" e "Variação"
    E a tabela de ocupação com as colunas "Semana", "Horas ocupadas", "Horas livres", "Capacidade" e "Ocupação"
    E o botão passa a se chamar "Ver gráficos"
    Quando clico em "Ver gráficos"
    Então os gráficos voltam

  @admin
  Cenário: O gráfico não depende de cor nem de mouse
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Quando percorro o gráfico de receita com a tecla Tab
    Então cada coluna recebe foco visível e o detalhe muda para o mês focado

  @admin
  Cenário: Recebimentos continua acessível
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/reports"
    Quando clico em "Recebimentos" na página
    Então estou na página "/reports/received"
    E o item "Recebimentos" do menu está ativo e "Relatórios" não

  @smoke @reception
  Cenário: Recepção não vê Relatórios
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Então o menu não mostra "Relatórios"
    Quando acesso "/reports"
    Então estou na página "/"

  Cenário: Dentista não vê Relatórios
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Então o menu não mostra "Relatórios"
    Quando acesso "/reports"
    Então estou na página "/"

  @admin
  Cenário: Erro ao carregar oferece tentar de novo
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que a API de "/reports/revenue-by-month" falha
    Quando acesso "/reports"
    Então o cartão "Receita por mês" mostra "Não foi possível carregar" e o botão "Tentar de novo"
    E o cartão "Ocupação da agenda" continua mostrando o gráfico

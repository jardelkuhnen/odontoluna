# language: pt
Funcionalidade: Início (indicadores)
  Para ver o andamento da clínica assim que entro
  Como administrador, dentista ou recepção
  Quero cartões com a receita do mês e a ocupação da agenda

  # Os valores dependem do dia em que o seed rodou, então os cenários conferem estrutura e textos,
  # não números. O seed só tem consultas na semana do seed e poucos pagamentos: a ocupação costuma
  # ser baixa e a variação da receita pode ser "sem base". A receita é a mesma de "Relatórios".
  # A variação da ocupação é em pontos percentuais ("p.p.") sobre a semana passada inteira.

  @smoke @admin
  Cenário: Admin vê receita, ocupação e ocupação por sala
    Dado que entrei como "admin@demo.odontoluna.dev"
    Então vejo o título "Olá, Ricardo"
    E vejo o cartão "Receita de" o mês atual "(até hoje)" com o valor em reais e a variação "vs." o mesmo período do mês anterior
    E vejo o cartão "Ocupação da agenda (semana atual)" com uma porcentagem e a variação em "p.p."
    E vejo o cartão "Ocupação por sala" com "Consultório 1" e "Consultório 2"
    E cada cartão de receita e de ocupação mostra uma sparkline

  @admin
  Cenário: A variação tem ícone e sinal, não só cor
    Dado que entrei como "admin@demo.odontoluna.dev"
    Então a variação da receita mostra um ícone e o sinal "+", "−" ou o texto "sem base"
    E a variação da ocupação mostra um ícone e o sinal "+", "−" ou "0,0 p.p."

  @admin
  Cenário: Ver em Relatórios
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando clico em "Ver em Relatórios"
    Então estou na página "/reports"
    E vejo o título "Relatórios"

  @smoke @reception
  Cenário: Recepção vê só a ocupação
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Então vejo o cartão "Ocupação da agenda (semana atual)"
    E vejo o cartão "Ocupação por sala"
    E não vejo nenhum cartão de receita

  @dentist
  Cenário: Dentista vê só a ocupação
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Então vejo o cartão "Ocupação da agenda (semana atual)"
    E vejo o cartão "Ocupação por sala"
    E não vejo nenhum cartão de receita
    E a API de "/reports/revenue-by-month" responde 403 para esse usuário

  @admin
  Cenário: Cada cartão falha sozinho e dá para tentar de novo
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que a API de "/occupancy" falha
    Quando acesso "/"
    Então os cartões de ocupação mostram "Não foi possível carregar" e o botão "Tentar de novo"
    E o cartão de receita continua mostrando o valor
    Quando a API volta e clico em "Tentar de novo"
    Então os cartões de ocupação mostram a porcentagem e as salas

  @admin
  Cenário: Leitor de tela recebe um resumo no lugar do gráfico
    Dado que entrei como "admin@demo.odontoluna.dev"
    Então a sparkline de receita tem o texto acessível "Receita líquida dos últimos 12 meses" com o primeiro, o último e o pico
    E a sparkline de ocupação tem o texto acessível "Ocupação das últimas 8 semanas"
    E existe uma tabela alternativa escondida em cada cartão, só para leitor de tela

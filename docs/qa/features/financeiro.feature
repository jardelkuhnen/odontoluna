# language: pt
Funcionalidade: Financeiro
  Para acompanhar o que a clínica recebe e paga, por vencimento
  Como administrador (contas a pagar e a receber) ou recepção (contas a receber)
  Quero ver as contas a receber e registrar recebimentos, e ver as contas a pagar, pagá-las e cadastrar novas

  # O seed ainda não traz contas a pagar; cada cenário cria as que usa, com o sufixo da rodada.
  # "A receber" vem montada do seed (parcelas e saldo de orçamento aceito, cobranças de visita).
  # No dia em que o seed rodou: 4 vencidas (R$ 2.586,65), 2 para hoje (R$ 1.877,50), 4 a vencer
  # (R$ 3.133,35) e 6 recebidas em novembro. Os vencimentos são relativos a esse dia, então nos
  # dias seguintes os grupos mudam: os cenários conferem situação, textos e somas, e os valores
  # do dia do seed só aparecem como exemplo. Cenários @escreve de "A receber" recebem de
  # verdade: rode-os em banco recém-semeado.
  # "Recebidas" e "Recebido em <mês>" contam pelo dia do pagamento, não pelo vencimento (JBK-145):
  # conta quitada neste mês entra em "Recebidas", mesmo que tenha vencido em mês anterior (no seed,
  # a parcela 3 do orçamento do paciente 2). Conta quitada em mês anterior não aparece nem em
  # "Em aberto" nem em "Recebidas". A linha recebida mostra "Recebida em dd/mm" (dia do pagamento).

  Esquema do Cenário: Menu e abas por papel
    Dado que entrei como "<email>"
    Então o menu mostra "Contas"
    Quando clico em "Contas" no menu
    Então estou na página "/finance/receivables"
    E a aba "A receber" está selecionada
    E <aba_pagar> a aba "A pagar"

    Exemplos:
      | email                         | aba_pagar  |
      | admin@demo.odontoluna.dev     | vejo       |
      | recepcao@demo.odontoluna.dev  | não vejo   |

  Cenário: Dentista não vê o Financeiro
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Então o menu não mostra "Contas" nem o grupo "Financeiro"
    Quando acesso "/finance/receivables"
    Então estou na página "/"

  @smoke @reception
  Cenário: Recepção não abre "A pagar"
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando acesso "/finance/payables"
    Então estou na página "/"

  @admin
  Cenário: /finance leva à primeira aba
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/finance"
    Então estou na página "/finance/receivables"

  @admin @smoke
  Cenário: Tela "A pagar" mostra indicadores, filtros e painel por categoria
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/finance/payables"
    Então vejo o título "Financeiro"
    E a aba "A pagar" está selecionada
    E vejo os indicadores "Vencido", "Vence hoje", "Próximos 7 dias" e "Pago em"
    E o filtro de situação "Em aberto" está selecionado
    E vejo os botões "Exportar" e "Nova conta a pagar"
    E vejo o painel "por categoria" com "Total do mês"

  @admin @escreve
  Cenário: Criar conta a pagar
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/payables"
    Quando clico em "Nova conta a pagar"
    Então vejo o título "Nova conta a pagar"
    E vejo a dica "Com repetição, a conta do período seguinte é criada com o mesmo valor e dia de vencimento."
    Quando preencho "Descrição" com "Conta QA <rodada>"
    E preencho "Fornecedor" com "Fornecedor QA"
    E escolho "Materiais" em "Categoria"
    E preencho "Valor" com "123,45"
    E preencho "Vencimento" com a data de amanhã
    E clico em "Salvar conta"
    Então vejo a mensagem "Conta criada"
    E vejo "Conta QA <rodada>" no grupo "Próximos dias"
    E a linha "Conta QA <rodada>" mostra "R$ 123,45", "Materiais" e "Em 1 dia"

  @admin @escreve
  Cenário: Valor da conta com ponto decimal é formatado e salvo em reais
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/payables"
    Quando clico em "Nova conta a pagar"
    E preencho "Descrição" com "Ponto QA <rodada>"
    E preencho "Valor" com "150.5"
    E saio do campo
    Então o campo "Valor" mostra "150,50"
    Quando preencho "Vencimento" com a data de amanhã
    E clico em "Salvar conta"
    Então a linha "Ponto QA <rodada>" mostra "R$ 150,50"

  @admin
  Cenário: Descrição, valor e vencimento são obrigatórios
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/payables"
    Quando clico em "Nova conta a pagar"
    E clico em "Salvar conta"
    Então vejo erro no campo "Descrição"
    E vejo erro no campo "Valor"
    E vejo erro no campo "Vencimento"

  @admin @escreve
  Cenário: Conta vencida aparece em "Vencidas" com o atraso
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que cadastrei a conta a pagar "Vencida QA <rodada>" de "50,00" com vencimento ontem
    Quando acesso "/finance/payables"
    Então vejo "Vencida QA <rodada>" no grupo "Vencidas"
    E a linha "Vencida QA <rodada>" mostra "Vencida há 1 dia"
    E a aba "A pagar" mostra o selo de vencidas

  @admin @escreve
  Cenário: Pagar e desfazer
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que cadastrei a conta a pagar "Pagar QA <rodada>" de "80,00" com vencimento amanhã
    Quando acesso "/finance/payables"
    E clico em "Pagar" na linha "Pagar QA <rodada>"
    Então vejo a mensagem "Conta paga"
    E não vejo "Pagar QA <rodada>" na lista
    Quando clico em "Desfazer" no aviso
    Então vejo a mensagem "Pagamento desfeito"
    E vejo "Pagar QA <rodada>" no grupo "Próximos dias"

  @admin @escreve
  Cenário: Conta paga aparece no filtro "Pagas"
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que cadastrei a conta a pagar "Paga QA <rodada>" de "30,00" com vencimento amanhã
    Quando acesso "/finance/payables"
    E clico em "Pagar" na linha "Paga QA <rodada>"
    E escolho o filtro de situação "Pagas"
    Então vejo "Paga QA <rodada>" no grupo "Pagas em"
    E a linha "Paga QA <rodada>" mostra "Paga"
    E o rodapé mostra "contas pagas em" com o nome do mês e "Total: R$"

  @admin @escreve
  Cenário: Buscar por descrição ou fornecedor
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que cadastrei a conta a pagar "Busca QA <rodada>" de "10,00" com vencimento amanhã
    Quando acesso "/finance/payables"
    E preencho a busca "Buscar fornecedor ou descrição" com "Busca QA <rodada>"
    Então só vejo a conta "Busca QA <rodada>"

  @admin
  Cenário: Filtrar por categoria
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/payables"
    Quando escolho "Categoria: laboratório" em "Filtrar por categoria"
    Então toda linha da lista mostra a categoria "Laboratório"

  @admin
  Cenário: Exportar baixa o CSV do filtro atual
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/payables"
    Quando clico em "Exportar"
    Então o navegador baixa um arquivo "contas-a-pagar-<hoje>.csv"

  # --- A receber ---------------------------------------------------------

  @admin @smoke
  Cenário: Tela "A receber" mostra indicadores, filtros e o painel de atraso
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/finance/receivables"
    Então vejo o título "Financeiro"
    E a aba "A receber" está selecionada
    E vejo os indicadores "Vencido", "Vence hoje", "Próximos 7 dias" e "Recebido em"
    E o indicador "Recebido em" mostra o percentual "dos" valores "previstos" e uma barra de progresso
    E o filtro de situação "Em aberto" está selecionado
    E vejo "Vencimento: próximos 30 dias" e "Dentista: todos"
    E vejo a busca "Buscar paciente ou orçamento"
    E vejo o botão "Exportar"
    E não vejo o botão "Nova conta a pagar"
    E vejo o painel "Atraso por faixa" com "1 a 30 dias", "31 a 60 dias", "61 a 90 dias" e "Mais de 90 dias"
    E a lista tem as colunas "Vencimento", "Paciente e origem", "Forma", "Valor", "Situação" e "Ação"

  @reception @smoke
  Cenário: Recepção vê "A receber" e só ela
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando acesso "/finance"
    Então estou na página "/finance/receivables"
    E vejo as abas do financeiro só com "A receber"
    E vejo os indicadores "Vencido", "Vence hoje", "Próximos 7 dias" e "Recebido em"
    E vejo o botão "Receber" em toda linha que não está "Recebida"

  @admin
  Cenário: Grupos da lista, com a quantidade e a soma de cada um
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/finance/receivables"
    Então os grupos aparecem na ordem "Vencidas", "Hoje · dd/mm" e "Próximos dias", sem os que não têm linha
    E o cabeçalho de cada grupo mostra a quantidade de "parcelas" e a soma, como "4 parcelas · R$ 2.586,65" em "Vencidas" (no dia do seed)
    E "Vencidas" começa pela conta de vencimento mais antigo
    E "Próximos dias" começa pela conta de vencimento mais próximo
    E o rodapé mostra "N parcelas em aberto" e "Total: R$" com a soma dos grupos ("10 parcelas em aberto" e "Total: R$ 7.597,50" no dia do seed)
    E o indicador "Vencido" é igual à soma do grupo "Vencidas"

  @admin
  Cenário: Origem e situação de cada linha
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/finance/receivables"
    Então cada linha mostra o paciente e, embaixo, a origem em texto
    E a parcela de orçamento mostra "Orçamento #NNNN · parcela X de Y"
    E o orçamento aceito sem parcelas mostra "Orçamento #NNNN · saldo"
    E a cobrança de visita de um plano mostra "<procedimento> · Plano #NNNN"
    E a cobrança de consulta avulsa mostra "<procedimento> · consulta avulsa"
    E a cobrança de visita em aberto mostra "—" na coluna "Forma"
    E a parcela em boleto mostra "Boleto" na coluna "Forma"
    E a linha vencida mostra "Vencida há" seguido dos dias, no singular quando for 1 dia
    E a linha de hoje mostra "Vence hoje"
    E a linha a vencer mostra "Em" seguido dos dias

  @admin
  Cenário: Conta atrasada de mês anterior, quitada neste mês, entra em "Recebidas" e no "Recebido em"
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando escolho o filtro de situação "Recebidas"
    Então vejo a parcela 3 do orçamento do paciente 2 (no seed), com vencimento de mais de dois meses atrás
    E a linha mostra "Recebida em" com o dia do pagamento, que é deste mês, e o valor total da parcela
    E a linha não tem botão "Receber"
    E o grupo "Recebidas em" soma essa parcela com as demais recebidas
    E o rodapé mostra a mesma quantidade e o mesmo total do grupo
    E o indicador "Recebido em" inclui o valor pago nela, embora o vencimento seja de outro mês
    Quando escolho o filtro de situação "Em aberto"
    Então essa parcela não aparece
    Quando baixo o CSV com o filtro "Recebidas"
    Então o arquivo traz essa parcela com o vencimento antigo, a situação "Recebida" e o dia do pagamento na coluna "Recebimento"

  @admin @escreve
  Cenário: Receber uma conta atrasada de mês anterior conta no mês do pagamento
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    E que anotei o indicador "Recebido em" e uma conta vencida de mês anterior em aberto
    Quando clico em "Receber" nessa linha
    E clico em "Registrar" no modal
    Então vejo a mensagem "Recebimento registrado"
    E o indicador "Recebido em" sobe o valor pago, mesmo sem a conta vencer neste mês
    Quando escolho o filtro de situação "Recebidas"
    Então vejo essa conta no grupo "Recebidas em", com "Recebida em" e o dia de hoje
    E o percentual do indicador pode passar de 100%, e a barra de progresso para em 100%

  @admin
  Cenário: Contas recebidas mostram a forma do último pagamento
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando escolho o filtro de situação "Recebidas"
    Então vejo o grupo "Recebidas em" com a quantidade e a soma das contas recebidas
    E toda linha mostra o selo "Recebida em" seguido de dia/mês do pagamento, o valor total da conta e nenhum botão "Receber"
    E a linha de uma parcela paga no cartão mostra "Cartão de crédito · 3x" na coluna "Forma" (no seed)
    E a linha de um saldo pago no débito mostra "Cartão de débito" (no seed)

  @admin
  Cenário: Filtro de situação
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando escolho o filtro de situação "Vencidas"
    Então só vejo o grupo "Vencidas"
    E o rodapé mostra "parcelas vencidas" e o mesmo total do indicador "Vencido"
    Quando escolho o filtro de situação "Recebidas"
    Então só vejo o grupo "Recebidas em"
    E toda linha mostra o selo "Recebida em" e não tem botão "Receber"
    E o rodapé mostra "recebidas em" com o nome do mês
    Quando escolho o filtro de situação "Todas"
    Então vejo os grupos que têm linha entre "Vencidas", "Hoje", "Próximos dias" e "Recebidas em"
    E o rodapé mostra "N parcelas" e o total de todos os grupos

  @admin
  Cenário: Filtro de vencimento limita só as contas a vencer
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando escolho "Vencimento: próximos 7 dias" em "Filtrar por vencimento"
    Então toda linha de "Próximos dias" vence em até 7 dias
    E o grupo "Vencidas" continua com todas as vencidas
    E os indicadores não mudam

  @admin
  Cenário: Filtro de dentista
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando abro "Filtrar por dentista"
    Então vejo "Dentista: todos" e um item "Dentista: <nome>" por dentista ativo
    Quando escolho um dentista
    Então a lista, os grupos e o rodapé mostram só as contas desse dentista
    E os indicadores não mudam

  @admin
  Cenário: Buscar por paciente ou número do orçamento
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando preencho a busca "Buscar paciente ou orçamento" com o nome de um paciente da lista
    Então só vejo contas desse paciente
    Quando preencho a busca "Buscar paciente ou orçamento" com o número de um orçamento da lista, como "0001"
    Então só vejo contas desse orçamento
    Quando preencho a busca "Buscar paciente ou orçamento" com "zzzz-<rodada>"
    Então vejo "Nenhuma parcela por aqui" e "Ajuste os filtros para ver outras contas."

  @admin
  Cenário: Selo de vencidas nas duas abas
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que cadastrei a conta a pagar "Selo QA <rodada>" de "10,00" com vencimento ontem
    Quando acesso "/finance/receivables"
    Então a aba "A receber" mostra o selo "vencidas" com a quantidade de contas vencidas
    E a aba "A pagar" mostra o selo "vencida"
    Quando clico na aba "A pagar"
    Então a aba "A receber" continua mostrando o selo de vencidas
    E a aba "A pagar" mostra o selo "vencida"

  @reception
  Cenário: Recepção vê o selo de vencidas sem consultar "A pagar"
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando acesso "/finance/receivables"
    Então a aba "A receber" mostra o selo "vencidas" com a quantidade de contas vencidas
    E o navegador não chama "/payables" nem "/payables/summary"

  @admin
  Cenário: "Registrar recebimento" abre com o valor em aberto, hoje e a forma prevista
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando clico em "Receber" na primeira linha de "Vencidas" com origem "parcela"
    Então vejo o título "Registrar recebimento"
    E o resumo mostra "Paciente", "Origem", "Vencimento" com o selo da situação e "Valor da parcela"
    E "Valor (R$)" já vem com o valor em aberto da linha
    E vejo "Saldo: R$" com o mesmo valor
    E vejo "Um valor menor que o saldo deixa o restante da parcela em aberto."
    E "Data do pagamento" já vem com a data de hoje
    E "Forma de pagamento" já vem com a forma da linha ("Boleto" no seed)
    E não vejo o campo "Parcelas"
    Quando clico em "Cancelar"
    Então o modal fecha e nada foi recebido

  @admin
  Cenário: Cobrança de visita abre em PIX e com o rótulo da cobrança
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando clico em "Receber" numa linha de cobrança de visita
    Então o resumo mostra "Valor da cobrança"
    E "Forma de pagamento" já vem em "PIX"
    E vejo "Um valor menor que o saldo deixa o restante da conta em aberto."

  @admin
  Cenário: O valor não passa do saldo
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando clico em "Receber" na primeira linha
    E preencho "Valor (R$)" com um valor R$ 0,01 acima do saldo
    E clico em "Registrar" no modal
    Então vejo erro no campo "Valor (R$)" com "O valor é maior que o saldo devedor"
    E o modal continua aberto
    Quando preencho "Valor (R$)" com "0,00"
    E clico em "Registrar" no modal
    Então vejo erro no campo "Valor (R$)" com "Deve ser maior que zero"
    Quando apago "Data do pagamento"
    E clico em "Registrar" no modal
    Então vejo erro no campo "Data do pagamento"

  @admin @escreve
  Cenário: Receber parte deixa o restante em aberto
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    E que anotei o valor da linha "Orçamento #NNNN · saldo" mais antiga e os indicadores "Vence hoje" e "Recebido em"
    Quando clico em "Receber" nessa linha
    E preencho "Valor (R$)" com "100,00"
    E clico em "Registrar" no modal
    Então vejo a mensagem "Recebimento registrado"
    E o modal fecha
    E a linha continua na lista com o valor anterior menos R$ 100,00
    E o indicador "Vence hoje" (ou "Vencido", conforme o grupo da linha) cai R$ 100,00
    E o indicador "Recebido em" sobe R$ 100,00

  @admin @escreve
  Cenário: Receber o valor todo move a conta para "Recebidas"
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    E que anotei o paciente e a origem de uma cobrança de consulta avulsa em aberto
    Quando clico em "Receber" nessa linha
    E clico em "Registrar" no modal
    Então vejo a mensagem "Recebimento registrado"
    E essa conta não está mais na lista "Em aberto"
    Quando escolho o filtro de situação "Recebidas"
    Então vejo essa conta no grupo "Recebidas em"
    E a linha mostra "Recebida em" com o dia de hoje, "PIX" e o valor total da cobrança, sem botão "Receber"

  @admin @escreve
  Cenário: Cartão de crédito mostra "Parcelas" e a forma aparece na conta recebida
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    E que anotei o paciente e a origem de uma parcela de orçamento em aberto com vencimento no mês corrente
    Quando clico em "Receber" nessa linha
    E escolho "Cartão de crédito" em "Forma de pagamento"
    Então vejo o campo "Parcelas" ao lado da forma
    Quando escolho "3x" em "Parcelas"
    E clico em "Registrar" no modal
    Então vejo a mensagem "Recebimento registrado"
    Quando escolho o filtro de situação "Recebidas"
    Então a linha dessa conta mostra "Cartão de crédito · 3x" na coluna "Forma"

  @reception @escreve
  Cenário: Recepção registra um recebimento
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando clico em "Receber" na primeira linha
    E clico em "Registrar" no modal
    Então vejo a mensagem "Recebimento registrado"
    E os indicadores e a lista foram atualizados

  @admin
  Cenário: Exportar "A receber" baixa o CSV do filtro atual
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/finance/receivables"
    Quando escolho o filtro de situação "Vencidas"
    E clico em "Exportar"
    Então o navegador baixa um arquivo "contas-a-receber-<hoje>.csv"
    E o arquivo tem o cabeçalho "Paciente;Origem;Vencimento;Valor (R$);Forma;Situação"
    E o arquivo tem uma linha por conta vencida da lista

  @admin
  Cenário: Mais de 50 contas paginam
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que a lista tem mais de 50 contas (parcele orçamentos aceitos até passar de 50 parcelas em aberto)
    Quando acesso "/finance/receivables"
    Então a lista mostra 50 linhas e a paginação aparece abaixo do rodapé
    E os cabeçalhos de grupo mostram a quantidade e a soma do grupo inteiro, não só da página

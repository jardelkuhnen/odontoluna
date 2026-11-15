# language: pt
Funcionalidade: Financeiro
  Para acompanhar o que a clínica paga, por vencimento
  Como administrador
  Quero ver as contas a pagar, marcá-las como pagas e cadastrar novas

  # O seed ainda não traz contas a pagar; cada cenário cria as que usa, com o sufixo da rodada.
  # "A receber" é coberta quando a tela existir.

  Esquema do Cenário: Menu e abas por papel
    Dado que entrei como "<email>"
    Então o menu mostra "Financeiro"
    Quando clico em "Financeiro" no menu
    Então estou na página "/finance/receivables"
    E a aba "A receber" está selecionada
    E <aba_pagar> a aba "A pagar"

    Exemplos:
      | email                         | aba_pagar  |
      | admin@demo.odontoluna.dev     | vejo       |
      | recepcao@demo.odontoluna.dev  | não vejo   |

  Cenário: Dentista não vê o Financeiro
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Então o menu não mostra "Financeiro"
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

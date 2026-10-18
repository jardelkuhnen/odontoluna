# language: pt
@admin
Funcionalidade: Salas
  Para organizar a agenda por consultório
  Como administrador
  Quero cadastrar, renomear e arquivar salas

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/settings/rooms"

  @smoke
  Cenário: Lista as salas do seed
    Então vejo o título "Salas"
    E vejo "Consultório 1" e "Consultório 2"

  @smoke @escreve
  Cenário: Cadastrar sala e vê-la na agenda
    Quando abro o formulário "Nova sala"
    E preencho "Nome" com "Sala <rodada>"
    E escolho uma cor
    E clico em "Salvar"
    Então vejo a mensagem "Sala cadastrada"
    E vejo "Sala <rodada>" na lista
    Quando acesso "/agenda"
    Então o filtro "Filtrar por sala" oferece "Sala <rodada>"

  Cenário: Nome obrigatório
    Quando abro o formulário "Nova sala"
    E clico em "Salvar"
    Então vejo erro no campo "Nome"

  @escreve
  Cenário: Renomear sala
    Dado que cadastrei a sala "Renomear <rodada>"
    Quando clico no botão "Editar Renomear <rodada>"
    Então vejo o título "Editar sala"
    Quando preencho "Nome" com "Renomeada <rodada>"
    E clico em "Salvar"
    Então vejo a mensagem "Sala atualizada"
    E vejo "Renomeada <rodada>" na lista

  @escreve
  Cenário: Arquivar sala
    Dado que cadastrei a sala "Arquivar <rodada>"
    Quando clico no botão "Arquivar Arquivar <rodada>"
    Então vejo a confirmação "Arquivar Arquivar <rodada>?"
    Quando confirmo com "Arquivar"
    Então vejo a mensagem "Sala arquivada"
    E não vejo "Arquivar <rodada>" na lista
    Quando acesso "/agenda"
    Então o filtro "Filtrar por sala" não oferece "Arquivar <rodada>"

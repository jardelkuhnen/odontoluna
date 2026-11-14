# language: pt
@admin
Funcionalidade: Equipe
  Para controlar quem acessa o sistema
  Como administrador
  Quero cadastrar, editar, desativar e reativar membros

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/settings/team"

  @smoke
  Cenário: Lista a equipe do seed
    Então vejo o título "Equipe"
    E vejo "Ricardo Almeida Souza" com o papel "Administrador"
    E vejo "Mariana Costa Oliveira" com o papel "Dentista" e "CRO CRO-SP 48123"
    E vejo "Juliana Nascimento Rocha" com o papel "Recepção"

  Cenário: Buscar por nome ou e-mail
    Quando busco "Buscar por nome ou e-mail" por "mariana"
    Então vejo só "Mariana Costa Oliveira"
    Quando busco "Buscar por nome ou e-mail" por "nao-existe-<rodada>"
    Então vejo "Nenhum membro encontrado"

  @smoke @escreve
  Cenário: Cadastrar dentista que consegue entrar
    Quando abro o formulário "Novo membro"
    E preencho "Nome" com "Dentista <rodada>"
    E preencho "E-mail" com "dentista-<rodada>@qa.odontoluna.dev"
    E escolho "Dentista" em "Papel"
    E preencho "CRO" com "SP-<rodada>"
    E preencho "Senha inicial" com "inicial123"
    E clico em "Salvar"
    Então vejo a mensagem "Membro cadastrado"
    E vejo "Dentista <rodada>" na lista com o papel "Dentista"
    Quando saio e entro com "dentista-<rodada>@qa.odontoluna.dev" e "inicial123"
    Então estou na página "/"
    E o menu não mostra "Configurações"

  @escreve
  Cenário: Editar membro
    Dado que cadastrei o membro "Edita <rodada>" com papel "Recepção"
    Quando clico no botão "Editar Edita <rodada>"
    Então vejo o título "Editar membro"
    Quando preencho "Nome" com "Editado <rodada>"
    E clico em "Salvar"
    Então vejo a mensagem "Membro atualizado"
    E vejo "Editado <rodada>" na lista

  Cenário: E-mail repetido
    Quando abro o formulário "Novo membro"
    E preencho os dados de um membro com e-mail "recepcao@demo.odontoluna.dev"
    E clico em "Salvar"
    Então vejo erro no campo "E-mail" ou a mensagem de conflito

  @escreve
  Cenário: Desativar e reativar membro
    Dado que cadastrei o membro "Inativo <rodada>" com e-mail "inativo-<rodada>@qa.odontoluna.dev" e senha "inicial123"
    Quando clico no botão "Desativar Inativo <rodada>"
    Então vejo a confirmação "Desativar Inativo <rodada>?"
    Quando confirmo com "Desativar"
    Então vejo a mensagem "Membro desativado"
    E "Inativo <rodada>" aparece com o selo "Inativo"
    E entrar com "inativo-<rodada>@qa.odontoluna.dev" e "inicial123" falha
    Quando entro de novo como "admin@demo.odontoluna.dev" e acesso "/settings/team"
    E clico no botão "Reativar Inativo <rodada>"
    Então vejo a mensagem "Membro reativado"
    E entrar com "inativo-<rodada>@qa.odontoluna.dev" e "inicial123" funciona

  Cenário: Admin não se desativa
    Então a linha de "Ricardo Almeida Souza" não tem o botão "Desativar Ricardo Almeida Souza"

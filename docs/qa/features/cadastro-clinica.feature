# language: pt
Funcionalidade: Cadastro da clínica
  Para começar a usar o OdontoLuna
  Como dono de clínica
  Quero cadastrar minha clínica e confirmar meu e-mail

  Contexto:
    Dado que não estou autenticado
    E que estou na página "/signup"

  Cenário: Login leva ao cadastro
    Dado que estou na página "/login"
    Quando clico em "Criar conta"
    Então estou na página "/signup"
    E vejo o título "Criar conta"

  Cenário: Campos obrigatórios vazios mostram erro por campo
    Quando clico no botão "Criar conta"
    Então vejo erro no campo "Nome da clínica"
    E vejo erro no campo "Seu nome"
    E vejo erro no campo "E-mail"
    E vejo erro no campo "Senha"

  Cenário: Senhas diferentes
    Quando preencho o cadastro da clínica "Clínica <rodada>" com e-mail "dono-<rodada>@qa.odontoluna.dev"
    E preencho "Confirmar senha" com "outra-senha"
    E clico no botão "Criar conta"
    Então vejo erro no campo "Confirmar senha"

  Cenário: Senha curta
    Quando preencho o cadastro da clínica "Clínica <rodada>" com e-mail "dono-<rodada>@qa.odontoluna.dev"
    E preencho "Senha" com "1234567"
    E preencho "Confirmar senha" com "1234567"
    E clico no botão "Criar conta"
    Então vejo erro no campo "Senha"

  Cenário: CNPJ inválido
    Quando preencho o cadastro da clínica "Clínica <rodada>" com e-mail "dono-<rodada>@qa.odontoluna.dev"
    E preencho "Número do documento" com "11.111.111/1111-11"
    E clico no botão "Criar conta"
    Então vejo erro no campo "Documento"

  Cenário: E-mail já usado
    Quando preencho o cadastro da clínica "Clínica <rodada>" com e-mail "admin@demo.odontoluna.dev"
    E clico no botão "Criar conta"
    Então vejo a mensagem "Já existe um usuário com este e-mail"

  @smoke @email @escreve
  Cenário: Cadastro completo com confirmação de e-mail
    Quando preencho o cadastro da clínica "Clínica <rodada>" com e-mail "dono-<rodada>@qa.odontoluna.dev"
    E clico no botão "Criar conta"
    Então vejo o título "Confirme seu e-mail"
    E vejo "dono-<rodada>@qa.odontoluna.dev"
    Quando entro com "dono-<rodada>@qa.odontoluna.dev" e "segredo123"
    Então o login é recusado
    Quando abro no mailpit o último e-mail para "dono-<rodada>@qa.odontoluna.dev"
    E sigo o link de "/verify-email"
    Então vejo a mensagem "E-mail confirmado. Agora você já pode entrar."
    Quando clico em "Entrar"
    E entro com "dono-<rodada>@qa.odontoluna.dev" e "segredo123"
    Então estou na página "/"
    E vejo "Clínica <rodada>" no cabeçalho
    E o menu mostra "Configurações"

  @email @escreve
  Cenário: Reenviar o e-mail de confirmação
    Quando preencho o cadastro da clínica "Clínica Reenvio <rodada>" com e-mail "reenvio-<rodada>@qa.odontoluna.dev"
    E clico no botão "Criar conta"
    E clico em "Reenviar e-mail"
    Então vejo a mensagem "E-mail reenviado"
    E o mailpit tem 2 e-mails para "reenvio-<rodada>@qa.odontoluna.dev"

  # "Preencho o cadastro da clínica <nome> com e-mail <e-mail>" significa:
  # "Nome da clínica" = <nome>, documento CNPJ "11.222.333/0001-81",
  # "Seu nome" = "Dono <rodada>", "E-mail" = <e-mail>,
  # "Senha" e "Confirmar senha" = "segredo123".

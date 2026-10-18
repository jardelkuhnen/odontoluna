# language: pt
Funcionalidade: Autenticação
  Para usar o sistema com segurança
  Como membro da equipe da clínica
  Quero entrar, sair e recuperar minha senha

  @smoke @admin
  Cenário: Página protegida manda para o login e volta depois de entrar
    Dado que não estou autenticado
    Quando acesso "/patients"
    Então estou na página "/login"
    Quando entro com "admin@demo.odontoluna.dev" e a senha do seed
    Então estou na página "/patients"
    E vejo o título "Pacientes"

  @admin
  Cenário: Senha errada não entra
    Dado que estou na página "/login"
    Quando preencho "E-mail" com "admin@demo.odontoluna.dev"
    E preencho "Senha" com "senha-errada"
    E clico em "Entrar"
    Então vejo a mensagem "E-mail ou senha inválidos"
    E continuo na página "/login"

  @admin
  Cenário: Campos vazios mostram erro sem chamar a API
    Dado que estou na página "/login"
    Quando clico em "Entrar"
    Então vejo erro no campo "E-mail"
    E vejo erro no campo "Senha"

  @smoke @admin
  Cenário: Início saúda o usuário e mostra a clínica
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/"
    Então vejo o título "Olá, Ricardo"
    E vejo "Clínica Odontológica Demo" no cabeçalho

  @admin
  Cenário: Sessão continua depois de recarregar a página
    Dado que entrei como "admin@demo.odontoluna.dev"
    E estou na página "/patients"
    Quando recarrego a página
    Então continuo na página "/patients"
    E vejo o título "Pacientes"

  @smoke @admin
  Cenário: Sair encerra a sessão
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando clico no botão "Sair"
    Então estou na página "/login"
    Quando acesso "/patients"
    Então estou na página "/login"

  @admin
  Cenário: Usuário autenticado não vê a tela de login
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/login"
    Então estou na página "/"

  @email @escreve
  Cenário: Recuperar a senha pelo e-mail
    Dado que um admin cadastrou o membro "Recupera <rodada>" com e-mail "recupera-<rodada>@qa.odontoluna.dev", papel "Recepção" e senha "inicial123"
    E que não estou autenticado
    Quando acesso "/login"
    E clico em "Esqueci minha senha"
    Então vejo o título "Esqueci a senha"
    Quando preencho "E-mail" com "recupera-<rodada>@qa.odontoluna.dev"
    E clico em "Enviar link"
    Então vejo a mensagem "você vai receber o link em instantes"
    Quando abro no mailpit o último e-mail para "recupera-<rodada>@qa.odontoluna.dev"
    E sigo o link de "/reset-password"
    Então vejo o título "Nova senha"
    Quando preencho "Senha nova" com "novasenha123"
    E preencho "Confirmar senha" com "novasenha123"
    E clico em "Salvar senha"
    Então vejo a mensagem "Senha alterada. Entre com a senha nova."
    Quando entro com "recupera-<rodada>@qa.odontoluna.dev" e "novasenha123"
    Então estou na página "/"
    E entrar com a senha "inicial123" falha com "E-mail ou senha inválidos"

  @email
  Cenário: Pedido de senha para e-mail desconhecido não revela se a conta existe
    Dado que estou na página "/forgot-password"
    Quando preencho "E-mail" com "ninguem-<rodada>@qa.odontoluna.dev"
    E clico em "Enviar link"
    Então vejo a mensagem "Se houver uma conta para"
    E nenhum e-mail chega no mailpit para "ninguem-<rodada>@qa.odontoluna.dev"

  Cenário: Link de nova senha inválido
    Quando acesso "/reset-password?token=invalido"
    E preencho "Senha nova" com "novasenha123"
    E preencho "Confirmar senha" com "novasenha123"
    E clico em "Salvar senha"
    Então vejo um alerta de erro
    E vejo o botão "Solicitar novo link"

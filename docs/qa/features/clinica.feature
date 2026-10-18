# language: pt
@admin
Funcionalidade: Dados da clínica
  Para aparecer certo nos orçamentos e recibos
  Como administrador
  Quero manter os dados da clínica

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/settings/clinic"

  @smoke
  Cenário: Tela carrega os dados atuais
    Então vejo o título "Dados da clínica"
    E vejo as seções "Identificação", "Contato" e "Endereço"
    E o campo "Nome fantasia" está preenchido com "Clínica Odontológica Demo"

  @escreve
  Cenário: Alterar e persistir os dados
    Quando preencho "Telefone" com "(11) 3333-4444"
    E preencho "Complemento" com "Sala <rodada>"
    E clico em "Salvar alterações"
    Então vejo a mensagem "Dados da clínica salvos"
    Quando recarrego a página
    Então o campo "Telefone" mostra "(11) 3333-4444"
    E o campo "Complemento" mostra "Sala <rodada>"

  Cenário: Documento inválido não salva
    Quando preencho o campo do documento com "11.111.111/1111-11"
    E clico em "Salvar alterações"
    Então vejo erro no campo do documento
    Quando recarrego a página
    Então o documento continua o mesmo de antes

  Cenário: CEP com formato errado
    Quando preencho "CEP" com "123"
    E clico em "Salvar alterações"
    Então vejo erro no campo "CEP"

# language: pt
@admin
Funcionalidade: Catálogo de procedimentos
  Para montar orçamentos com preços certos
  Como administrador
  Quero manter categorias e procedimentos

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/settings/procedures"

  @smoke
  Cenário: Lista o catálogo do seed
    Então vejo o título "Catálogo"
    E vejo procedimentos com categoria, duração e preço em "R$"

  Cenário: Buscar e filtrar
    Quando busco "Buscar por nome ou código" por "limpeza"
    Então todos os procedimentos listados contêm "limpeza" no nome ou no código
    Quando busco "Buscar por nome ou código" por "nao-existe-<rodada>"
    Então vejo "Nenhum procedimento encontrado"
    Quando limpo a busca
    E escolho uma categoria em "Filtrar por categoria"
    Então só vejo procedimentos dessa categoria

  @smoke @escreve
  Cenário: Cadastrar categoria e procedimento
    Quando clico em "Nova categoria"
    E abro "Nova" no modal "Categorias"
    E preencho "Nome" com "Categoria <rodada>"
    E clico em "Salvar"
    Então vejo a mensagem "Categoria cadastrada"
    Quando fecho o modal "Categorias"
    E abro o formulário "Novo procedimento"
    E preencho "Nome" com "Procedimento <rodada>"
    E escolho "Categoria <rodada>" em "Categoria"
    E preencho "Código" com "QA<rodada>"
    E preencho "Preço (R$)" com "1.234,56"
    E preencho "Duração (min)" com "45"
    E clico em "Salvar"
    Então vejo a mensagem "Procedimento cadastrado"
    E vejo "Procedimento <rodada>" com "Categoria <rodada>", "45 min" e "R$ 1.234,56"

  Cenário: Preço e nome obrigatórios
    Quando abro o formulário "Novo procedimento"
    E clico em "Salvar"
    Então vejo erro no campo "Nome"
    E o procedimento não é cadastrado

  @escreve
  Cenário: Editar procedimento
    Dado que cadastrei o procedimento "Editar <rodada>" com preço "100,00"
    Quando clico no botão "Editar Editar <rodada>"
    Então vejo o título "Editar procedimento"
    Quando preencho "Preço (R$)" com "200,00"
    E clico em "Salvar"
    Então vejo a mensagem "Procedimento atualizado"
    E vejo "Editar <rodada>" com "R$ 200,00"

  @escreve
  Cenário: Arquivar procedimento
    Dado que cadastrei o procedimento "Arquivar <rodada>" com preço "50,00"
    Quando clico no botão "Arquivar Arquivar <rodada>"
    Então vejo a confirmação "Arquivar Arquivar <rodada>?"
    Quando confirmo com "Arquivar"
    Então vejo a mensagem "Procedimento arquivado"
    E não vejo "Arquivar <rodada>" na lista

  @escreve
  Cenário: Renomear e arquivar categoria
    Dado que cadastrei a categoria "Cat <rodada>"
    Quando clico em "Nova categoria"
    E clico no botão "Editar Cat <rodada>"
    E preencho "Nome" com "Cat2 <rodada>"
    E clico em "Salvar"
    Então vejo a mensagem "Categoria atualizada"
    Quando clico no botão "Arquivar Cat2 <rodada>"
    Então vejo a mensagem "Categoria arquivada"
    E "Cat2 <rodada>" sai da lista de categorias

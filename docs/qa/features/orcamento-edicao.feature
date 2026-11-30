# language: pt
Funcionalidade: Alterações não salvas no editor de orçamento
  Para não perder itens que adicionei ou editei
  Como dentista ou administrador
  Quero que o orçamento em rascunho avise e salve antes de imprimir ou sair

  # Em rascunho, itens e dados só vão para a API ao salvar (JBK-158). Use um orçamento em
  # rascunho criado à mão (sem plano de tratamento); o seed traz três. Cenários @escreve
  # gravam no orçamento: rode-os em banco recém-semeado.

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"
    E abro um orçamento em rascunho criado à mão

  @smoke @admin
  Cenário: Sem alterações não há aviso
    Então não vejo o selo "Alterações não salvas"
    E o botão "Salvar" está desabilitado

  @admin
  Cenário: Editar o orçamento mostra o aviso
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    Então vejo o selo "Alterações não salvas" ao lado do botão "Salvar"
    E o botão "Salvar" está habilitado

  @smoke @admin @escreve
  Cenário: Imprimir salva antes de abrir a impressão
    Quando adiciono um item ao orçamento
    E clico em "Imprimir"
    Então vejo o aviso "Orçamento salvo"
    E a página de impressão abre com o item adicionado

  @admin
  Cenário: Imprimir com dado inválido não sai da página
    Quando mudo o "Desconto do orçamento (R$)" para um valor maior que o subtotal
    E clico em "Imprimir"
    Então continuo no editor do orçamento
    E o campo "Desconto do orçamento (R$)" mostra "Não pode ser maior que o subtotal"

  @admin
  Cenário: Sair com alterações pede confirmação
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico em "Orçamentos" para voltar
    Então vejo o modal "Alterações não salvas" com "Salvar e sair", "Sair sem salvar" e "Continuar editando"

  @admin
  Cenário: Continuar editando fica na página com as alterações
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico no nome do paciente
    E escolho "Continuar editando"
    Então continuo no editor do orçamento
    E o desconto ainda é "10,00"

  @admin
  Cenário: Sair sem salvar descarta as alterações
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico em "Orçamentos" no menu lateral
    E escolho "Sair sem salvar"
    Então estou na lista de orçamentos
    E ao abrir o mesmo orçamento o desconto não mudou

  @admin @escreve
  Cenário: Salvar e sair grava antes de sair
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico em "Orçamentos" para voltar
    E escolho "Salvar e sair"
    Então estou na lista de orçamentos
    E ao abrir o mesmo orçamento o desconto é "10,00"

  @admin
  Cenário: Salvar e depois sair não pede confirmação
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico em "Salvar"
    E clico em "Orçamentos" para voltar
    Então estou na lista de orçamentos sem ver o modal

  # JBK-168: apagar um item pede confirmação; só "Remover item" tira o item do formulário.
  @admin
  Cenário: Remover item pede confirmação antes de apagar
    Dado que o orçamento tem pelo menos dois itens
    Quando clico em "Remover item" no primeiro item
    Então vejo o modal "Remover item" citando o item, com "Remover item" e "Cancelar"
    E o item continua na lista e não vejo o selo "Alterações não salvas"

  @admin
  Cenário: Cancelar a remoção mantém o item intacto
    Dado que o orçamento tem pelo menos dois itens
    Quando clico em "Remover item" no primeiro item
    E escolho "Cancelar"
    Então o modal fecha
    E os itens, a ordem e o total são os mesmos de antes
    E não vejo o selo "Alterações não salvas"

  @admin
  Cenário: Confirmar a remoção tira o item e marca alterações
    Dado que o orçamento tem pelo menos dois itens
    Quando clico em "Remover item" no primeiro item
    E escolho "Remover item" no modal
    Então o item some da lista e o total é recalculado
    E vejo o selo "Alterações não salvas"

  # JBK-169: a troca direta de orçamento e o "Imprimir" como link real.
  @admin
  Cenário: Ir direto para outro orçamento com alterações pede confirmação
    Dado que abri outro orçamento em rascunho e depois este
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico em "Voltar" do navegador (ida direta /quotes/<este> → /quotes/<outro>)
    Então vejo o modal "Alterações não salvas"
    Quando escolho "Continuar editando"
    Então continuo no mesmo orçamento com o desconto "10,00"

  @admin
  Cenário: Clique do meio em "Imprimir" abre a versão salva em outra aba
    Quando mudo o "Desconto do orçamento (R$)" para "10,00"
    E clico com o botão do meio (ou Ctrl/Cmd+clique) em "Imprimir"
    Então a impressão abre em outra aba com a versão salva
    E vejo o aviso "A impressão mostra a versão salva"
    E nesta aba o orçamento continua com "Alterações não salvas"

  @reception
  Cenário: Orçamento só para leitura não avisa
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando abro um orçamento em rascunho criado à mão
    E clico em "Imprimir"
    Então a página de impressão abre sem modal de confirmação

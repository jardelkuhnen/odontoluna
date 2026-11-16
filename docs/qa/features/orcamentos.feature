# language: pt
Funcionalidade: Parcelas do orçamento
  Para combinar com o paciente como o orçamento aceito será pago
  Como administrador ou recepção
  Quero parcelar o orçamento, ajustar as parcelas e receber a parcela em aberto mais antiga

  # O seed parcela o orçamento aceito de "Fernanda Lima Ribeiro": 6 parcelas mensais no
  # boleto, as três primeiras quitadas e a quarta paga em parte (metade do total já paga). Os
  # orçamentos dos planos de ortodontia de "Carlos Eduardo Pereira" (5 parcelas) e "Camila
  # Rodrigues Dias" (2 parcelas) também vêm parcelados. Os orçamentos aceitos de
  # "João Pedro Santos" (quitado) e "Luciana Ferreira Gomes" (em aberto) ficam sem parcelas.
  # Os vencimentos do seed são relativos ao dia em que ele rodou: os cenários conferem
  # situação e valores, não datas fixas. Cenários que gravam parcelas ou pagamentos
  # (@escreve) usam o orçamento de "Luciana Ferreira Gomes" e voltam o parcelamento ao fim
  # só pela própria tela; rode-os em banco recém-semeado.

  Contexto:
    Dado que entrei como "recepcao@demo.odontoluna.dev"

  @smoke @reception
  Cenário: Card "Parcelas" com parcelas
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    Então o card "Parcelas" aparece entre "Itens" e "Dados do orçamento"
    E o subtítulo do card mostra "6 parcelas" e o valor em aberto
    E a lista tem as colunas "Parcela", "Vencimento", "Forma", "Valor", "Situação" e "Ação"
    E a primeira linha mostra "1 de 6", a forma "Boleto" e o selo "Recebida"
    E vejo o botão "Editar parcelas"

  @reception
  Cenário: "Receber" só na parcela em aberto mais antiga
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    Então só uma linha do card "Parcelas" tem o botão "Receber"
    E essa linha é a primeira que não está "Recebida"
    E as parcelas "Recebida" não têm botão

  @reception
  Cenário: Selos de situação das parcelas em aberto
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    Então a parcela vencida mostra o selo "Vencida há" seguido dos dias de atraso
    E as parcelas a vencer mostram o selo "Em" seguido dos dias até o vencimento

  @reception
  Cenário: Card sem parcelas e com saldo a receber
    Quando abro o orçamento aceito de "Luciana Ferreira Gomes"
    Então o card "Parcelas" mostra "Este orçamento ainda não tem parcelas."
    E o texto cita o saldo e diz que ele aparece no Financeiro como uma única conta
    E vejo o botão "Parcelar orçamento"
    E não vejo o botão "Editar parcelas"

  @reception
  Cenário: Card sem parcelas e quitado
    Quando abro o orçamento aceito de "João Pedro Santos"
    Então o card "Parcelas" mostra "Este orçamento não tem parcelas e já está quitado."
    E não vejo o botão "Parcelar orçamento"

  @reception
  Cenário: Orçamento que não foi aceito não mostra o card
    Quando abro um orçamento em rascunho, apresentado ou recusado
    Então não vejo o card "Parcelas"

  @dentist
  Cenário: Dentista vê as parcelas sem botões
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    Então vejo o card "Parcelas" com as parcelas
    E não vejo os botões "Editar parcelas" e "Receber"
    Quando abro o orçamento aceito de "Luciana Ferreira Gomes"
    Então não vejo o botão "Parcelar orçamento"

  @admin
  Cenário: Administrador vê os botões
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    Então vejo os botões "Editar parcelas" e "Receber"

  @smoke @reception
  Cenário: Modal "Parcelar orçamento" começa à vista
    Quando abro o orçamento aceito de "Luciana Ferreira Gomes"
    E clico em "Parcelar orçamento"
    Então vejo o título "Parcelar orçamento"
    E vejo "Orçamento" com o número e o nome "Luciana Ferreira Gomes"
    E vejo "Total do orçamento" e "Já recebido"
    E o campo "Parcelas" está em "À vista"
    E o campo "Primeiro vencimento" está com a data de hoje
    E o campo "Forma de pagamento" está em "Boleto"
    E vejo uma linha de parcela
    E vejo "Igual ao total do orçamento"

  @reception
  Cenário: Gerador divide em centavos e manda a sobra para a última parcela
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "3x" em "Parcelas"
    Então vejo três linhas de parcela
    E o valor das duas primeiras é igual e o da terceira é igual ou até 2 centavos maior
    E vejo "Igual ao total do orçamento"
    # Orçamento de R$ 1.000,00 em 3x: 333,33, 333,33 e 333,34 (coberto em teste de unidade).

  @reception
  Cenário: Vencimentos mensais no mesmo dia, limitados ao fim do mês
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "3x" em "Parcelas"
    E preencho "Primeiro vencimento" com 31/01 de um ano futuro
    Então a parcela 1 vence em 31/01
    E a parcela 2 vence em 28/02 (ou 29/02, em ano bissexto)
    E a parcela 3 vence em 31/03

  @reception
  Cenário: Mudar um campo do gerador recalcula as linhas
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "2x" em "Parcelas"
    E altero o "Valor da parcela 1"
    E escolho "3x" em "Parcelas"
    Então vejo três linhas de parcela com os valores recalculados
    Quando escolho "PIX" em "Forma de pagamento"
    Então as três linhas ficam com a forma "PIX"

  @reception
  Cenário: Soma diferente do total desabilita o botão
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "2x" em "Parcelas"
    E diminuo em R$ 50,00 o "Valor da parcela 1"
    Então vejo "Faltam R$ 50,00 para o total"
    E o botão "Salvar parcelas" está desabilitado
    Quando aumento em R$ 100,00 o "Valor da parcela 1"
    Então vejo "Passou R$ 50,00 do total"
    E o botão "Salvar parcelas" está desabilitado
    Quando diminuo em R$ 50,00 o "Valor da parcela 1"
    Então vejo "Igual ao total do orçamento"
    E o botão "Salvar parcelas" está habilitado

  @reception
  Cenário: Cada campo das linhas tem rótulo acessível
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "2x" em "Parcelas"
    Então existem os campos "Vencimento da parcela 1", "Valor da parcela 1" e "Forma de pagamento da parcela 1"
    E existem os campos "Vencimento da parcela 2", "Valor da parcela 2" e "Forma de pagamento da parcela 2"

  @reception
  Cenário: Vencimento vazio ou fora de ordem é recusado
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "3x" em "Parcelas"
    E limpo o "Vencimento da parcela 1"
    E clico em "Salvar parcelas"
    Então vejo "Campo obrigatório" abaixo da parcela 1
    E o modal continua aberto
    Quando preencho o "Vencimento da parcela 1" com uma data válida
    E preencho o "Vencimento da parcela 2" com uma data anterior à da parcela 1
    E clico em "Salvar parcelas"
    Então vejo "Não pode ser anterior ao vencimento da parcela anterior" abaixo da parcela 2
    E o modal continua aberto

  @reception @escreve
  Cenário: Parcelar o orçamento atualiza o card
    Dado que o modal "Parcelar orçamento" do orçamento de "Luciana Ferreira Gomes" está aberto
    Quando escolho "3x" em "Parcelas"
    E clico em "Salvar parcelas"
    Então vejo a mensagem "Parcelas salvas"
    E o modal fecha
    E o card "Parcelas" mostra o subtítulo "3 parcelas" e o valor em aberto
    E o botão do cabeçalho do card passa a ser "Editar parcelas"
    E o card "Pagamentos" continua mostrando o mesmo saldo devedor

  @reception @escreve
  Cenário: Editar parcelas mostra o que já foi recebido
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    E clico em "Editar parcelas"
    Então vejo o título "Editar parcelas"
    E "Já recebido" mostra o valor pago do orçamento
    E as linhas trazem as 6 parcelas do orçamento
    Quando clico em "Cancelar"
    Então o modal fecha
    E o card "Parcelas" não mudou

  @reception @escreve
  Cenário: Receber a parcela abre o recebimento com o valor da parcela
    Quando abro o orçamento aceito de "Fernanda Lima Ribeiro"
    E clico em "Receber" na parcela em aberto mais antiga
    Então vejo o título "Registrar recebimento"
    E o resumo mostra "Fernanda Lima Ribeiro" e a origem "Orçamento #0001 · parcela 4 de 6" (no seed)
    E o valor já vem preenchido com o valor em aberto da parcela (R$ 1.133,32 no seed)
    E a forma de pagamento já vem em "Boleto"
    Quando clico em "Registrar" no modal
    Então vejo a mensagem "Recebimento registrado"
    E essa parcela mostra o selo "Recebida"
    E o botão "Receber" passa para a próxima parcela em aberto
    E o card "Pagamentos" mostra o novo pagamento

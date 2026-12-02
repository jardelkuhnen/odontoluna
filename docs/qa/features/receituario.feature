# language: pt
Funcionalidade: Emitir documento clínico: receituário simples
  Para prescrever sem papel e manter o histórico na ficha
  Como dentista (ou administrador da clínica)
  Quero emitir a receita em PDF a partir da ficha do paciente

  # Seed demo: dentista@demo.odontoluna.dev é "Mariana Costa Oliveira" (CRO-SP 48123).
  # Paciente de exemplo: "Ana Beatriz Martins". A receita emitida fica na aba
  # "Documentos" como documento "Emitido" (imutável; nunca é excluído).

  @dentist @escreve @smoke
  Cenário: Dentista emite um receituário simples com atalhos e item livre
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E abri a aba "Documentos" da ficha de "Ana Beatriz Martins"
    Quando clico em "Emitir documento" e escolho "Nova Receita"
    Então vejo o modal "Nova Receita" com os atalhos "Amoxicilina 500 mg", "Ibuprofeno 600 mg" e "Clorexidina 0,12%"
    Quando clico no atalho "Amoxicilina 500 mg"
    Então o item 1 vem com "Amoxicilina", "500 mg" e "21 cápsulas"
    Quando clico em "Adicionar item livre"
    E preencho o item 2 com "Dipirona sódica", "500 mg" e "10 comprimidos"
    E preencho as observações com "Evitar bebida alcoólica."
    E clico em "Emitir receita"
    Então vejo "Receita emitida. O PDF já está nos documentos do paciente."
    Quando clico em "Ver PDF para imprimir"
    Então o PDF abre em outra aba
    Quando fecho o modal
    Então a lista de documentos mostra "Receituário simples" com o selo "Emitido" e "emitido por Mariana Costa Oliveira"
    E o documento não tem o botão de excluir

  @admin @escreve
  Cenário: Administrador emite escolhendo o dentista
    Dado que entrei como "admin@demo.odontoluna.dev"
    E abri a aba "Documentos" da ficha de "Ana Beatriz Martins"
    Quando clico em "Emitir documento" e escolho "Nova Receita"
    Então vejo o campo "Dentista emissor"
    Quando clico no atalho "Ibuprofeno 600 mg"
    E clico em "Emitir receita"
    Então vejo "Escolha o dentista emissor"
    Quando escolho "Mariana Costa Oliveira · CRO-SP 48123" em "Dentista emissor"
    E clico em "Emitir receita"
    Então vejo "Receita emitida"
    E a lista de documentos mostra "emitido por Ricardo Almeida Souza"

  @dentist
  Cenário: Campos obrigatórios e limite de itens
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E abri o modal "Nova Receita" da ficha de "Ana Beatriz Martins"
    Quando clico em "Emitir receita" sem preencher nada
    Então vejo "Campo obrigatório" em "Medicamento", "Concentração" e "Quantidade"
    E nenhuma receita é emitida
    Quando removo o item 1 e clico em "Emitir receita"
    Então vejo "Informe ao menos um medicamento"

  @dentist
  Cenário: Dentista sem CRO cadastrado não gera PDF incompleto
    Dado que o cadastro do dentista "Mariana Costa Oliveira" está sem CRO
    E que entrei como "dentista@demo.odontoluna.dev"
    E abri o modal "Nova Receita" da ficha de "Ana Beatriz Martins"
    Quando clico no atalho "Dipirona 500 mg" e em "Emitir receita"
    Então vejo "O dentista não tem CRO cadastrado. Cadastre o CRO em Equipe antes de emitir."
    E a lista de documentos continua sem a receita

  @reception
  Cenário: Recepção não emite receita nem vê receitas emitidas
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando abro a aba "Documentos" da ficha de "Ana Beatriz Martins"
    Então não vejo o botão "Emitir documento"
    E o filtro de categorias não tem "Emitido"
    E nenhum documento "Receituário simples" aparece na lista

  @isolamento
  Cenário: Receita de uma clínica não aparece em outra
    Dado que uma receita foi emitida na clínica A
    Quando o usuário da clínica B tenta emitir receita para um paciente da clínica A
    Então a resposta é 404
    E tentar baixar o PDF da receita da clínica A também responde 404

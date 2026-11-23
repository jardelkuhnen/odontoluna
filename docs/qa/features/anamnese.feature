# language: pt
Funcionalidade: Anamnese, alertas clínicos e responsável legal
  Para atender com segurança
  Como equipe da clínica
  Quero ver os alertas clínicos do paciente na ficha e na consulta,
  e registrar o responsável legal de menores

  # Seed demo: Gustavo (crítico + atenção), Patrícia (só atenção),
  # Ana Beatriz (anamnese sem alerta), Fernanda (sem anamnese),
  # Sofia e Camila (menores com responsável), Carlos (alergia a penicilina).

  @dentist @smoke
  Cenário: Alerta crítico e de atenção no topo da ficha
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Quando abro a ficha de "Gustavo Henrique Teixeira"
    Então logo abaixo do cabeçalho vejo a faixa crítica com "Alergia:", "Látex" e "Dipirona"
    E a faixa crítica tem ícone, borda vermelha e os chips "Cardiopatia", "Usa anticoagulante" e "ASA III"
    E vejo "Alerta: Suspender varfarina só com orientação do cardiologista."
    E abaixo vejo a faixa de atenção com "Diabetes"
    Quando clico em "Ver anamnese"
    Então a página rola até o cartão "Anamnese"

  @dentist
  Cenário: Só atenção, sem alerta e sem anamnese
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Quando abro a ficha de "Patrícia Alves Barbosa"
    Então vejo só a faixa de atenção com "Gestante" e "ASA II"
    Quando abro a ficha de "Ana Beatriz Martins"
    Então vejo "Sem alertas clínicos · anamnese atualizada em"
    Quando abro a ficha de "Fernanda Lima Ribeiro"
    Então vejo "Anamnese não preenchida" com o botão "Preencher"

  @dentist @escreve
  Cenário: Editar a anamnese com prévia do alerta
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E abri a ficha de "Fernanda Lima Ribeiro"
    Quando clico em "Preencher anamnese"
    Então vejo "Como o alerta vai aparecer" com "Sem alertas clínicos"
    Quando marco a alergia "Penicilina" e a condição "Usa bisfosfonato"
    Então a prévia mostra "Alergia: Penicilina" e "Usa bisfosfonato"
    Quando escolho "ASA II" e clico em "Salvar anamnese"
    Então vejo a mensagem "Anamnese salva"
    E o topo da ficha mostra a faixa crítica com "Alergia: Penicilina" e a de atenção com "ASA II"

  @reception
  Cenário: Recepção vê a anamnese só para leitura
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando abro a ficha de "Gustavo Henrique Teixeira"
    Então vejo a faixa crítica
    E o cartão "Anamnese" mostra "Somente leitura" e não tem o botão "Editar anamnese"
    Quando abro a ficha de "Fernanda Lima Ribeiro"
    Então vejo "Anamnese não preenchida" sem o botão "Preencher"

  @dentist
  Cenário: Alerta dentro da consulta na agenda
    Dado que entrei como "dentista@demo.odontoluna.dev"
    Quando abro na agenda uma consulta de "Carlos Eduardo Pereira"
    Então no modal da consulta, abaixo do nome do paciente, vejo "Alergia: Penicilina"
    E o link "Ver anamnese" leva para a ficha do paciente

  @reception
  Cenário: Responsável legal destacado para menor
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando abro a ficha de "Sofia Mendes Carvalho"
    Então o cartão "Dados pessoais" mostra "Responsável legal · paciente menor de 18 anos" em destaque
    E vejo "André Mendes Carvalho · Pai" e o CPF formatado do responsável
    E o cartão "Contato" mostra o contato de emergência "Helena Mendes Carvalho"

  @reception @escreve
  Cenário: Menor sem responsável não é salvo
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E abri a ficha de "Sofia Mendes Carvalho"
    Quando clico em "Editar"
    Então a seção "Responsável legal" está destacada com "Paciente menor de 18 anos"
    Quando apago o nome, o CPF e o telefone do responsável e clico em "Salvar"
    Então vejo "Obrigatório para paciente menor de 18 anos" no campo "Nome do responsável"
    E vejo "Informe o CPF ou o telefone do responsável" no campo "CPF do responsável"

# language: pt
@isolamento
Funcionalidade: Isolamento entre clínicas
  Para que nenhuma clínica veja dados de outra (AGENTS.md §6)
  Como plataforma SaaS
  Quero que cada clínica enxergue só os próprios dados

  Contexto:
    # Clínica B: criada pelo cadastro com confirmação no mailpit, como em
    # cadastro-clinica.feature "Cadastro completo com confirmação de e-mail".
    Dado que existe a clínica "Clínica B <rodada>" com o admin "b-<rodada>@qa.odontoluna.dev"
    E que anotei, entrando como "admin@demo.odontoluna.dev", o endereço da ficha de "Ana Beatriz Martins" e o nome de uma sala, de um membro e de um procedimento da demo

  @smoke @email
  Cenário: Clínica nova começa vazia
    Dado que entrei como "b-<rodada>@qa.odontoluna.dev"
    Quando acesso "/patients"
    Então vejo "Nenhum paciente cadastrado"
    Quando busco "Buscar por nome, CPF ou telefone" por "Ana Beatriz"
    Então vejo "Nenhum paciente encontrado"
    Quando acesso "/agenda"
    Então não vejo nenhuma consulta da demo
    Quando acesso "/settings/team"
    Então vejo só "Dono <rodada>"
    Quando acesso "/settings/rooms"
    Então não vejo as salas da demo

  @smoke @email
  Cenário: Endereço direto da ficha de outra clínica
    Dado que entrei como "b-<rodada>@qa.odontoluna.dev"
    Quando acesso o endereço anotado da ficha de "Ana Beatriz Martins"
    Então vejo "Paciente não encontrado"
    E vejo "O paciente não existe ou não pertence a esta clínica."
    E nenhum dado da paciente aparece na tela

  @email @escreve
  Cenário: Dados da clínica B não aparecem na demo
    Dado que entrei como "b-<rodada>@qa.odontoluna.dev"
    E cadastrei o paciente "Paciente B <rodada>"
    Quando saio e entro como "admin@demo.odontoluna.dev"
    E busco em "/patients" por "Paciente B <rodada>"
    Então vejo "Nenhum paciente encontrado"
    E o filtro "Arquivados" também não mostra "Paciente B <rodada>"

  @email
  Cenário: Catálogo padrão próprio
    Dado que entrei como "b-<rodada>@qa.odontoluna.dev"
    Quando acesso "/settings/procedures"
    Então vejo o catálogo padrão criado no cadastro
    E não vejo procedimentos criados pela demo em rodadas de QA

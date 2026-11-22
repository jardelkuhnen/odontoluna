# language: pt
@reception
Funcionalidade: Agenda
  Para organizar o dia da clínica
  Como recepção
  Quero ver, marcar, mover e acompanhar as consultas

  Contexto:
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E que estou na página "/agenda"

  @smoke
  Cenário: Semana do seed com as consultas do seed
    Então vejo o título "Agenda"
    E a visão "Semana" está selecionada
    Quando vou para a semana do seed
    Então vejo consultas de segunda a quinta
    # O bloco "Agendada" não tem ícone; o status fica no nome acessível.
    E o nome acessível de cada bloco tem um status de consulta ("Agendada", "Confirmada", "Na clínica", "Em atendimento", "Concluída" ou "Faltou")

  Cenário: Navegar entre semanas e dias
    Quando clico no botão "Próxima semana"
    Então o título da agenda mostra a semana seguinte
    E a URL tem a data da semana seguinte
    Quando clico em "Hoje"
    Então volto à semana atual
    Quando escolho a visão "Dia"
    Então vejo uma coluna por dentista ativo
    Quando clico no botão "Próximo dia"
    Então o título mostra o dia seguinte
    Quando clico no botão "Dia anterior"
    Então o título mostra o dia de hoje

  Cenário: Filtros ficam na URL
    Quando escolho "Consultório 1" em "Filtrar por sala"
    Então só vejo consultas do "Consultório 1"
    E a URL tem "room="
    Quando recarrego a página
    Então o filtro "Filtrar por sala" continua em "Consultório 1"
    Quando escolho "Mariana Costa Oliveira" em "Filtrar por dentista"
    Então só vejo consultas da dentista "Mariana Costa Oliveira"

  @smoke @escreve
  Cenário: Marcar consulta para paciente existente
    Quando clico em um horário livre da próxima semana dentro do horário de funcionamento
    Então vejo o modal "Nova consulta"
    Quando escolho "Ana Beatriz Martins" em "Paciente"
    E escolho "Consultório 1" em "Sala"
    E escolho "Mariana Costa Oliveira" em "Dentista"
    E preencho "Motivo" com "Retorno <rodada>"
    E clico em "Salvar"
    Então vejo a mensagem "Consulta agendada"
    E vejo o bloco da consulta no horário escolhido com o status "Agendada"

  @escreve
  Cenário: Marcar consulta cadastrando paciente rápido
    Quando clico em um horário livre da próxima semana dentro do horário de funcionamento
    E clico em "Cadastrar novo paciente"
    E preencho "Nome completo" com "Rápido <rodada>"
    E preencho "Telefone" com "(11) 91234-5678"
    E clico em "Cadastrar paciente"
    Então o campo "Paciente" mostra "Rápido <rodada>"
    Quando escolho a sala e o dentista
    E clico em "Salvar"
    Então vejo a mensagem "Consulta agendada"
    Quando acesso "/patients" e busco por "Rápido <rodada>"
    Então vejo "Rápido <rodada>" na lista

  Cenário: Voltar da criação rápida para a busca
    Quando clico em um horário livre da próxima semana
    E clico em "Cadastrar novo paciente"
    E clico em "Voltar à busca"
    Então vejo de novo o campo de busca de "Paciente"

  Cenário: Campos obrigatórios da consulta
    Quando clico em um horário livre da próxima semana
    E clico em "Salvar" sem escolher paciente
    Então vejo erro no campo "Paciente"
    E o modal continua aberto

  Cenário: Conflito de horário
    Dado que existe uma consulta "Agendada" ou "Confirmada" na semana do seed
    Quando marco outra consulta no mesmo dia, horário, sala e dentista
    E clico em "Salvar"
    Então vejo o aviso de horário ocupado com "Ocupado por:"
    E a consulta não é criada

  @escreve
  Cenário: Editar horário da consulta
    Dado que marquei uma consulta "Editar <rodada>" na próxima semana às 09:00
    Quando abro a consulta
    Então vejo o modal "Consulta" com o status "Agendada"
    Quando altero "Início" para "10:00" e "Término" para "10:30"
    E clico em "Salvar"
    Então vejo a mensagem "Consulta atualizada"
    E o bloco aparece às 10:00

  @escreve
  Cenário: Mover a consulta arrastando o bloco
    Dado que marquei uma consulta "Arrastar <rodada>" na próxima semana às 09:00
    Quando arrasto o bloco para as 11:00 do mesmo dia
    Então o bloco aparece às 11:00
    Quando recarrego a página
    Então o bloco continua às 11:00

  @smoke @escreve
  Esquema do Cenário: Avançar o atendimento
    Dado que marquei uma consulta "Fluxo <rodada>" na próxima semana
    Quando abro a consulta
    E clico em sequência em <passos>
    Então a consulta fica com o status "<final>"
    E o bloco na agenda mostra "<final>"

    Exemplos:
      | passos                                                                 | final          |
      | "Confirmar"                                                            | Confirmada     |
      | "Confirmar", "Paciente chegou"                                         | Na clínica     |
      | "Paciente chegou", "Iniciar atendimento"                               | Em atendimento |
      | "Confirmar", "Paciente chegou", "Iniciar atendimento", "Concluir"      | Concluída      |
      | "Marcar falta"                                                         | Faltou         |
      | "Confirmar", "Marcar falta"                                            | Faltou         |

  Esquema do Cenário: Ações oferecidas em cada status
    Dado que existe uma consulta com status "<status>"
    Quando abro a consulta
    Então vejo só os botões de status <botoes>

    Exemplos:
      | status         | botoes                                          |
      | Agendada       | "Confirmar", "Paciente chegou", "Marcar falta"  |
      | Confirmada     | "Paciente chegou", "Marcar falta"               |
      | Na clínica     | "Iniciar atendimento"                           |
      | Em atendimento | "Concluir"                                      |

  @escreve
  Cenário: Cancelar com motivo
    Dado que marquei uma consulta "Cancelar <rodada>" na próxima semana
    Quando abro a consulta
    E clico em "Cancelar consulta"
    Então vejo "Cancelar a consulta libera o horário. Esta ação não pode ser desfeita."
    Quando preencho "Motivo do cancelamento" com "Paciente viajou <rodada>"
    E clico em "Confirmar cancelamento"
    Então vejo a mensagem "Consulta cancelada"
    E a consulta sai da grade
    E o horário fica livre para outra consulta

  # Canceladas saem da grade (ver "Cancelar com motivo"), por isso não entram aqui.
  Esquema do Cenário: Consulta em estado final não muda
    Dado que existe uma consulta com status "<status>" (do seed ou criada pelo cenário)
    Quando abro a consulta
    Então vejo "Consulta concluída, cancelada ou com falta não pode ser alterada."
    E não vejo botões de status nem "Cancelar consulta"
    E os campos de data, horário, sala e dentista estão bloqueados
    E o bloco não pode ser arrastado

    Exemplos:
      | status    |
      | Concluída |
      | Faltou    |

  Cenário: Abrir a ficha do paciente pela consulta
    Quando abro uma consulta da semana do seed
    E clico em "Abrir ficha"
    Então estou na ficha do paciente da consulta

  Cenário: Abrir a consulta direto pela URL
    Quando abro uma consulta da semana do seed
    E guardo o id da consulta e fecho o modal
    E vou para a semana seguinte
    E acesso "/agenda?appointment=<id guardado>"
    Então a agenda vai para a semana da consulta
    E o modal da consulta abre com o paciente dela
    Quando fecho o modal
    Então a URL não tem mais o parâmetro "appointment"

  # JBK-169: visão, dia e filtros não tiram a consulta aberta da URL.
  Cenário: Mudar a visão com a consulta aberta pela URL
    Quando acesso "/agenda?appointment=<id de uma consulta da semana do seed>"
    E o modal da consulta abre
    E mudo a visão para "Dia" ou o filtro de sala
    Então a URL ainda tem o parâmetro "appointment"
    E o modal continua aberto

  Cenário: Consulta inexistente pela URL
    Quando acesso "/agenda?appointment=00000000-0000-0000-0000-000000000000"
    Então vejo o aviso "Consulta não encontrada"
    E nenhum modal abre
    E a URL não tem mais o parâmetro "appointment"

  @dentist
  Cenário: Odontograma da consulta mantém o vínculo e volta para a consulta
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E que estou na página "/agenda"
    Quando abro uma consulta da semana do seed que não está concluída
    E clico em "Abrir odontograma"
    Então estou na aba "Odontograma" da ficha com o parâmetro "appointment" da consulta
    E vejo o aviso "As alterações feitas aqui ficam registradas na consulta de origem."
    Quando clico na aba "Resumo"
    E clico na aba "Odontograma"
    Então a URL ainda tem o parâmetro "appointment" da consulta
    Quando clico em "Voltar para a consulta"
    Então estou na agenda com o modal da mesma consulta aberto

  @dentist
  Cenário: Voltar do cabeçalho da ficha aberta pela consulta
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E que estou na ficha de um paciente com "?appointment=<id de uma consulta>"
    Então o botão de voltar do cabeçalho se chama "Voltar para a consulta"
    Quando clico nele
    Então estou na agenda com o modal da consulta aberto

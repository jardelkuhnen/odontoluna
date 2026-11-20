# language: pt
Funcionalidade: Acesso por papel
  Para que cada pessoa veja só o que lhe cabe (AGENTS.md §7)
  Como clínica
  Quero que menus, telas e botões respeitem o papel do usuário

  Esquema do Cenário: Menu lateral por papel
    Dado que entrei como "<email>"
    Então o menu mostra "Início", "Agenda", "Pacientes" e "Catálogo"
    E o menu mostra os grupos <grupos>
    E o menu <configuracoes> "Configurações"
    E o rodapé do menu mostra o papel "<rotulo>"

    Exemplos:
      | email                         | grupos                                  | configuracoes | rotulo        |
      | admin@demo.odontoluna.dev     | "Atendimento", "Financeiro" e "Clínica" | mostra        | Administrador |
      | dentista@demo.odontoluna.dev  | "Atendimento" e "Clínica"               | não mostra    | Dentista      |
      | recepcao@demo.odontoluna.dev  | "Atendimento", "Financeiro" e "Clínica" | não mostra    | Recepção      |

  @smoke
  Esquema do Cenário: Telas de configuração só para admin
    Dado que entrei como "<email>"
    Quando acesso "<pagina>"
    Então estou na página "/"

    Exemplos:
      | email                         | pagina             |
      | dentista@demo.odontoluna.dev  | /settings          |
      | dentista@demo.odontoluna.dev  | /settings/team     |
      | dentista@demo.odontoluna.dev  | /settings/clinic   |
      | recepcao@demo.odontoluna.dev  | /settings/rooms    |
      | recepcao@demo.odontoluna.dev  | /settings/hours    |
      | recepcao@demo.odontoluna.dev  | /settings/team     |

  @admin
  Cenário: Admin acessa todas as configurações
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/settings"
    Então vejo os cartões "Dados da clínica", "Equipe", "Salas", "Catálogo" e "Horário de funcionamento"

  Esquema do Cenário: Catálogo só leitura fora do admin
    Dado que entrei como "<email>"
    Quando acesso "/settings/procedures"
    Então vejo o título "Catálogo"
    E vejo a lista de procedimentos
    E <botoes> os botões "Novo procedimento" e "Categorias"
    E <botoes> os botões de editar e arquivar em cada procedimento

    Exemplos:
      | email                         | botoes     |
      | admin@demo.odontoluna.dev     | vejo       |
      | dentista@demo.odontoluna.dev  | não vejo   |
      | recepcao@demo.odontoluna.dev  | não vejo   |

  Esquema do Cenário: Nota da visita só para admin e dentista
    Dado que entrei como "<email>"
    Quando abro na agenda uma consulta "Concluída" do seed
    Então <nota> o painel "Nota da visita"
    Quando abro a ficha do paciente dessa consulta
    Então <nota> o cartão "Notas"

    Exemplos:
      | email                         | nota     |
      | admin@demo.odontoluna.dev     | vejo     |
      | dentista@demo.odontoluna.dev  | vejo     |
      | recepcao@demo.odontoluna.dev  | não vejo |

  @reception
  Cenário: Recepção trabalha com pacientes e agenda
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando acesso "/patients"
    Então vejo o botão "Novo paciente"
    Quando acesso "/agenda"
    Então vejo a grade da agenda com as consultas da semana do seed

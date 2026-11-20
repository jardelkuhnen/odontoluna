# language: pt
@reception
Funcionalidade: Busca global (paleta de comandos)
  Para achar um paciente ou abrir uma tela sem trocar de página
  Como recepção
  Quero uma busca aberta por teclado em qualquer tela

  Contexto:
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E que estou na página "/"

  @smoke
  Esquema do Cenário: Atalho abre e Esc fecha a paleta
    Quando pressiono "<atalho>"
    Então vejo a paleta "Busca global" com o campo de busca focado
    Quando pressiono "Escape"
    Então não vejo a paleta "Busca global"

    Exemplos:
      | atalho    |
      | Meta+K    |
      | Control+K |

  @smoke
  Esquema do Cenário: Buscar paciente por nome ou CPF
    Quando pressiono "Control+K"
    E digito "<termo>" na busca global
    Então vejo "Ana Beatriz Martins" nos resultados
    E o resultado mostra o CPF mascarado no formato "***.000.000-**"
    E o resultado não mostra o telefone nem o CPF completo
    Quando pressiono "Enter"
    Então estou na ficha de "Ana Beatriz Martins"

    Exemplos:
      | termo   |
      | Beatriz |
      | Ana Bea |
      | 456.789 |

  Cenário: Termo sem resultado mostra o estado vazio
    Quando pressiono "Control+K"
    E digito "zzzzzzzz" na busca global
    Então vejo "Nenhum resultado" na paleta

  Esquema do Cenário: Ações levam ao fluxo de criação
    Quando pressiono "Control+K"
    E digito "<acao>" na busca global
    E pressiono "Enter"
    Então estou na página "<pagina>"
    E vejo o formulário "<formulario>" aberto

    Exemplos:
      | acao          | pagina    | formulario       |
      | Nova consulta | /agenda   | Nova consulta    |
      | Novo paciente | /patients | Novo paciente    |

  Esquema do Cenário: A paleta só mostra as telas que o papel pode abrir
    Dado que entrei como "<email>"
    Quando pressiono "Control+K"
    Então a paleta <configuracoes> "Configurações"
    E a paleta <financeiro> "Financeiro"

    Exemplos:
      | email                         | configuracoes | financeiro |
      | admin@demo.odontoluna.dev     | mostra        | mostra     |
      | recepcao@demo.odontoluna.dev  | não mostra    | mostra     |
      | dentista@demo.odontoluna.dev  | não mostra    | não mostra |

  @admin
  Esquema do Cenário: Toda tela abre pela paleta, inclusive as que o menu não lista
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando pressiono "Control+K"
    E digito "<termo>" na busca global
    E pressiono "Enter"
    Então estou na página "<pagina>"

    Exemplos:
      | termo                    | pagina                 |
      | Equipe                   | /settings/team         |
      | Salas                    | /settings/rooms        |
      | Horário de funcionamento | /settings/hours        |
      | Contas a pagar           | /finance/payables      |
      | Contas a receber         | /finance/receivables   |

  Esquema do Cenário: O atalho abre a paleta em qualquer tela logada
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E que estou na página "<pagina>"
    Quando pressiono "Control+K"
    Então vejo a paleta "Busca global" com o campo de busca focado

    Exemplos:
      | pagina        |
      | /agenda       |
      | /patients     |
      | /quotes       |
      | /inventory    |
      | /finance      |

  @admin
  Cenário: Configurações informa o atalho da busca global
    Dado que entrei como "admin@demo.odontoluna.dev"
    Quando acesso "/settings"
    Então vejo "Atalhos de teclado: ⌘K (Mac) ou Ctrl+K (Windows) abre a busca global."

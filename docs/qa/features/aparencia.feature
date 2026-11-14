# language: pt
Funcionalidade: Aparência e navegação
  Para usar o sistema em qualquer tela
  Como membro da equipe
  Quero menu responsivo, modo escuro e densidade ajustável

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"

  @smoke
  Cenário: Menu no celular
    Dado que a janela tem 390×844
    Quando acesso "/"
    Então o menu lateral está escondido
    Quando clico no botão "Abrir menu"
    Então vejo o menu com "Agenda" e "Pacientes"
    Quando clico em "Pacientes"
    Então estou na página "/patients"
    E o menu fecha
    E a página não tem rolagem horizontal

  Cenário: Recolher a barra lateral no desktop
    Dado que a janela tem 1440×900
    Quando clico no botão "Alternar barra lateral"
    Então o menu mostra só ícones
    E cada ícone tem o nome da área como dica
    Quando clico no botão "Alternar barra lateral"
    Então o menu mostra os nomes de novo

  Cenário: Item ativo do menu
    Quando acesso "/agenda"
    Então o item "Agenda" do menu está destacado

  Esquema do Cenário: Modo escuro nas telas principais
    Dado que o modo de cor é "dark"
    Quando acesso "<pagina>"
    Então a página usa o tema escuro
    E os textos são legíveis

    Exemplos:
      | pagina           |
      | /                |
      | /patients        |
      | /agenda          |
      | /settings/clinic |

  Cenário: Densidade compacta persiste
    Quando acesso "/agenda"
    E clico no botão "Visão compacta"
    Então a página fica na densidade compacta
    Quando recarrego a página
    Então continua na densidade compacta

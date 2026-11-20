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
    E a barra inferior mostra "Agenda", "Pacientes", "Orçamentos", "Contas" e "Menu"
    Quando clico em "Pacientes" na barra inferior
    Então estou na página "/patients"
    E o item "Pacientes" da barra inferior está destacado
    E a página não tem rolagem horizontal

  Cenário: Gaveta do menu no celular
    Dado que a janela tem 390×844
    Quando acesso "/agenda"
    E clico em "Menu" na barra inferior
    Então vejo a gaveta com os grupos "Atendimento", "Financeiro" e "Clínica"
    Quando clico em "Estoque"
    Então estou na página "/inventory"
    E a gaveta fecha
    E o botão "Menu" da barra inferior está destacado
    E o conteúdo da página não fica atrás da barra inferior

  Cenário: Barra inferior do dentista
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E que a janela tem 390×844
    Quando acesso "/plans"
    Então a barra inferior mostra "Agenda", "Pacientes", "Orçamentos", "Planos" e "Menu"
    E o item "Planos" da barra inferior está destacado

  Cenário: Recolher a barra lateral no desktop
    Dado que a janela tem 1440×900
    Quando clico no botão "Alternar barra lateral"
    Então o menu mostra só ícones
    E cada ícone tem o nome da área como dica
    Quando clico no botão "Alternar barra lateral"
    Então o menu mostra os nomes de novo

  Cenário: Item e grupo ativos do menu
    Quando acesso "/agenda"
    Então o item "Agenda" do menu está destacado
    E o rótulo do grupo "Atendimento" fica em destaque
    Quando acesso "/settings/procedures"
    Então só o item "Catálogo" do menu está destacado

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

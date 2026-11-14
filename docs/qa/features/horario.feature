# language: pt
@admin
Funcionalidade: Horário de funcionamento
  Para a agenda mostrar quando a clínica atende
  Como administrador
  Quero definir as faixas de horário de cada dia

  Contexto:
    Dado que entrei como "admin@demo.odontoluna.dev"
    E que estou na página "/settings/hours"

  @smoke
  Cenário: Mostra o horário do seed
    Então vejo o título "Horário de funcionamento"
    E "Segunda-feira" tem as faixas "08:00–12:00" e "13:00–18:00"
    E "Sábado" tem a faixa "08:00–12:00"
    E "Domingo" não tem faixa

  @escreve
  Cenário: Adicionar faixa e persistir
    Quando adiciono em "Domingo" a faixa de "09:00" a "11:00" com "Adicionar faixa"
    E clico em "Salvar horário"
    Então vejo a mensagem "Horário de funcionamento salvo"
    Quando recarrego a página
    Então "Domingo" tem a faixa "09:00–11:00"
    Quando clico no botão "Remover faixa de Domingo"
    E clico em "Salvar horário"
    Então vejo a mensagem "Horário de funcionamento salvo"
    E "Domingo" não tem faixa

  Cenário: Faixa que fecha antes de abrir
    Quando altero "Segunda-feira: abre às" para "14:00" e "Segunda-feira: fecha às" para "10:00" na primeira faixa
    E clico em "Salvar horário"
    Então vejo um erro de horário
    Quando recarrego a página
    Então "Segunda-feira" continua com "08:00–12:00" e "13:00–18:00"

  Cenário: Agenda sombreia fora do horário e avisa ao marcar nele
    Quando acesso "/agenda" na visão "Semana"
    Então o horário antes das 08:00 e o domingo aparecem sombreados
    Quando começo a marcar uma consulta no sábado às 15:00
    Então o modal "Nova consulta" mostra um aviso de fora do horário de funcionamento

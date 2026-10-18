# language: pt
@dentist
Funcionalidade: Nota da visita
  Para registrar o que foi feito no atendimento
  Como dentista
  Quero escrever a nota da consulta e vê-la na ficha do paciente

  Contexto:
    Dado que entrei como "dentista@demo.odontoluna.dev"

  # O seed só grava nota nas consultas que já passaram (status "Concluída"),
  # então a nota depende do dia da semana em que a rodada roda. Se a semana
  # atual ainda não tem consulta concluída, usar a semana anterior.
  @smoke
  Cenário: Nota do seed aparece na consulta e na ficha
    Quando abro na agenda uma consulta "Concluída" do seed
    Então o painel "Nota da visita" mostra o texto da nota
    E mostra o autor e a data da última alteração
    Quando clico em "Abrir ficha"
    Então o cartão "Notas" mostra essa nota com a data da consulta e o autor

  @smoke @escreve
  Cenário: Escrever nota durante o atendimento
    Dado que marquei uma consulta "Nota <rodada>" na próxima semana para "Ana Beatriz Martins"
    Quando abro a consulta
    E clico em "Paciente chegou"
    E clico em "Iniciar atendimento"
    E preencho "Nota da visita" com "Nota de teste <rodada>"
    E clico em "Salvar nota"
    Então a nota mostra "Mariana Costa Oliveira" e a hora de <agora>
    Quando fecho e abro a consulta de novo
    Então o painel "Nota da visita" mostra "Nota de teste <rodada>"
    Quando abro a ficha de "Ana Beatriz Martins"
    Então o cartão "Notas" mostra "Nota de teste <rodada>"

  @escreve
  Cenário: Editar a nota existente
    Dado que escrevi a nota "Primeira <rodada>" numa consulta da próxima semana
    Quando abro a consulta
    E troco a nota por "Segunda <rodada>"
    E clico em "Salvar nota"
    Então o painel mostra "Segunda <rodada>"
    E a ficha do paciente mostra só "Segunda <rodada>" para essa consulta

  Cenário: Paciente sem notas
    Dado que cadastrei o paciente "Sem nota <rodada>"
    Quando abro a ficha dele
    Então o cartão "Notas" mostra "Nenhuma nota de visita."

  @reception
  Cenário: Recepção não vê nem escreve notas
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    Quando abro na agenda uma consulta "Concluída" do seed
    Então não vejo o painel "Nota da visita"
    Quando clico em "Abrir ficha"
    Então não vejo o cartão "Notas"

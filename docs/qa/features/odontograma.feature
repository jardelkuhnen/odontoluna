# language: pt
Funcionalidade: Odontograma, marcar como realizado
  Para registrar o que foi feito sem redesenhar o dente
  Como dentista
  Quero levar uma marcação planejada a existente em um clique

  # JBK-191 (ADR 0016): POST /patients/{id}/odontogram/marks/{mark_id}/perform.
  # Cada cenário cadastra o próprio paciente "Odonto <rodada>" pela tela
  # "Novo paciente" e não depende do odontograma do seed.

  @dentist @smoke
  Cenário: Marcar como realizado na ficha
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E que cadastrei o paciente "Odonto <rodada>"
    Quando abro a aba "Odontograma" da ficha dele
    E escolho a vista "Compacta"
    E clico no dente "16"
    E no painel do dente escolho "Planejado" em "Situação da nova marcação"
    E escolho "Cárie" em "Faces" e clico em "Oclusal"
    Então em "Marcações atuais" vejo "Cárie · Oclusal" com "Planejado" em vermelho
    E vejo o botão "Marcar como realizado" na linha dela
    Quando clico em "Marcar como realizado"
    Então, sem modal de confirmação, a linha mostra "Cárie · Oclusal" com "Existente" em azul
    E a face oclusal do dente 16 fica azul no desenho
    E o botão "Marcar como realizado" some da linha
    E a "Linha do tempo" mostra no topo "Cárie · Oclusal · Planejado → Existente" com o meu nome

  @dentist
  Cenário: Marcar como realizado a partir da consulta registra a consulta
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E que estou na ficha de um paciente com "?appointment=<id de uma consulta dele>&tab=odontogram"
    E que o dente "16" dele tem a marcação "Cárie · Oclusal" "Planejado"
    Quando clico em "Marcar como realizado"
    Então a "Linha do tempo" mostra no topo "Cárie · Oclusal · Planejado → Existente" e "na consulta"

  @dentist
  Cenário: Marcação já realizada não é realizada de novo
    Dado que entrei como "dentista@demo.odontoluna.dev"
    E que o paciente "Odonto <rodada>" tem a marcação "Cárie · Oclusal" "Planejado" no dente "16"
    E que outra aba já marcou essa marcação como realizada
    Quando clico em "Marcar como realizado" na aba antiga
    Então vejo a mensagem "Só uma marcação planejada pode ser marcada como realizada"
    E a "Linha do tempo" tem um único evento "Planejado → Existente"

  @reception
  Cenário: Recepção não vê o botão
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E que um paciente tem a marcação "Cárie · Oclusal" "Planejado" no dente "16"
    Quando abro o painel do dente "16" no odontograma dele
    Então vejo "Cárie · Oclusal" com "Planejado"
    Mas não vejo o botão "Marcar como realizado"

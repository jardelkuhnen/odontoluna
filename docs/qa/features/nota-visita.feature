# language: pt
@dentist
Funcionalidade: Nota da visita
  Para registrar o que foi feito no atendimento
  Como dentista
  Quero escrever a nota da consulta e vê-la na ficha do paciente

  Contexto:
    Dado que entrei como "dentista@demo.odontoluna.dev"

  # Depende de consulta concluída do seed; ver "Semana do seed" no README.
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

  # JBK-155: o "Salvar" do rodapé e o "Concluir" gravam o que ficou pendente
  # nos painéis; fechar com pendência pede confirmação.
  @escreve
  Cenário: Salvar do rodapé grava a nota e os procedimentos não salvos
    Dado que marquei uma consulta "Rodapé <rodada>" na próxima semana para "Ana Beatriz Martins"
    Quando abro a consulta
    E clico em "Paciente chegou"
    E clico em "Iniciar atendimento"
    E preencho "Nota da visita" com "Nota rodapé <rodada>" sem clicar em "Salvar nota"
    E adiciono "Limpeza" em "Procedimentos realizados" sem clicar em "Salvar procedimentos"
    E clico em "Salvar" no rodapé
    Então vejo só o aviso "Consulta atualizada"
    E o modal fecha
    Quando abro a consulta de novo
    Então o painel "Nota da visita" mostra "Nota rodapé <rodada>"
    E "Procedimentos realizados" lista "Limpeza"

  @escreve
  Cenário: Concluir grava os procedimentos não salvos antes da baixa de estoque
    Dado que tenho uma consulta "Em atendimento" na próxima semana
    Quando abro a consulta
    E adiciono "Limpeza" em "Procedimentos realizados" sem clicar em "Salvar procedimentos"
    E clico em "Concluir"
    Então não vejo o aviso "Procedimentos salvos"
    E o modal "Concluir consulta" lista os materiais da ficha técnica de "Limpeza"

  Cenário: Fechar com nota não salva pede confirmação
    Dado que tenho uma consulta "Em atendimento" na próxima semana
    Quando abro a consulta
    E preencho "Nota da visita" com "Rascunho <rodada>"
    E clico em "Fechar"
    Então vejo o aviso "Alterações não salvas"
    E o modal continua aberto
    Quando clico em "Continuar editando"
    Então o painel "Nota da visita" ainda mostra "Rascunho <rodada>"
    Quando clico em "Fechar"
    E clico em "Descartar e fechar"
    Então o modal fecha sem gravar a nota

  # JBK-157: registrar ou desfazer a sessão do plano atualiza na hora
  # "Procedimentos realizados", sem perder procedimento manual não salvo.
  # Precisa de paciente com plano ativo (seed: "Carlos Eduardo Pereira").
  @escreve
  Cenário: Sessão do plano aparece e some em "Procedimentos realizados" sem fechar o modal
    Dado que marquei uma consulta "Sessão <rodada>" na próxima semana para "Carlos Eduardo Pereira"
    Quando abro a consulta
    E clico em "Paciente chegou"
    E clico em "Iniciar atendimento"
    E adiciono "Consulta de retorno" em "Procedimentos realizados" sem clicar em "Salvar procedimentos"
    E clico em "Registrar sessão" em um item de "Registrar sessão do plano"
    Então vejo o aviso "Sessão registrada"
    E "Procedimentos realizados" lista o item como "sessão do plano"
    E "Procedimentos realizados" ainda lista "Consulta de retorno" com o botão "Salvar procedimentos"
    Quando clico em "Desfazer" no mesmo item
    Então vejo o aviso "Sessão desfeita"
    E "Procedimentos realizados" não lista mais a linha "sessão do plano"
    E "Procedimentos realizados" ainda lista "Consulta de retorno" com o botão "Salvar procedimentos"

  # JBK-169: "Abrir ficha" e "Abrir odontograma" pedem confirmação com
  # pendência; clique do meio abre outra aba sem perguntar.
  Cenário: Abrir a ficha com nota não salva pede confirmação
    Dado que tenho uma consulta "Em atendimento" na próxima semana
    Quando abro a consulta
    E preencho "Nota da visita" com "Rascunho <rodada>"
    E clico em "Abrir ficha"
    Então vejo o aviso "Alterações não salvas" com "Ao sair, elas são perdidas."
    E continuo na agenda com o modal aberto
    Quando clico em "Continuar editando"
    Então o painel "Nota da visita" ainda mostra "Rascunho <rodada>"
    Quando clico em "Abrir ficha"
    E clico em "Descartar e sair"
    Então estou na ficha do paciente da consulta

  @escreve
  Cenário: Abrir o odontograma salvando antes
    Dado que tenho uma consulta "Em atendimento" na próxima semana
    Quando abro a consulta
    E preencho "Nota da visita" com "Antes do odontograma <rodada>"
    E clico em "Abrir odontograma"
    E clico em "Salvar e sair"
    Então vejo só o aviso "Consulta atualizada"
    E estou na aba "Odontograma" da ficha com o parâmetro "appointment" da consulta
    Quando volto para a consulta
    Então o painel "Nota da visita" mostra "Antes do odontograma <rodada>"

  Cenário: Clique do meio em "Abrir ficha" não pergunta
    Dado que tenho uma consulta "Em atendimento" na próxima semana
    Quando abro a consulta
    E preencho "Nota da visita" com "Rascunho <rodada>"
    E clico com o botão do meio em "Abrir ficha"
    Então a ficha abre em outra aba
    E nesta aba o modal continua aberto com "Rascunho <rodada>"

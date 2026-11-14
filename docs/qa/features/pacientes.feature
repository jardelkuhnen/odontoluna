# language: pt
@reception
Funcionalidade: Pacientes
  Para atender e acompanhar os pacientes
  Como recepção
  Quero cadastrar, buscar, editar e arquivar pacientes

  Contexto:
    Dado que entrei como "recepcao@demo.odontoluna.dev"
    E que estou na página "/patients"

  @smoke
  Cenário: Lista os pacientes ativos
    Então vejo o título "Pacientes"
    E vejo "Ana Beatriz Martins" e "Carlos Eduardo Pereira"
    E os pacientes com CPF mostram o CPF formatado "000.000.000-00" e o telefone formatado
    E nenhuma linha tem o selo "Arquivado"

  Esquema do Cenário: Buscar paciente
    Quando busco "Buscar por nome, CPF ou telefone" por "<termo>"
    Então vejo "Ana Beatriz Martins" na lista

    Exemplos:
      | termo                 |
      | Ana Beatriz           |
      | ana beatriz           |
      | 11987654321           |
      | (11) 98765-4321       |
      | o CPF da Ana na lista |

  Cenário: Busca sem resultado
    Quando busco "Buscar por nome, CPF ou telefone" por "nao-existe-<rodada>"
    Então vejo "Nenhum paciente encontrado"

  @smoke @escreve
  Cenário: Cadastrar paciente com CPF válido
    Quando abro o formulário "Novo paciente"
    E preencho "Nome completo" com "Paciente <rodada>"
    E preencho "CPF" com um CPF válido que não existe no seed
    E preencho "Data de nascimento" com "1990-05-20"
    E preencho "Telefone" com "(11) 91234-5678"
    E preencho "CEP" com "01310-100"
    E clico em "Salvar"
    Então vejo a mensagem "Paciente cadastrado"
    E estou na ficha de "Paciente <rodada>"
    E o cartão "Dados pessoais" mostra o CPF formatado e "20/05/1990"
    E o cartão "Contato" mostra "(11) 91234-5678"

  Esquema do Cenário: Validação do formulário
    Quando abro o formulário "Novo paciente"
    E preencho "Nome completo" com "<nome>"
    E preencho "<campo>" com "<valor>"
    E clico em "Salvar"
    Então vejo erro no campo "<erro>"

    Exemplos:
      | nome              | campo  | valor           | erro          |
      |                   | CPF    |                 | Nome completo |
      | Inválido <rodada> | CPF    | 111.111.111-11  | CPF           |
      | Inválido <rodada> | CPF    | 123.456.789-00  | CPF           |
      | Inválido <rodada> | CEP    | 123             | CEP           |
      | Inválido <rodada> | E-mail | sem-arroba      | E-mail        |

  Cenário: CPF já cadastrado
    Quando abro o formulário "Novo paciente"
    E preencho "Nome completo" com "Duplicado <rodada>"
    E preencho "CPF" com o CPF de "Ana Beatriz Martins"
    E clico em "Salvar"
    Então vejo erro no campo "CPF" ou a mensagem de conflito

  @escreve
  Cenário: Editar dados pessoais e contato
    Dado que cadastrei o paciente "Editar <rodada>"
    E estou na ficha dele
    Quando clico no botão "Editar dados pessoais"
    Então vejo o título "Editar paciente"
    Quando preencho "Nome social" com "Social <rodada>"
    E clico em "Salvar"
    Então vejo a mensagem "Paciente atualizado"
    E o cartão "Dados pessoais" mostra "Social <rodada>"
    Quando clico no botão "Editar contato"
    E preencho "WhatsApp" com "(11) 99999-0000"
    E clico em "Salvar"
    Então o cartão "Contato" mostra "(11) 99999-0000"

  @smoke @escreve
  Cenário: Arquivar e reativar paciente
    Dado que cadastrei o paciente "Arquivar <rodada>"
    E estou na ficha dele
    Quando abro "Mais ações" e escolho "Arquivar paciente"
    Então vejo a confirmação "Arquivar Arquivar <rodada>?"
    Quando confirmo com "Arquivar"
    Então vejo a mensagem "Paciente arquivado"
    E vejo "Paciente arquivado em"
    Quando acesso "/patients"
    E busco "Buscar por nome, CPF ou telefone" por "Arquivar <rodada>"
    Então vejo "Nenhum paciente encontrado"
    Quando escolho o filtro "Arquivados"
    Então vejo "Arquivar <rodada>" com o selo "Arquivado"
    Quando abro "Arquivar <rodada>"
    E clico em "Reativar"
    Então vejo a mensagem "Paciente reativado"

  Cenário: Ficha mostra a próxima consulta
    Dado que existe um paciente com consulta futura no seed
    Quando abro a ficha dele
    Então o cartão "Próxima consulta" mostra data, hora, dentista, sala e status

  Cenário: Paciente sem consulta futura
    Dado que cadastrei o paciente "Sem consulta <rodada>"
    Quando abro a ficha dele
    Então o cartão "Próxima consulta" mostra "Nenhuma consulta futura."

  Cenário: Ficha inexistente
    Quando acesso "/patients/00000000-0000-0000-0000-000000000000"
    Então vejo "Paciente não encontrado"
    E vejo "O paciente não existe ou não pertence a esta clínica."
    Quando clico em "Voltar para pacientes"
    Então estou na página "/patients"

  Cenário: Copiar o CPF da ficha
    Quando abro a ficha de "Ana Beatriz Martins"
    E clico no botão "Copiar cpf"
    Então vejo a mensagem "Copiado"

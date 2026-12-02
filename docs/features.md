# Funcionalidades de negócio — DentalPin

Inventário das funcionalidades disponíveis na aplicação, do ponto de vista
do negócio da clínica odontológica. Cada item traz um título e um resumo
curto do que pode ser feito.

---

## Acesso, clínica e equipe

### Configuração inicial da clínica
Assistente de primeiro acesso que cria a clínica e o usuário administrador
quando o sistema ainda não foi configurado.

### Login e sessão de usuário
Autenticação por e-mail e senha, com renovação automática da sessão.

### Dados da clínica
Consulta e edição dos dados cadastrais da clínica (nome, contatos, dados
fiscais) usados em documentos e comunicações.

### Gestão de usuários e profissionais
Cadastro, edição e remoção de membros da equipe, com atribuição de papel
(administrador, dentista, higienista, assistente, recepcionista).

### Controle de permissões por papel
Cada papel só vê e executa as ações permitidas; menus, botões e telas se
ajustam automaticamente às permissões do usuário.

### Gabinetes (salas de atendimento)
Cadastro, renomeação e exclusão das salas/cadeiras da clínica, usadas na
agenda para alocar consultas.

### Gestão de módulos
O administrador instala, atualiza e desinstala módulos opcionais
(ex.: periodontograma, Verifactu, WhatsApp, exportação contábil) conforme a
necessidade da clínica.

---

## Pacientes

### Cadastro de pacientes
Criação e edição da ficha do paciente com nome, contatos, dados
demográficos e status.

### Busca e listagem de pacientes
Lista com pesquisa e filtros para localizar rapidamente qualquer paciente.

### Arquivamento de pacientes
Pacientes nunca são apagados: são arquivados, saem das listas padrão e
mantêm o histórico para auditoria e relatórios.

### Criação rápida de paciente pela agenda
Cadastro simplificado do paciente diretamente ao marcar uma consulta.

### Ficha do paciente
Visão única do paciente reunindo identificação, próxima consulta, planos,
orçamentos, pagamentos, documentos, notas e ações rápidas.

### Linha do tempo do paciente
Histórico cronológico automático de tudo que aconteceu com o paciente:
consultas, orçamentos, tratamentos, notas, faturas, fotos, e-mails, etc.

---

## Histórico clínico

### Histórico médico (anamnese)
Anamnese estruturada, uma por paciente: condições sistêmicas marcadas
(hipertensão, diabetes, cardiopatia, coagulopatia, anticoagulante,
bisfosfonato, gestação e outras), classificação ASA (I a IV), alertas
rápidos e histórico médico e cirúrgico. Admin e dentista editam; a
recepção só vê. Registra quem atualizou por último.

### Alergias e medicamentos
Alergias e medicações em uso dentro da anamnese. Alergias, contraindicações
e ASA III/IV aparecem no alerta crítico (`PatientAlertsBanner`) no topo da
ficha e dentro da consulta na agenda; gestação, diabetes, hipertensão e
ASA II aparecem no alerta de atenção.

### Contato de emergência e responsável legal
Registro do contato de emergência e do responsável legal (nome, CPF,
telefone e parentesco). Para menor de 18 anos o responsável é obrigatório:
nome e CPF ou telefone.

### Notas clínicas
Notas administrativas, de diagnóstico, de tratamento, de plano e de
consulta, com modelos prontos, vínculo opcional a um dente e anexos.

---

## Diagnóstico

### Odontograma
Mapa dentário (numeração FDI, dentição permanente e decídua) para registrar
estado de cada dente e superfície, condições e tratamentos por dente.
A marcação planejada (vermelha) vira existente (azul) em um clique, pelo
botão "Marcar como realizado" do painel do dente, mantendo face e tipo; o
histórico do dente registra a mudança e, quando o odontograma é aberto da
consulta, a consulta ([ADR 0016](adr/0016-odontograma-ligado-ao-plano-e-orcamento.md)).

### Odontograma em 3D
Terceira vista do odontograma, ao lado de Arcada e Compacta: arcadas,
crânio e mandíbula em 3D, com as mesmas marcações (estado, tipo e face de
cada dente). Gira, aproxima e seleciona o dente ou a face; a edição
continua no painel do dente. Atalhos de câmera (perspectiva, frente,
direita, esquerda, superior, inferior e crânio), osso sólido, em raio-X ou
oculto, abertura da boca e números dos dentes ligáveis. Funciona com
mouse, toque e teclado (setas percorrem os dentes). Só dentição
permanente: com decídua ou mista, a tela avisa e oferece o atalho para os
permanentes. Sem WebGL, avisa e indica as outras vistas. A anatomia é
gerada por código, aproximada e ilustrativa (não substitui exame), e o
modelo carrega só ao abrir a vista, sem peso na ficha.

### Apresentação do odontograma
Tela cheia para mostrar o odontograma ao paciente, sem edição. Abre na
vista ativa da ficha; quando for a 3D, o paciente pode girar e aproximar o
modelo, mas não seleciona dentes.

### Histórico do odontograma
Consulta do odontograma em qualquer data passada e do histórico de cada
dente ao longo do tempo.

### Registro de tratamentos realizados
Marcação de um tratamento como executado no dente, o que atualiza
automaticamente o plano, o orçamento e o saldo do paciente.

### Periodontograma (opcional)
Exame periodontal no padrão SEPA (profundidade de sondagem, margem
gengival, sangramento, placa, mobilidade, furca), com índices calculados e
comparação entre exames ao longo do tempo.

---

## Planos de tratamento

### Criação de plano de tratamento
Montagem do plano com os tratamentos previstos para o paciente, vinculados
ao catálogo e aos dentes do odontograma.

### Ciclo de vida do plano
Fluxo rascunho → pendente → ativo → concluído, com possibilidade de
encerrar (recusado, expirado, cancelado, abandonado) e reativar.

### Sessões e profissional por item
Divisão do plano em sessões/etapas e definição do dentista responsável por
cada tratamento.

### Caixa de entrada de planos e funil de acompanhamento
Visão por abas (rascunhos, pendentes, ativos, concluídos, encerrados) e
pipeline de follow-up, com registro de contatos feitos com o paciente.

### Sincronização plano ↔ orçamento
Ao confirmar o plano é gerado um orçamento vinculado, que se mantém
atualizado quando tratamentos são adicionados ou removidos.

---

## Orçamentos

### Criação de orçamentos
Orçamento a partir do zero ou de um plano de tratamento, com itens do
catálogo, dentes/superfícies, descontos e IVA.

### Envio e aceite pelo paciente
Envio do orçamento ao paciente, que pode visualizá-lo e aceitá-lo ou
recusá-lo por um link público com verificação em duas etapas.

### Aceite com assinatura na clínica
Assinatura do orçamento pelo paciente presencialmente (ex.: em um tablet).

### Renegociação e versões
Criação de nova versão do orçamento sem perder o histórico das anteriores.

### Ciclo de vida do orçamento
Estados rascunho → enviado → aceito → concluído, com recusa, expiração,
cancelamento e lembretes automáticos.

### PDF do orçamento
Geração e download do orçamento em PDF.

---

## Agenda

### Calendário de consultas
Visões semanal, diária, kanban e móvel para marcar, mover, redimensionar e
cancelar consultas, atribuindo sala e profissional.

### Fluxo da consulta
Acompanhamento do paciente na clínica: agendada → confirmada → chegou →
em atendimento → concluída, com registro de faltas e cancelamentos.

### Nota da visita
Registro de notas clínicas e administrativas diretamente na consulta.

### Horário de funcionamento da clínica
Configuração dos horários semanais e de exceções (feriados, meio período,
fechamentos pontuais).

### Horários dos profissionais
Jornada de trabalho de cada profissional e suas ausências (férias, folgas,
licenças), usadas para calcular a disponibilidade real na agenda.

---

## Retornos (recalls)

### Lista de retornos
Lista mensal de pacientes a contatar para revisões, higiene, controles
ortodônticos e acompanhamentos pós-tratamento.

### Registro de tentativas de contato
Registro de cada ligação, adiamento, conclusão ou cancelamento do retorno,
com exportação em CSV.

### Vínculo automático com a consulta
Ao marcar uma consulta para o paciente, o retorno pendente é vinculado e,
ao concluir a consulta, marcado como realizado.

### Sugestões de retorno
Sugestão automática de retorno após concluir um tratamento ou uma consulta,
com intervalos configuráveis por tipo de tratamento.

---

## Catálogo

### Catálogo de tratamentos
Cadastro dos procedimentos da clínica com preço, categoria, descrição e
modelo de sessões — base para planos, orçamentos e faturas.

### Categorias de tratamento
Organização dos procedimentos em categorias.

### Tipos de IVA
Configuração das alíquotas de imposto aplicadas aos tratamentos.

---

## Pagamentos

### Registro de pagamentos
Registro de valores recebidos do paciente, distribuídos entre um ou mais
orçamentos ou deixados como crédito ("a conta").

### Realocação de pagamentos
Redistribuição de um pagamento já registrado entre orçamentos.

### Reembolsos
Emissão de devoluções totais ou parciais de pagamentos.

### Extrato do paciente
Conta corrente do paciente com indicadores, linha do tempo de pagamentos e
saldo pago/pendente por orçamento.

---

## Financeiro

### Contas a receber
Lista do que os pacientes devem, por vencimento, em quatro grupos (vencidas,
hoje, próximos dias e recebidas no mês), cada um com quantidade e soma. As
contas vêm de três origens: parcelas de orçamento aceito, saldo de orçamento
aceito sem parcelas (uma linha, vencida na data do aceite) e cobranças de
visita em aberto. Indicadores do mês (vencido, vence hoje, próximos 7 dias,
recebido e previsto), atraso por faixa (1 a 30, 31 a 60, 61 a 90 e mais de
90 dias), filtros por situação, vencimento, dentista e busca por paciente ou
número do orçamento, e exportação em CSV. Receber usa o pagamento que já
existe. Admin e recepção.

### Parcelas do orçamento
Parcelamento de um orçamento aceito, com vencimento, valor e forma prevista
de cada parcela (a soma é o total do orçamento). O valor pago de cada parcela
é calculado a partir dos pagamentos do orçamento, já descontados os estornos:
eles quitam as parcelas em ordem, e um estorno reabre a parcela sem outro
lançamento. Admin e recepção definem as parcelas; o dentista só vê.

### Contas a pagar
Despesas da clínica (aluguel, pessoal, impostos, materiais, laboratório,
contas de consumo e outras) com fornecedor, valor, vencimento, forma prevista,
observações e anexo (PDF ou imagem). Mesma lista em grupos, indicadores,
despesas do mês por categoria e exportação em CSV. Alterar e arquivar só valem para conta em aberto. Só o admin acessa, porque
a folha de pagamento aparece aqui.

### Pagar e desfazer, repetição
Pagar marca a conta como paga hoje, sem formulário, e o aviso traz
"Desfazer". Conta com repetição (toda semana, todo mês ou todo ano) cria a
próxima ao ser paga, na mesma operação, com os mesmos dados; no mensal o dia
é limitado ao último do mês. Desfazer e pagar de novo não cria outra conta.

---

## Faturamento

### Emissão de faturas
Criação de faturas livres ou a partir de um orçamento aceito (total ou
parcial), com edição enquanto em rascunho.

### Envio e PDF da fatura
Geração do PDF e envio da fatura por e-mail ao paciente.

### Notas de crédito e anulação
Emissão de nota de crédito (retificativa) e anulação de faturas emitidas.

### Séries de faturação
Configuração de prefixos, numeração e série ativa das faturas.

### Verifactu — conformidade fiscal na Espanha (opcional)
Envio automático das faturas à AEAT, gestão do certificado digital,
mapeamento de IVA, fila de envios com reenvio e consulta dos registros.

### Exportação para contabilidade (opcional)
Exportação em ZIP (CSV) das faturas emitidas e seus pagamentos de um
período, para entregar ao contador.

---

## Documentos e imagens

### Documentos do paciente
Upload, download, edição e arquivamento de documentos (consentimentos,
PDFs, laudos) na ficha do paciente.

### Documentos clínicos emitidos
Receituário simples emitido pelo dentista (itens com medicamento, dosagem,
quantidade e orientações, mais observações), em PDF com os dados da clínica,
do paciente e do dentista (nome e CRO), salvo no histórico de documentos da
ficha como documento imutável. Atalhos de prescrições comuns. Admin e
dentista emitem. Receita de controle especial, atestado, declaração e TCLE
vêm nas próximas fatias ([ADR 0015](adr/0015-receituario-atestados-e-tcle.md)).

### Galeria de fotos e radiografias
Fotos clínicas e raios-X classificados por tipo e categoria, com miniaturas,
data de captura e filtros.

### Comparação antes/depois
Pareamento de duas imagens do mesmo paciente para comparar a evolução do
tratamento.

### Anexos em outros registros
Anexar documentos a notas, tratamentos, planos e consultas.

---

## Comunicação com o paciente

### Notificações por e-mail
Envio automático de mensagens em eventos do negócio (consulta marcada,
lembretes, orçamento enviado, fatura emitida) com servidor SMTP próprio.

### Modelos de mensagem
Criação e edição dos textos das notificações.

### Preferências e consentimento do paciente
Definição de quais comunicações cada paciente aceita receber e por qual
canal.

### Histórico de envios
Registro de todas as mensagens enviadas, com status de sucesso ou falha.

### WhatsApp (opcional)
Integração do número de WhatsApp da clínica para enviar lembretes com
modelos aprovados e conversar com os pacientes.

---

## Relatórios

### Painel de relatórios
Ponto de entrada com os indicadores da clínica agrupados por área.

### Relatório de faturamento
Totais faturados por série, forma de pagamento e evolução no tempo.

### Relatório de orçamentos
Taxa de conversão, tempo em cada estado e motivos de recusa/encerramento.

### Relatório de agenda e ocupação
Horários de maior movimento, faltas, cancelamentos e distribuição por
profissional.

### Relatório de pagamentos
Indicadores de recebimento, tendências, formas de pagamento, desempenho por
profissional, inadimplência (aging) e reembolsos.

---

## Assistente de IA

### Copilot (chat com IA)
Assistente conversacional que consulta e executa ações no sistema (buscar
pacientes, consultar agenda, catálogo, etc.) respeitando as permissões do
usuário, pedindo confirmação antes de qualquer alteração.

### Pendências e sugestões proativas
Lista de pendências e alertas sugeridos pelo assistente, com atalhos para a
tela correspondente.

### Supervisão, aprovações e auditoria
Fila de aprovação de ações propostas por agentes de IA, registro de
auditoria e métricas de uso; configuração do provedor, modelo e limite de
gastos.

---

## Migração de dados

### Importação de outro sistema (opcional)
Importação de um banco de dados extraído pelo dental-bridge (pacientes,
consultas, orçamentos, pagamentos, documentos) com validação, pré-visualização
e acompanhamento do progresso.

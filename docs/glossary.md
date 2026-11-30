# Glossário (UI pt-BR → código)

Antiga §15 do [`AGENTS.md`](../AGENTS.md). Interface em pt-BR; código,
banco e commits em inglês.

| pt-BR | Código |
|-------|--------|
| Clínica | `clinic` |
| Usuário / membro da equipe | `user` |
| Dentista / recepção / administrador | `dentist` / `reception` / `admin` |
| Sala (consultório, cadeira) | `room` |
| Paciente | `patient` |
| Responsável legal / contato de emergência | `guardian_*` / `emergency_contact_*` (colunas de `patients`) |
| Anamnese | `patient_anamnesis` (tabela `patient_anamneses`, uma por paciente) |
| Classificação ASA | `asa_status` (`I`, `II`, `III`, `IV`) |
| Alerta clínico (banner) | `PatientAlertsBanner` (crítico = `danger`, atenção = `warning`) |
| Documento do paciente | `patient_document` (`clinical`, `administrative`, `visit_term`, `issued`) |
| Documento clínico emitido (receita, atestado, termo) | `clinical_document` (`kind`: `prescription`, `certificate`, `consent_term`; `clinicaldocs`; PDF na categoria `issued`) |
| Receituário simples | `prescription` + `simple` (`items`: `medication`, `dosage`, `quantity`, `instructions`) |
| Termo de atendimento (assinatura) | `visit_term` (`appointment_id` no documento; `signatures`) |
| Consulta | `appointment` |
| Nota da visita | `visit_note` |
| Tratamento / procedimento do catálogo | `procedure` |
| Categoria | `procedure_category` |
| Orçamento | `quote` |
| Item do orçamento | `quote_item` |
| Pagamento | `payment` |
| Estorno | `refund` |
| Material (estoque) | `material` |
| Ficha técnica | `procedure_materials` |
| Movimentação de estoque | `stock_movement` (`purchase`, `consumption`, `consumption_reversal`, `adjustment`) |
| Forma de pagamento | `payment_method` (`pix`, `cash`, `debit_card`, `credit_card`, `boleto`, `bank_transfer`) |
| Conta a receber (Financeiro) | `receivable` (sem tabela: montada de `quote_installment`, de `quote_balance` e de `visit_charge`) |
| Parcela do orçamento | `quote_installment` |
| Saldo do orçamento (sem parcelas) | `quote_balance` |
| Conta a pagar | `payable` |
| Categoria da conta a pagar | `payable.category` (`rent`, `payroll`, `taxes`, `materials`, `lab`, `utilities`, `other`) |
| Repetição (conta a pagar) | `payable.recurrence` (`none`, `weekly`, `monthly`, `yearly`) |
| Vencimento | `due_date` |
| Situação da conta (vencida, vence hoje, a vencer, quitada) | `status` (`overdue`, `due_today`, `upcoming`, `paid`) |
| Pagar / desfazer pagamento (conta a pagar) | `pay` / `unpay` |
| Ocupação da agenda | `occupancy` (minutos ocupados ÷ minutos de funcionamento das salas) |
| Arquivar | `archive` |

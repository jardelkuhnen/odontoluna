-- +goose Up
-- CNPJ alfanumérico (IN RFB 2.229/2024, emitido desde julho de 2026):
-- 12 caracteres [0-9A-Z] e 2 dígitos verificadores. O CNPJ numérico continua
-- válido. Número 00011: os anteriores estão reservados a outras tarefas.
alter table clinics drop constraint clinics_document_check;
alter table clinics add constraint clinics_document_check check (
  (document_type = 'cpf' and document ~ '^[0-9]{11}$')
  or (document_type = 'cnpj' and document ~ '^[0-9A-Z]{12}[0-9]{2}$')
);

-- +goose Down
-- Falha se já houver clínica com CNPJ alfanumérico.
alter table clinics drop constraint clinics_document_check;
alter table clinics add constraint clinics_document_check check (
  (document_type = 'cpf' and document ~ '^[0-9]{11}$')
  or (document_type = 'cnpj' and document ~ '^[0-9]{14}$')
);

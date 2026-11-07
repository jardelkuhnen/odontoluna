-- name: CreatePatient :one
insert into patients (
  clinic_id, full_name, social_name, cpf, birth_date, sex, phone, whatsapp, email,
  zip_code, street, number, complement, district, city, state, notes
) values (
  @clinic_id, @full_name, @social_name, @cpf, @birth_date, @sex, @phone, @whatsapp, @email,
  @zip_code, @street, @number, @complement, @district, @city, @state, @notes
)
returning *;

-- name: GetPatient :one
select * from patients
where id = @id and clinic_id = @clinic_id;

-- name: PatientExists :one
select exists (
  select 1 from patients where id = @id and clinic_id = @clinic_id
);

-- name: UpdatePatient :one
update patients set
  full_name = @full_name, social_name = @social_name, cpf = @cpf, birth_date = @birth_date,
  sex = @sex, phone = @phone, whatsapp = @whatsapp, email = @email,
  zip_code = @zip_code, street = @street, number = @number, complement = @complement,
  district = @district, city = @city, state = @state, notes = @notes,
  updated_at = now()
where id = @id and clinic_id = @clinic_id
returning *;

-- name: SetPatientArchived :one
-- Idempotente: arquivar de novo mantém a data do primeiro arquivamento.
update patients set
  archived_at = case when @archived::bool then coalesce(archived_at, now()) end,
  updated_at = now()
where id = @id and clinic_id = @clinic_id
returning *;

-- ListPatients e CountPatients têm os mesmos filtros (mantenha iguais).
-- Padrão do nome: '' ou LIKE já escapado ("%maria%silva%").
-- Dígitos: '' ou só dígitos, buscados em CPF, telefone e WhatsApp.

-- name: ListPatients :many
select * from patients
where clinic_id = @clinic_id
  and (archived_at is not null) = @archived::bool
  and (@name_pattern::text = ''
    or immutable_unaccent(lower(full_name)) like immutable_unaccent(lower(@name_pattern::text))
    or immutable_unaccent(lower(coalesce(social_name, ''))) like immutable_unaccent(lower(@name_pattern::text)))
  and (@digits::text = ''
    or cpf like '%' || @digits::text || '%'
    or phone like '%' || @digits::text || '%'
    or whatsapp like '%' || @digits::text || '%')
order by immutable_unaccent(lower(full_name)), id
limit @page_limit offset @page_offset;

-- name: CountPatients :one
select count(*) from patients
where clinic_id = @clinic_id
  and (archived_at is not null) = @archived::bool
  and (@name_pattern::text = ''
    or immutable_unaccent(lower(full_name)) like immutable_unaccent(lower(@name_pattern::text))
    or immutable_unaccent(lower(coalesce(social_name, ''))) like immutable_unaccent(lower(@name_pattern::text)))
  and (@digits::text = ''
    or cpf like '%' || @digits::text || '%'
    or phone like '%' || @digits::text || '%'
    or whatsapp like '%' || @digits::text || '%');

-- name: ListActivePatientsByPhone :many
-- Pacientes ativos da clínica cujo telefone ou WhatsApp é phone (já normalizado).
select * from patients
where clinic_id = @clinic_id and archived_at is null
  and (phone = @phone::text or whatsapp = @phone::text)
order by created_at, id;

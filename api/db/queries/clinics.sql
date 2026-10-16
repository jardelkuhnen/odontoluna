-- name: CreateClinic :one
insert into clinics (
  legal_name, trade_name, document_type, document, cro_responsible, email, phone,
  zip_code, street, number, complement, district, city, state
) values (
  @legal_name, @trade_name, @document_type, @document, @cro_responsible, @email, @phone,
  @zip_code, @street, @number, @complement, @district, @city, @state
)
returning *;

-- name: GetClinic :one
select * from clinics
where id = @clinic_id;

-- name: UpdateClinic :one
update clinics set
  legal_name = @legal_name, trade_name = @trade_name, document_type = @document_type,
  document = @document, cro_responsible = @cro_responsible, email = @email, phone = @phone,
  zip_code = @zip_code, street = @street, number = @number, complement = @complement,
  district = @district, city = @city, state = @state, timezone = @timezone,
  updated_at = now()
where id = @clinic_id
returning *;

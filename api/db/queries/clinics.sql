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

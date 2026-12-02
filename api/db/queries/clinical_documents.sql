-- name: CreateClinicalDocument :one
-- Documento clínico emitido (receita, atestado, termo). O PDF já existe em
-- patient_documents (document_id); nome e CRO do dentista são copiados.
insert into clinical_documents (id, clinic_id, patient_id, document_id, kind, subtype, appointment_id,
                                dentist_id, dentist_name, dentist_cro, content, issued_by)
values (@id, @clinic_id, @patient_id, @document_id, @kind, @subtype, @appointment_id,
        @dentist_id, @dentist_name, @dentist_cro, @content, @issued_by)
returning *;

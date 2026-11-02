-- name: CreateSignatureAudit :one
insert into signature_audits (clinic_id, document_id, appointment_id, signed_at, user_id, user_name, user_role,
                              session_id, client_ip, client_port, user_agent, signature_sha256, term_version,
                              consent_text, consent_at, pdf_sha256)
values (@clinic_id, @document_id, @appointment_id, @signed_at, @user_id, @user_name, @user_role,
        @session_id, @client_ip, @client_port, @user_agent, @signature_sha256, @term_version,
        @consent_text, @consent_at, @pdf_sha256)
returning *;

-- name: GetSignatureAuditByDocument :one
select * from signature_audits
where clinic_id = @clinic_id and document_id = @document_id;

-- name: GetVisitTermWithoutAudit :one
-- Termo anterior à trilha de auditoria (sem backfill).
select without_audit from patient_documents
where clinic_id = @clinic_id and id = @id and category = 'visit_term' and archived_at is null;

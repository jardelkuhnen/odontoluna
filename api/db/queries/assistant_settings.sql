-- name: GetAssistantSettings :one
select assistant_provider, assistant_model from clinics
where id = @clinic_id;

-- name: SetAssistantSettings :one
update clinics
set assistant_provider = @assistant_provider,
    assistant_model = @assistant_model,
    updated_at = now()
where id = @clinic_id
returning assistant_provider, assistant_model;

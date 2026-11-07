-- +goose Up
-- Provedor e modelo de IA escolhidos pela clínica (JBK-92). Não guarda chave.
-- O padrão é a simulação: gravar Claude ou Gemini não abre cliente, não chama
-- a API paga e não liga o WhatsApp. A chave, se existir, continua só no
-- ambiente do servidor (AI_API_KEY) e este fluxo não a lê.
-- Aplicar com goose up na instalação. Esta mudança não aplica migração remota.

alter table clinics
  add column assistant_provider text not null default 'simulator'
    check (assistant_provider in ('simulator', 'claude', 'gemini')),
  add column assistant_model text not null default ''
    check (char_length(assistant_model) <= 128);

alter table clinics
  add constraint clinics_assistant_model_matches_provider check (
    (assistant_provider = 'simulator' and assistant_model = '')
    or (
      assistant_provider in ('claude', 'gemini')
      and assistant_model ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$'
      and assistant_model !~* '(sk-|aiza|api_key|bearer)'
    )
  );

-- +goose Down
alter table clinics drop constraint clinics_assistant_model_matches_provider;
alter table clinics
  drop column assistant_model,
  drop column assistant_provider;

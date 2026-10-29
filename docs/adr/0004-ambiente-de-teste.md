# ADR 0004 — Ambiente de teste na web (Vercel + Render + Supabase)

- **Status:** aceito
- **Data:** 2026-10-28
- **Issue:** JBK-75 (produção: JBK-46)

## Contexto

Até aqui o OdontoLuna só roda local (Docker Compose, `AGENTS.md` §12).
Precisamos de um endereço público para demonstrar o produto e validar fluxos
fora da máquina de quem desenvolve, **sem dados reais** (só o seed de
demonstração) e com custo próximo de zero. A produção (hospedagem definitiva,
backup, LGPD, domínio) fica na JBK-46 e não é decidida aqui.

## Decisão

Ambiente de **teste**, descartável, com três peças gerenciadas:

| Peça | Serviço | Região |
|------|---------|--------|
| Web (`web/`, Nuxt 4) | Vercel (Hobby) | automática |
| API (`api/`, Go) | Render, plano free, Web Service Docker (`api/Dockerfile`, Blueprint `render.yaml`) | `virginia` |
| Banco | Supabase Postgres, plano free | `us-east-1` (East US, North Virginia), junto da API |

- A API continua um monólito stateless; só ganha `PORT` (Render) e
  `CORS_ORIGINS` (domínios extras da Vercel, como previews).
- O Supabase é usado **apenas como Postgres**: sem Auth, Storage nem
  PostgREST. O isolamento por `clinic_id` e a autenticação seguem na API
  (`AGENTS.md` §6 e §7). Migrações e seed rodam do `make` contra a URL do
  banco (`migrate-remote`, `seed-remote`).
- Deploy via Blueprint (`render.yaml`), documentado em `docs/deploy-teste.md`. Nenhum pipeline de
  deploy nem infraestrutura como código neste momento.

## Consequências

- Custo esperado: zero ou centavos, dentro dos planos gratuitos; o Supabase
  free pausa o projeto após inatividade e a Vercel Hobby é para uso não
  comercial. Nenhum dos dois serve como produção.
- O Render free **dorme após 15 min sem requisições** e a primeira chamada
  seguinte leva cerca de um minuto para acordar; o banco do Supabase free
  também pausa por inatividade.
- A API fala com o Supabase pelo pooler (a conexão direta do Supabase é só
  IPv6). API e banco ficam na mesma região (Virginia / `us-east-1`), então a
  latência entre eles é baixa; só o usuário no Brasil paga a distância, o que
  é aceitável para teste.
- Cloud Run em `southamerica-east1` foi a primeira escolha e foi trocada pelo
  Render por custo e simplicidade (sem conta de faturamento); a imagem é a
  mesma, então voltar é só trocar o host.
- Nada aqui compromete a produção. A JBK-46 pode manter, trocar ou
  reaproveitar qualquer peça (a imagem e as variáveis valem em outro host).

# Deploy do ambiente de teste

Ambiente **de teste** (JBK-75, ADR `docs/adr/0004-ambiente-de-teste.md`): só o seed de
demonstração, nenhum dado real. Produção é outra entrega (JBK-46).

```
Navegador ──► Vercel (web, Nuxt) ──► Render (api, Go) ──► Supabase (Postgres)
              (SSR + cliente)        free, docker          us-east-1
```

O navegador e o SSR chamam a API direto (`NUXT_PUBLIC_API_BASE`); o token vai
no header `Authorization`, então o CORS da API precisa liberar o domínio da
Vercel.

Ordem: **1. Supabase → 2. migrations e seed → 3. Render → 4. Vercel →
5. fechar o CORS**. A URL da API só existe depois do passo 3 e a da Vercel
depois do 4.

## Pré-requisitos

- Contas: Supabase, Render, Vercel (todas no plano gratuito).
- CLIs: `go` (para rodar a CLI de migração) e, opcionalmente, `docker` e
  `vercel`.

## 1. Supabase (banco)

1. Crie um projeto na região **East US (North Virginia) / `us-east-1`**, a mesma região do Render (`virginia`) e
   guarde a senha do banco.
2. Em **Connect**, copie duas URLs (host `aws-0-us-east-1.pooler.supabase.com`,
   usuário `postgres.<ref>`):
   - **Session pooler**, porta `5432`: para migrations e seed.
   - **Transaction pooler**, porta `6543`: para a API.
3. Não use a conexão direta (`db.<ref>.supabase.co`): é só IPv6; o pooler
   atende por IPv4.

Monte as duas variáveis (senha com caracteres especiais precisa de URL-encode):

```bash
# migrations e seed (session pooler)
export REMOTE_DATABASE_URL='postgres://postgres.<ref>:<senha>@aws-0-us-east-1.pooler.supabase.com:5432/postgres?sslmode=require'

# API (transaction pooler)
DATABASE_URL='postgres://postgres.<ref>:<senha>@aws-0-us-east-1.pooler.supabase.com:6543/postgres?sslmode=require&default_query_exec_mode=cache_describe&pool_max_conns=5'
```

Por que esses parâmetros: o transaction pooler não aceita prepared statements
nomeados, que o pgx usa por padrão; `default_query_exec_mode=cache_describe`
resolve. `pool_max_conns=5` mantém a instância da API pequena para
não esgotar as conexões do plano free.

### Storage dos documentos do paciente (JBK-84)

Os documentos (exames, raio-X, RG, termos) ficam num bucket **privado** do
Supabase Storage, acessado pela API S3 compatível. A API emite URLs
assinadas de 5 minutos; o navegador envia e baixa direto do storage.

1. No mesmo projeto, **Storage → New bucket**: nome `documents`, **Public
   bucket desligado**.
2. **Storage → S3 Connection**: copie o *Endpoint*
   (`https://<ref>.storage.supabase.co/storage/v1/s3`) e a *Region*
   (`us-east-1`). Em **New access key**, gere o par de chaves e guarde o
   *Secret access key*: ele aparece uma vez.
3. Esses valores vão para o Render (passo 3):

| Variável | Valor |
|----------|-------|
| `STORAGE_ENDPOINT` | Endpoint S3 do passo 2 |
| `STORAGE_REGION` | Region do passo 2 (`us-east-1`) |
| `STORAGE_BUCKET` | `documents` |
| `STORAGE_ACCESS_KEY_ID` | Access key ID |
| `STORAGE_SECRET_ACCESS_KEY` | Secret access key |

Limites do envio: 15 MB por arquivo; PDF, JPG, PNG e HEIC, conferidos pelo
conteúdo. O plano free do Supabase dá 1 GB de storage e limita o arquivo a
50 MB, acima do nosso limite.

O navegador faz o `PUT` da URL assinada direto no Supabase. Se o envio falhar
por CORS no navegador, libere a origem da Vercel no bucket.

## 2. Migrations e seed

Da raiz do repositório, com `REMOTE_DATABASE_URL` exportada:

```bash
make -C api migrate-remote    # goose up
make -C api seed-remote       # dados de demonstração (idempotente)
```

Esses alvos ignoram o `DATABASE_URL` do `.env` local, então não há risco de
apontar para o banco errado. O `goose` exige a conexão de sessão (porta
`5432`); no transaction pooler ele falha. Para conferir:
`DATABASE_URL="$REMOTE_DATABASE_URL" go run ./cmd/cli migrate status`
(dentro de `api/`).

Agentes não usam estes alvos do `make`. O procedimento é a skill
`.claude/skills/odontoluna-migrations/SKILL.md`: ambiente explícito,
`status` antes e depois, e a CLI só no processo filho. `make migrate`
carrega o `.env` local e só faz `up`. `make migrate-remote` também só faz
`up`, e o Make imprime a receita com a URL já expandida. Nenhum dos dois
autoriza produção.

Login de demonstração: `admin@demo.odontoluna.dev` / `demo1234`. Como o
ambiente é público na internet, **troque a senha** ou mantenha a URL privada.

## 3. Render (API)

O `render.yaml` (raiz) é um Blueprint: Web Service Docker, plano **free**,
`api/Dockerfile`, health check em `/healthz`. O Render injeta `PORT`
(10000) e a API a lê sozinha. A região é `virginia`, a mesma do Supabase
(`us-east-1`), para API e banco ficarem juntos.

1. No painel do Render: **New → Blueprint** → conecte o repositório e a branch
   (`main` depois do merge do PR).
2. O Render pede as variáveis marcadas `sync: false`:
   - `DATABASE_URL`: URL do transaction pooler (passo 1).
   - `APP_URL`: provisório, `https://odontoluna-teste.vercel.app`; o passo 5
     ajusta.
   - `CORS_ORIGINS`: deixe vazio por ora.
   - `STORAGE_*`: endpoint, região, bucket e chaves do Supabase Storage
     (veja "Storage dos documentos" no passo 1). Obrigatórias: a API não
     sobe sem elas.
   - `SMTP_*` e `MAIL_FROM`: veja "E-mail" abaixo (podem ficar vazios).
   `JWT_SECRET` é gerado pelo Render (`generateValue`).
3. **Apply**. O primeiro build leva alguns minutos. A URL fica em
   `https://odontoluna-api-<sufixo>.onrender.com`.

Teste: `curl https://<url-do-render>/healthz` deve devolver
`{"status":"ok"}` (503 indica falha ao falar com o banco).

**O free dorme.** O Web Service gratuito é suspenso após **15 min sem
requisições**; a primeira chamada seguinte leva cerca de um minuto para
acordar (a web mostra erro de rede ou lentidão nesse intervalo). Abra
`/healthz` antes de uma demonstração para acordar a API.

O deploy automático está desligado (`autoDeployTrigger: "off"`); publique
uma nova versão em **Manual Deploy** no painel.

E-mail: sem `SMTP_*` a API tenta `localhost:1025` e o cadastro/recuperação de
senha falha ao enviar. Para o teste, aponte para um SMTP de sandbox (por
exemplo, Mailtrap) com `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`,
`SMTP_PASSWORD` e `MAIL_FROM`. O login de demonstração não envia e-mail.

Para validar a imagem localmente antes: `make -C api docker-build`.

## 4. Vercel (web)

1. **Add New Project** → importe o repositório → **Root Directory: `web`**.
   O `web/vercel.json` fixa o framework Nuxt (`"framework": "nuxtjs"`; a
   Vercel rejeita `nuxt`; preset `vercel` do Nitro é
   detectado sozinho) e `npm ci` / `npm run build`.
2. Em **Environment Variables**, defina `NUXT_PUBLIC_API_BASE` =
   `https://<url-do-render>/api/v1` (Production e Preview). É lida em
   execução, mas redeploy após mudar.
3. Deploy. Anote o domínio de produção (`https://<projeto>.vercel.app`).

Por CLI: `cd web && vercel --prod` (a variável com `vercel env add`).

## 5. Fechar o CORS

No Render, em **Environment** do serviço `odontoluna-api`, ajuste e salve (o
serviço reinicia):

- `APP_URL` = `https://<projeto>.vercel.app` (origem principal e base dos
  links dos e-mails);
- `CORS_ORIGINS` = origens extras, separadas por vírgula (por exemplo, um
  domínio de preview da Vercel). Opcional.

Origem fora da lista não recebe `Access-Control-Allow-Origin` e o navegador
bloqueia a chamada. Não há cookies na API (o token vai em `Authorization`),
então não há `Allow-Credentials`.

## Variáveis de ambiente

**API (Render, definidas no `render.yaml`)**

| Variável | Obrigatória | Valor |
|----------|:-----------:|-------|
| `DATABASE_URL` | sim | URL do transaction pooler (passo 1) |
| `JWT_SECRET` | sim | Gerado pelo Render (≥ 32 bytes) |
| `APP_URL` | sim | Origem da web na Vercel, sem barra final |
| `CORS_ORIGINS` | não | Origens extras, separadas por vírgula |
| `PORT` | automática | Injetada pelo Render |
| `HTTP_ADDR` | não | Sobrepõe `PORT` (uso local) |
| `TRUSTED_PROXIES` | não (recomendada) | Proxies confiáveis para ler o IP do cliente. Fora do `render.yaml`: definida à mão no painel. Valor em [IP do cliente](#ip-do-cliente-na-auditoria-da-assinatura-jbk-98-jbk-153) |
| `STORAGE_ENDPOINT` `STORAGE_REGION` `STORAGE_BUCKET` `STORAGE_ACCESS_KEY_ID` `STORAGE_SECRET_ACCESS_KEY` | sim | Supabase Storage S3 (passo 1) |
| `SMTP_HOST` `SMTP_PORT` `SMTP_USERNAME` `SMTP_PASSWORD` `MAIL_FROM` | não | SMTP de sandbox |
| `NEW_RELIC_ENABLED` `NEW_RELIC_APP_NAME` `NEW_RELIC_LICENSE_KEY` `NEW_RELIC_LOG_FORWARDING_ENABLED` | não | New Relic (APM, traces, logs). Fora do `render.yaml`: definidas à mão no painel do Render. Sem `NEW_RELIC_ENABLED=true` o agente fica desligado. A licença é segredo e nunca vai ao repositório |

**Web (Vercel)**

| Variável | Valor |
|----------|-------|
| `NUXT_PUBLIC_API_BASE` | `https://<url-do-render>/api/v1` |
| `NUXT_API_BASE_SERVER` | Opcional; endereço da API só para o SSR (vazio usa o público) |

**Local (migrations e seed)**

| Variável | Valor |
|----------|-------|
| `REMOTE_DATABASE_URL` | URL do session pooler (passo 1) |

## IP do cliente na auditoria da assinatura (JBK-98, JBK-153)

A trilha de auditoria do termo de atendimento grava o IP de quem assinou. Para
esse IP não ser forjado, a API só lê cabeçalho de IP quando a conexão TCP vem
de um proxy listado em `TRUSTED_PROXIES` (CIDRs ou IPs, separados por vírgula;
um IP solto vale como `/32` ou `/128`). CIDR ou IP inválido impede a API de
subir.

- **Sem `TRUSTED_PROXIES` (padrão, dev e local):** nenhum cabeçalho é lido;
  vale o IP e a porta do socket.
- **Conexão de um proxy confiável:** vale o primeiro IP válido, nesta ordem:
  `CF-Connecting-IP` (a borda do Cloudflare sempre o sobrescreve),
  `True-Client-IP` (só sobrescrito no plano Enterprise, por isso nunca vence o
  anterior) e o último salto de `X-Forwarded-For` que não é proxy confiável
  (os saltos à esquerda dele o cliente pode forjar). Sem nenhum, vale o socket.
- **Conexão de fora dos proxies confiáveis:** os cabeçalhos são ignorados,
  mesmo com `TRUSTED_PROXIES` preenchido.

Cada valor é validado com `net/netip`; inválido é ignorado.

**No Render**, o serviço não é alcançável direto pela internet: toda conexão
chega pelo balanceador interno do Render, com endereço privado. Defina no
painel (**Environment** do `odontoluna-api`):

```
TRUSTED_PROXIES=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7
```

Sem essa variável a API continua segura, mas grava o IP do balanceador do
Render (um endereço privado) no lugar do IP de quem assinou. Depois do deploy,
assine um termo de teste e confira o rodapé do PDF: o IP precisa ser o público
de quem assinou, não um `10.x`, `172.16–31.x`, `192.168.x` ou `fc../fd..`.

Os cabeçalhos de proxy não trazem a porta de origem. Atrás do proxy
`client_port` fica nulo e o rodapé do PDF mostra só o IP; a porta só é gravada
quando o IP vem do socket (dev e local).

## Custos esperados

Valores de referência de 2026-10; confira as páginas de preço antes de criar.

| Serviço | Plano | Custo esperado no teste |
|---------|-------|-------------------------|
| Supabase | Free | US$ 0. 500 MB de banco; o projeto **pausa após cerca de 7 dias sem atividade** (retome no painel) |
| Render | Free (Web Service Docker) | US$ 0. Dorme após 15 min sem requisições (acorda em ~1 min); horas de instância gratuitas limitadas por mês |
| Vercel | Hobby | US$ 0, **uso não comercial** |

Nada disso serve de produção (API e banco dormem, Hobby não comercial, sem
backup gerenciado). Para encerrar o ambiente: apague o serviço no Render, o
projeto na Vercel e o projeto no Supabase.

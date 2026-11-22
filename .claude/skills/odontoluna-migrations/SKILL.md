---
name: odontoluna-migrations
description: >-
  Aplica e verifica migrations do OdontoLuna com a CLI goose (status, up,
  status) somente no ambiente explicitamente autorizado, local ou de teste.
  Use quando pedirem para migrar o banco, conferir pendências ou executar
  migrate up. Não use para criar migration, seed, deploy, produção, rollback
  ou merge.
---

# Executar migrations do OdontoLuna

Skill do repositório em `.claude/skills/odontoluna-migrations/SKILL.md`.
Agentes descobrem o `name` e o `description` do frontmatter. Não há registro
extra: o `skills-lock.json` do workspace trava só skill global de origem externa.

Ler ou instalar esta skill não aplica migrations e não conecta em banco.

## Como invocar

Só siga este procedimento quando o pedido autorizar, agora, aplicar ou
conferir migrations em exatamente um ambiente: `local` ou `teste`. O pedido
também indica o checkout autorizado e os identificadores esperados, sem senha
e sem URL: usuário, host, porta e nome do banco. No teste, também o projeto.
Se faltar qualquer item, pare. Não deduza.

Produção não é ambiente desta skill. Pedido de produção, pedido ambíguo
("o banco", "sobe isso") ou pedido que só menciona teste no meio de uma
negação: pare. Autorização de teste não autoriza produção.

## Limites

- Não faça deploy, merge, seed, rollback, reset nem mudança de código ou
  schema como efeito colateral.
- Não interprete schema aplicado como aceite funcional nem como resolução de
  risco de PR.
- Se houver risco de perda de dado e o backup não estiver confirmado no
  pedido, pare.
- Não clone outro checkout. Não crie remote. Não grave credencial em arquivo
  do git, log commitado, commit ou descrição de PR.

## Contrato da CLI

Conferido em `api/cmd/cli/main.go`, `api/Makefile` e `docs/deploy-teste.md`.

- O comando válido é `go run ./cmd/cli migrate status` ou `migrate up`, com o
  diretório atual em `<checkout>/api`. As migrations saem de `db/migrations`,
  relativo a esse diretório. Fora de `api/`, pare.
- A CLI lê só `DATABASE_URL` no ambiente do processo (`caarlos0/env`). Não lê
  arquivo sozinha. Não existe `API_DATABASE_URL` neste repositório. Não crie
  essa variável e não copie a URL da API para a URL de migration: no teste
  hospedado são conexões diferentes.
- `make -C api migrate` inclui `../.env`, exporta as variáveis e só executa
  `up`. Esse atalho é o banco local do `.env`. Não use para o teste
  hospedado.
- `make -C api migrate-remote` só executa `up`. A receita que define
  `DATABASE_URL` não tem `@`; o Make imprime a linha com a URL já expandida.
  Não use esse alvo.
- `migrate down` existe. Esta skill não o executa.
- O `status` escreve uma linha por migration: a primeira coluna é `pending`
  ou um timestamp UTC `YYYY-MM-DDTHH:MM:SSZ`; a segunda é o arquivo. O `up`
  escreve uma linha por migration aplicada, ou `nada a fazer`. Erro sai no
  stdout JSON (`cli failed`) e pode incluir a URL. Saída bruta não se mostra.
- Migration fora de ordem é recusada. Isso é parada, não retry.
- No teste Supabase, migration usa a conexão de sessão (porta `5432`). A
  porta `6543` é o pooler transacional da API; o goose não completa nele.
  Não reescreva a porta no arquivo de segredo. Se a URL não for a de sessão,
  pare.

## Preparação

1. Confirme o checkout com `git rev-parse --show-toplevel`. Tem de ser o
   `<checkout autorizado>`. Se não der para saber qual máquina ou qual
   checkout é este, pare.
2. Anote branch, commit, upstream e `git status --short`. Preserve o que
   estiver sujo. Não use `reset`, `stash`, `clean`, `restore` nem checkout de
   caminhos. Não rode `git remote -v`. Se a saída de um comando tiver
   userinfo (`://`, credencial e `@` antes do host), não mostre essa saída.
   `web/.nuxtrc`, se aparecer, fica como está e entra no registro final. Não
   atribua sujeira local à migration.
3. Fast-forward de `develop` só se o pedido autorizar aplicar a revisão já
   mergeada e o worktree estiver limpo: `git switch develop` (se precisar) e
   `git pull --ff-only origin develop`. Se divergir, pare. Não faça merge,
   rebase nem force. Worktree sujo não recebe pull. Se a autorização for o
   checkout atual, não atualize o git.
4. Confirme que cada arquivo de migration pretendido existe em
   `api/db/migrations` deste checkout. Não aplique arquivo inesperado.

## Credenciais e destino

Segredos ficam fora do git, numa fonte que o pedido já autorizou. O caminho
não está nesta skill. Identificadores esperados também ficam fora do git, em
outro arquivo, modo `0600`, preenchido só com o que o pedido informou. Não
copie usuário, host, porta ou nome do banco a partir da URL: a comparação
deixaria de provar alguma coisa.

Formato, com placeholders:

```text
label=local
user=<usuário esperado>
host=<host de loopback esperado>
port=<porta esperada>
dbname=<banco esperado>
```

```text
label=teste
user=<usuário esperado>
project=<projeto esperado>
host=<host esperado>
port=5432
dbname=<banco esperado>
```

Regras que o runner aplica, e que dispensam continuar se falharem:

- `label` é `local` ou `teste` e combina com o pedido.
- `local`: o segredo é exatamente `<checkout>/.env`, chave `DATABASE_URL`.
  Host da URL e host esperado são loopback (`localhost`, `127.0.0.1` ou
  `::1`).
- `teste`: o segredo não é o `.env` do checkout nem qualquer arquivo dentro
  dele. Chave `REMOTE_DATABASE_URL`. O usuário é `postgres.` mais o projeto
  esperado. Host não é loopback. Porta efetiva e porta esperada são `5432`.
- Arquivo de identificadores fora do checkout, diferente do arquivo de
  segredo. Chave repetida, URL incompleta ou identificador faltando: pare.
- A URL vai para o processo filho, sem alteração, só na variável
  `DATABASE_URL`. Não use `source`. Não exporte a URL no shell pai. Não
  coloque a URL, a senha nem o conteúdo do arquivo em comando, eco ou log.
- Não imprima `env`, o arquivo, a URL nem a senha. No macOS, o PATH do filho
  ganha `/opt/homebrew/bin:/usr/local/bin` na frente. Se `go` ou `python3`
  não existir, pare. Não instale ferramenta e não mude código para isso.

Copie o programa abaixo para um arquivo temporário fora do repositório e
execute `python3 <runner> status` ou `python3 <runner> up`. Não grave o
runner no checkout. Não altere o programa. Defina `MIGRATION_CHECKOUT`,
`MIGRATION_ENV_FILE` e `MIGRATION_EXPECT_FILE` no ambiente desse processo,
sem ecoar os valores.

```python
#!/usr/bin/env python3
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit

def stop(word):
    sys.stdout.write(word + "\n")
    raise SystemExit(2)

def parse_env_file(path):
    values = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.startswith("export "):
            line = line[len("export "):].strip()
        if "=" not in line:
            stop("destino incerto")
        key, value = line.split("=", 1)
        key = key.strip()
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in "'\"":
            value = value[1:-1]
        if not key or key in values:
            stop("destino incerto")
        values[key] = value
    return values

def loopback(host):
    return host.lower() in {"localhost", "127.0.0.1", "::1"}

def main():
    if len(sys.argv) != 2 or sys.argv[1] not in {"status", "up"}:
        stop("destino incerto")
    action = sys.argv[1]
    try:
        checkout = Path(os.environ["MIGRATION_CHECKOUT"]).expanduser().resolve()
        secret = Path(os.environ["MIGRATION_ENV_FILE"]).expanduser().resolve()
        expect = Path(os.environ["MIGRATION_EXPECT_FILE"]).expanduser().resolve()
    except (KeyError, OSError):
        stop("destino incerto")
    if not checkout.is_dir() or not secret.is_file() or not expect.is_file():
        stop("destino incerto")
    if secret == expect:
        stop("destino incerto")
    try:
        expect.relative_to(checkout)
    except ValueError:
        pass
    else:
        stop("destino incerto")
    top = subprocess.run(
        ["git", "-C", str(checkout), "rev-parse", "--show-toplevel"],
        capture_output=True,
    )
    if top.returncode != 0:
        stop("destino incerto")
    if Path(top.stdout.decode("utf-8", "replace").strip()).resolve() != checkout:
        stop("destino incerto")
    expected = parse_env_file(expect)
    label = expected.get("label", "")
    if label not in {"local", "teste"}:
        stop("destino incerto")
    required = ["user", "host", "port", "dbname"]
    if label == "teste":
        required.append("project")
    if any(not expected.get(key) for key in required):
        stop("destino incerto")
    local_env = (checkout / ".env").resolve()
    if label == "local":
        if secret != local_env:
            stop("destino incerto")
        secret_key = "DATABASE_URL"
    else:
        if secret == local_env or checkout in secret.parents:
            stop("destino incerto")
        secret_key = "REMOTE_DATABASE_URL"
    loaded = parse_env_file(secret)
    url = loaded.get(secret_key, "")
    if not url or any(ch.isspace() for ch in url):
        stop("destino incerto")
    try:
        parsed = urlsplit(url)
        port = str(parsed.port) if parsed.port is not None else "5432"
    except ValueError:
        stop("destino incerto")
    if parsed.scheme not in {"postgres", "postgresql"} or not parsed.hostname:
        stop("destino incerto")
    if not parsed.username:
        stop("destino incerto")
    parts = [part for part in parsed.path.split("/") if part]
    if len(parts) != 1:
        stop("destino incerto")
    user = unquote(parsed.username)
    host = parsed.hostname
    dbname = unquote(parts[0])
    if label == "teste":
        user_ok = user == expected["user"] and user == "postgres." + expected["project"]
        shape_ok = (not loopback(host)) and port == "5432" and expected["port"] == "5432"
        if not parsed.password:
            stop("destino incerto")
    else:
        user_ok = user == expected["user"]
        shape_ok = loopback(host) and loopback(expected["host"])
    host_ok = host.lower() == expected["host"].lower()
    port_ok = port == expected["port"]
    db_ok = dbname == expected["dbname"]
    if not (user_ok and host_ok and port_ok and db_ok and shape_ok):
        stop("destino divergente")
    child = os.environ.copy()
    if sys.platform == "darwin":
        prefix = "/opt/homebrew/bin" + os.pathsep + "/usr/local/bin"
        child["PATH"] = prefix + os.pathsep + child.get("PATH", "")
    go = shutil.which("go", path=child.get("PATH"))
    if not go:
        stop("go ausente")
    api = checkout / "api"
    if not (api / "db" / "migrations").is_dir():
        stop("destino incerto")
    child["DATABASE_URL"] = url
    proc = subprocess.run(
        [go, "run", "./cmd/cli", "migrate", action],
        cwd=api,
        env=child,
        capture_output=True,
    )
    raw = proc.stdout + proc.stderr
    secrets = [url.encode("utf-8")]
    if parsed.password:
        secrets.append(parsed.password.encode("utf-8"))
        secrets.append(unquote(parsed.password).encode("utf-8"))
    for secret_bytes in secrets:
        if secret_bytes:
            raw = raw.replace(secret_bytes, b"[redigido]")
    text = raw.decode("utf-8", "replace")
    text = re.sub(r"postgres(?:ql)?://\S+", "[redigido]", text, flags=re.IGNORECASE)
    password = unquote(parsed.password) if parsed.password else ""
    leaked = "postgres://" in text.lower() or "postgresql://" in text.lower()
    if password and password in text:
        leaked = True
    sys.stdout.write("destino ok\n")
    if leaked:
        sys.stdout.write("saida suprimida\n")
    else:
        sys.stdout.write(text)
    raise SystemExit(proc.returncode)

if __name__ == "__main__":
    try:
        main()
    except SystemExit:
        raise
    except Exception:
        sys.stdout.write("destino incerto\n")
        raise SystemExit(2)
```

`destino incerto` e `destino divergente` saem com código 2 e sem chamar
`go`. `go ausente` também não chama a CLI. `destino ok` significa que a
identidade bateu; o código de saída seguinte é o da CLI. `saida suprimida`
significa que a redação não ficou confiável: não invente o resultado e não
repita o `up`.

## Execução

1. Rode o runner com `status`. Separe as linhas de status do restante. Se o
   conjunto `pending` não for exatamente o conjunto autorizado, pare. Liste
   só nomes de arquivo. Não rode `up`.
2. Rode o runner com `up` uma vez. Não rode de novo neste passo.
3. Rode o runner com `status` outra vez. Cada migration autorizada precisa
   estar fora de `pending`. Não pode haver `pending` novo.
4. `nada a fazer` no `up`, com o status final já aplicado, é conclusão. Não
   repita o `up`.

## Falha

Não execute `migrate down`, não apague versão do goose e não repita o `up`
no escuro.

1. Guarde o código de saída. Não mostre stdout bruto.
2. Se a saída foi `saida suprimida` ou o `status` seguinte não puder ser
   lido, pare.
3. Rode `status` uma vez, no mesmo destino. Se esse `status` falhar, pare.
4. Se as migrations autorizadas já não estão `pending` e não há pendência
   nova, registre que o `up` ficou incerto e o status final as mostra
   aplicadas. Não rode `up` de novo.
5. Se continuam `pending` e a saída redigida indica perda de conexão ou
   timeout, um único `up` adicional é permitido. Feche com `status`.
6. Erro de SQL, versão fora de ordem ou qualquer outro caso: pare, sem outro
   `up`.

## Registro

Registre commit, `local` ou `teste`, nomes de arquivo, códigos de saída e o
horário em `America/Sao_Paulo`. Não registre URL, senha, token, host, projeto
nem caminho absoluto. Informe a sujeira local que permanecer, inclusive
`web/.nuxtrc` quando estiver no `git status`.

Diga o que não foi feito. Deploy, produção, seed e validação funcional da
aplicação são ações separadas. Schema aplicado não fecha essas ações.

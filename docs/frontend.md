# Frontend

Detalhe da antiga §10 do [`AGENTS.md`](../AGENTS.md). Regras visuais
completas em [design-system.md](design-system.md).

## Convenções

- Nuxt 4 + Nuxt UI 4 + TypeScript strict, **um único app**, sem layers
  ([ADR 0003](adr/0003-nuxt-4.md)).
- Textos em pt-BR direto nos componentes (sem biblioteca de i18n).
- Chamadas à API somente via `useApi()` (injeta token, renova com refresh,
  converte erro da API). Um composable por domínio: `usePatients()`,
  `useAppointments()`.
- Tipos da API em `app/types/`, espelhando os DTOs do backend.
- Controle por papel: `useAuth().hasRole('admin')` em menus, botões e
  middleware de página. O backend é quem garante o acesso; o frontend só
  esconde.
- Formatação sempre por `app/utils/format.ts`: `formatMoney(cents)`,
  `formatCPF`, `formatPhone`, `formatDate`.
- Componentes de tela usam os componentes de `app/components/ui/` e os tokens
  de `app/assets/css/tokens.css`; nada de cores ou espaçamentos soltos
  (princípios e tokens em [design-system.md](design-system.md)).

## Verificação no navegador (obrigatória)

Toda mudança que altera tela (`web/app/pages`, `components`, `layouts`,
`middleware`, `assets/css`, `app.config.ts`) é verificada no navegador com a
skill `playwright-skill` do plugin `dev-harness@jardelkuhnen-marketplace`
(declarado em `.claude/settings.json`) antes do PR.
Testes de unidade não substituem esta verificação.

1. Subir o ambiente (`docker compose up -d`, `make -C api migrate seed`) e
   usar `TARGET_URL=http://localhost:3000` (o app web; a API em `:8080` não
   é alvo). Em worktree, use a `WEB_PORT` do `.env`
   ([dev-environment.md](dev-environment.md)).
2. Entrar com o login de demonstração (`admin@demo.odontoluna.dev` /
   `demo1234`) passado por variável de ambiente (`TEST_EMAIL`,
   `TEST_PASSWORD`), nunca fixo no script.
3. Em cada tela alterada, conferir: carrega sem erro no console, mostra os
   dados esperados, a ação principal funciona (salvar, filtrar, mudar
   estado) e menus e botões respeitam o papel. Depois de cada `goto`,
   esperar `page.waitForLoadState('networkidle')` antes de interagir: sem
   isso, o clique chega antes da hidratação do Nuxt e o formulário não é
   tratado pelo app.
4. Capturar a tela em desktop (1440×900) e celular (390×844).
5. Scripts e capturas ficam fora do repositório (em `/tmp`, como manda a
   skill).
6. No PR, em "Como testar", listar as telas verificadas e o resultado.

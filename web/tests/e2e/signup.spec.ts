import { expect, test, type Page } from '@playwright/test'

// Cadastro, confirmação de e-mail e nova senha com a API simulada no
// navegador. O fluxo com e-mail de verdade (mailpit) é conferido à mão.

type Handler = (body: Record<string, unknown>) => { status: number, body?: unknown }

async function mockApi(page: Page, handlers: Record<string, Handler>) {
  const calls: string[] = []
  await page.route('**/api/v1/**', async (route) => {
    const req = route.request()
    if (req.method() === 'OPTIONS') return route.fulfill({ status: 204 })
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    calls.push(`${req.method()} ${path}`)
    const res = handlers[path]?.(req.postDataJSON() ?? {})
      ?? { status: 404, body: { error: { code: 'not_found', message: 'Registro não encontrado' } } }
    return route.fulfill({
      status: res.status,
      contentType: 'application/json',
      body: res.body === undefined ? '' : JSON.stringify(res.body)
    })
  })
  return calls
}

async function hydrated(page: Page) {
  await page.waitForFunction(() => {
    const w = window as unknown as { useNuxtApp?: () => { isHydrating?: boolean } }
    return w.useNuxtApp?.().isHydrating === false
  })
}

async function fillSignup(page: Page, email: string) {
  await page.getByLabel('Nome da clínica').fill('Clínica Sorriso')
  await page.getByLabel('Número do documento').fill('11.222.333/0001-81')
  await page.getByLabel('Seu nome').fill('Ana Souza')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha', { exact: true }).fill('segredo123')
  await page.getByLabel('Confirmar senha').fill('segredo123')
}

test('cadastro mostra erros por campo e depois pede a confirmação do e-mail', async ({ page }) => {
  const calls = await mockApi(page, {
    '/auth/signup': (body) => {
      const admin = body.admin as { email: string, name: string }
      if (admin.email === 'usado@clinica.com.br') {
        return { status: 409, body: { error: { code: 'conflict', message: 'Já existe um usuário com este e-mail' } } }
      }
      return {
        status: 201,
        body: { data: { clinic: { id: 'c1', trade_name: 'Clínica Sorriso' }, admin: { id: 'u1', name: admin.name, email: admin.email } } }
      }
    },
    '/auth/resend-verification': () => ({ status: 204 })
  })

  await page.goto('/login')
  await hydrated(page)
  await page.getByRole('link', { name: 'Criar conta' }).click()
  await expect(page).toHaveURL(/\/signup$/)

  // Validação no navegador: nada vai para a API.
  await page.getByRole('button', { name: 'Criar conta' }).click()
  await expect(page.getByText('Campo obrigatório')).toHaveCount(3)
  await expect(page.getByText('Informe o e-mail')).toBeVisible()
  expect(calls).toEqual([])

  await fillSignup(page, 'usado@clinica.com.br')
  await page.getByRole('button', { name: 'Criar conta' }).click()
  await expect(page.getByText('Já existe um usuário com este e-mail')).toBeVisible()

  await page.getByLabel('E-mail').fill('ana@clinica.com.br')
  await expect(page.getByText('Já existe um usuário com este e-mail')).toHaveCount(0)
  await page.getByRole('button', { name: 'Criar conta' }).click()
  await expect(page.getByRole('heading', { name: 'Confirme seu e-mail' })).toBeVisible()
  await expect(page.getByText('ana@clinica.com.br')).toBeVisible()

  await page.getByRole('button', { name: 'Reenviar e-mail' }).click()
  await expect(page.getByText('E-mail reenviado').first()).toBeVisible()
  expect(calls).toContain('POST /auth/resend-verification')
})

test('link de confirmação válido e expirado', async ({ page }) => {
  await mockApi(page, {
    '/auth/verify-email': body => body.token === 'ok'
      ? { status: 204 }
      : { status: 422, body: { error: { code: 'token_expired', message: 'Link expirado. Solicite um novo.' } } },
    '/auth/resend-verification': () => ({ status: 204 })
  })

  await page.goto('/verify-email?token=ok')
  await expect(page.getByText('E-mail confirmado. Agora você já pode entrar.')).toBeVisible()

  await page.goto('/verify-email?token=velho')
  await expect(page.getByRole('alert')).toHaveText('Link expirado. Solicite um novo.')
  await hydrated(page)
  await page.getByLabel('E-mail').fill('ana@clinica.com.br')
  await page.getByRole('button', { name: 'Reenviar link' }).click()
  await expect(page.getByText('enviamos um novo link')).toBeVisible()
})

test('esqueci a senha e nova senha', async ({ page }) => {
  const calls = await mockApi(page, {
    '/auth/forgot-password': () => ({ status: 204 }),
    '/auth/reset-password': body => body.token === 'ok'
      ? { status: 204 }
      : { status: 422, body: { error: { code: 'token_used', message: 'Este link já foi usado.' } } }
  })

  await page.goto('/login')
  await hydrated(page)
  await page.getByRole('link', { name: 'Esqueci minha senha' }).click()
  await expect(page).toHaveURL(/\/forgot-password$/)
  await page.getByLabel('E-mail').fill('ana')
  await page.getByRole('button', { name: 'Enviar link' }).click()
  await expect(page.getByText('E-mail inválido')).toBeVisible()
  await page.getByLabel('E-mail').fill('ana@clinica.com.br')
  await page.getByRole('button', { name: 'Enviar link' }).click()
  await expect(page.getByText('você vai receber o link em instantes')).toBeVisible()
  expect(calls).toEqual(['POST /auth/forgot-password'])

  await page.goto('/reset-password?token=ok')
  await hydrated(page)
  await page.getByLabel('Senha nova').fill('curta')
  await page.getByLabel('Confirmar senha').fill('outra')
  await page.getByRole('button', { name: 'Salvar senha' }).click()
  await expect(page.getByText('Deve ter no mínimo 8 caracteres')).toBeVisible()
  await expect(page.getByText('As senhas não conferem')).toBeVisible()
  await page.getByLabel('Senha nova').fill('segredo123')
  await page.getByLabel('Confirmar senha').fill('segredo123')
  await page.getByRole('button', { name: 'Salvar senha' }).click()
  await expect(page.getByText('Senha alterada. Entre com a senha nova.')).toBeVisible()

  await page.goto('/reset-password?token=usado')
  await hydrated(page)
  await page.getByLabel('Senha nova').fill('segredo123')
  await page.getByLabel('Confirmar senha').fill('segredo123')
  await page.getByRole('button', { name: 'Salvar senha' }).click()
  await expect(page.getByRole('alert')).toHaveText('Este link já foi usado.')
  await expect(page.getByRole('link', { name: 'Solicitar novo link' })).toBeVisible()

  await page.goto('/reset-password')
  await expect(page.getByRole('alert')).toHaveText('Link inválido. Solicite um novo.')
})

test('erro da API sem campo aparece na tela', async ({ page }) => {
  const tooMany = { status: 429, body: { error: { code: 'too_many_requests', message: 'Muitas tentativas. Aguarde um pouco.' } } }
  await mockApi(page, {
    '/auth/forgot-password': () => tooMany,
    '/auth/verify-email': () => ({ status: 422, body: { error: { code: 'token_used', message: 'Este link já foi usado.' } } }),
    '/auth/resend-verification': () => tooMany,
    '/auth/reset-password': () => ({ status: 422, body: { error: { code: 'validation_error', message: 'Dados inválidos', fields: { token: 'Campo obrigatório' } } } })
  })

  await page.goto('/forgot-password')
  await hydrated(page)
  await page.getByLabel('E-mail').fill('ana@clinica.com.br')
  await page.getByRole('button', { name: 'Enviar link' }).click()
  await expect(page.getByRole('alert')).toHaveText('Muitas tentativas. Aguarde um pouco.')

  await page.goto('/verify-email?token=velho')
  await expect(page.getByRole('alert')).toHaveText('Este link já foi usado.')
  await hydrated(page)
  await page.getByLabel('E-mail').fill('ana@clinica.com.br')
  await page.getByRole('button', { name: 'Reenviar link' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'Muitas tentativas' })).toBeVisible()

  // Campo que a tela não tem: vira falha do link, não some.
  await page.goto('/reset-password?token=ok')
  await hydrated(page)
  await page.getByLabel('Senha nova').fill('segredo123')
  await page.getByLabel('Confirmar senha').fill('segredo123')
  await page.getByRole('button', { name: 'Salvar senha' }).click()
  await expect(page.getByRole('alert')).toHaveText('Dados inválidos')
  await expect(page.getByRole('link', { name: 'Solicitar novo link' })).toBeVisible()
})

test('páginas com token não repassam a URL em Referer', async ({ page }) => {
  await mockApi(page, { '/auth/verify-email': () => ({ status: 204 }) })
  for (const path of ['/verify-email?token=ok', '/reset-password?token=ok']) {
    await page.goto(path)
    await expect(page.locator('meta[name="referrer"]')).toHaveAttribute('content', 'no-referrer')
  }
})

test('quem já entrou não vê cadastro nem esqueci a senha', async ({ page }) => {
  const user = { id: 'u1', name: 'Ana Admin', email: 'admin@demo.odontoluna.dev', role: 'admin', cro: null }
  await mockApi(page, {
    '/auth/login': () => ({ status: 200, body: { data: { access_token: 'a', refresh_token: 'r', expires_in: 900, user } } }),
    '/me': () => ({ status: 200, body: { data: { user, clinic: { id: 'c1', trade_name: 'Clínica Demo' } } } })
  })
  await page.goto('/login')
  await hydrated(page)
  await page.getByLabel('E-mail').fill(user.email)
  await page.getByLabel('Senha').fill('demo1234')
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page).toHaveURL(/\/$/)

  // Navegação no cliente: o middleware roda sem SSR (a API simulada não chega ao servidor).
  for (const path of ['/signup', '/forgot-password']) {
    await page.evaluate(p => (window as unknown as { useNuxtApp: () => { $router: { push: (p: string) => Promise<void> } } }).useNuxtApp().$router.push(p), path)
    await expect(page).toHaveURL(/\/$/)
  }
})

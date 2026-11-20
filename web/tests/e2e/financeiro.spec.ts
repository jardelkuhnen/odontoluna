import { expect, test, type Locator, type Page } from '@playwright/test'

// Fluxos do Financeiro (JBK-129) contra a API de verdade, com o seed de
// demonstração (`make -C api migrate seed`). O seed é relativo ao dia em que
// rodou, então nada aqui assume data ou valor fixo: o teste lê o que a tela
// mostra e confere a mudança. Um teste não depende de outro nem de dado
// deixado por outro; o que cria leva um sufixo único.
//
//   E2E_REAL_API=1 E2E_BASE_URL=http://localhost:3000 TEST_PASSWORD=... npm run e2e -- financeiro
//
// "A receber" recebe de verdade: cada rodada consome uma parcela vencida ou de
// hoje do seed. Para voltar ao estado inicial, recrie o banco e semeie de novo.
const realApi = !!process.env.E2E_REAL_API
const password = process.env.TEST_PASSWORD ?? ''

test.skip(!realApi || !password, 'Precisa de E2E_REAL_API=1 e TEST_PASSWORD (API de verdade com o seed de demonstração).')

const EMAIL = {
  admin: 'admin@demo.odontoluna.dev',
  reception: 'recepcao@demo.odontoluna.dev',
  dentist: 'dentista@demo.odontoluna.dev'
} as const

async function login(page: Page, email: string) {
  await page.goto('/login')
  await page.waitForLoadState('networkidle')
  await page.getByLabel('E-mail').fill(email)
  await page.getByLabel('Senha').fill(password)
  await page.getByRole('button', { name: 'Entrar' }).click()
  await expect(page).not.toHaveURL(/\/login/)
}

async function openFinance(page: Page, path: '/finance/receivables' | '/finance/payables') {
  await page.goto(path)
  await page.waitForLoadState('networkidle')
  await expect(page.getByRole('heading', { name: 'Financeiro', level: 1 })).toBeVisible()
  // O aviso de estoque baixo (admin e recepção) cobre o canto das ações do cabeçalho.
  const lowStock = page.getByTestId('low-stock-dismiss')
  if (await lowStock.isVisible()) await lowStock.click()
}

/** "R$ 1.234,56" → 123456 (o Intl usa espaço não separável). */
function cents(text: string): number {
  const digits = text.replace(/[^\d,-]/g, '').replace(',', '.')
  return Math.round(parseFloat(digits) * 100)
}

/** Data `YYYY-MM-DD` em America/Sao_Paulo, `plusDays` dias depois de hoje. */
function saoPauloDate(plusDays = 0): string {
  const fmt = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Sao_Paulo', year: 'numeric', month: '2-digit', day: '2-digit' })
  const base = new Date(`${fmt.format(new Date())}T12:00:00Z`)
  base.setUTCDate(base.getUTCDate() + plusDays)
  return base.toISOString().slice(0, 10)
}

/** O cabeçalho renderiza as ações duas vezes (desktop e celular); só uma aparece. */
function visibleTestId(page: Page, id: string): Locator {
  return page.locator(`[data-testid="${id}"]:visible`)
}

function indicator(page: Page, testid: string, label: string | RegExp): Locator {
  return page.getByTestId(testid).locator('div').filter({ has: page.locator('dt', { hasText: label }) }).first()
}

async function indicatorCents(page: Page, testid: string, label: string | RegExp): Promise<number> {
  return cents(await indicator(page, testid, label).locator('dd').first().innerText())
}

/** Quantidade e soma do cabeçalho de um grupo ("4 parcelas · R$ 1.550,00"). */
async function groupTotals(group: Locator): Promise<{ count: number, totalCents: number }> {
  const text = (await group.locator('span').last().innerText()).trim()
  const [count = '0', total = ''] = text.split('·')
  return { count: parseInt(count, 10), totalCents: cents(total) }
}

/** Soma do rodapé da lista ("Total: R$ 5.495,00") e a quantidade do texto ("10 parcelas em aberto"). */
async function footerTotals(page: Page, prefix: string): Promise<{ count: number, totalCents: number, text: string }> {
  const footer = page.getByTestId(`${prefix}-footer`)
  await expect(footer).toBeVisible()
  const text = (await footer.locator('span').first().innerText()).trim()
  const total = await footer.locator('span').last().innerText()
  return { count: parseInt(text, 10), totalCents: cents(total), text }
}

test.describe('Financeiro: A receber', () => {
  test('recepção vê indicadores e lista, recebe uma parcela e exporta o CSV', async ({ page }) => {
    await login(page, EMAIL.reception)
    await openFinance(page, '/finance/receivables')

    // Só "A receber": recepção não tem a aba "A pagar".
    const tabs = page.getByTestId('finance-tabs')
    await expect(tabs.getByText('A receber')).toBeVisible()
    await expect(tabs.getByText('A pagar')).toHaveCount(0)

    // Indicadores e lista do seed.
    for (const label of ['Vencido', 'Vence hoje', 'Próximos 7 dias', /Recebido em/]) {
      await expect(indicator(page, 'receivables-indicators', label)).toBeVisible()
    }
    const rows = page.getByTestId('receivable-row')
    await expect(rows.first()).toBeVisible()
    await expect(page.getByTestId('receivables-footer')).toContainText('em aberto')

    // Primeira linha de "Vencidas" ou, sem vencidas, de "Hoje": é a que o indicador acompanha.
    const overdue = page.getByTestId('receivables-group-overdue')
    const dueToday = page.getByTestId('receivables-group-due_today')
    const hasOverdue = await overdue.count() > 0
    test.skip(!hasOverdue && await dueToday.count() === 0, 'O seed não tem parcela vencida nem de hoje para receber.')
    const group = hasOverdue ? overdue : dueToday
    const label = hasOverdue ? 'Vencido' : 'Vence hoje'

    const groupBefore = await groupTotals(group)
    const indicatorBefore = await indicatorCents(page, 'receivables-indicators', label)
    const footerBefore = await footerTotals(page, 'receivables')
    expect(indicatorBefore).toBe(groupBefore.totalCents)

    // A primeira linha depois do cabeçalho do grupo; as linhas são irmãs dele.
    const row = group.locator('xpath=following-sibling::*[1]')
    await expect(row).toHaveAttribute('data-testid', 'receivable-row')
    const patient = (await row.locator('div.font-medium').first().innerText()).trim()
    const rowCents = cents(await row.locator('span.text-right').innerText())
    expect(rowCents).toBeGreaterThan(0)

    // Modal "Registrar recebimento", já com o valor em aberto da linha.
    await row.getByTestId('receivable-receive').click()
    const modal = page.getByRole('dialog')
    await expect(modal.getByRole('heading', { name: 'Registrar recebimento' })).toBeVisible()
    await expect(modal.getByText(patient)).toBeVisible()
    await expect(modal.getByTestId('payment-amount')).toHaveValue(/\d/)
    expect(cents(await modal.getByTestId('payment-amount').inputValue())).toBe(rowCents)
    await modal.getByRole('button', { name: 'Registrar' }).click()
    await expect(page.getByText('Recebimento registrado', { exact: true })).toBeVisible()
    await expect(modal).toBeHidden()

    // Linha, grupo, indicador e rodapé refletem o recebimento.
    await expect.poll(async () => (await footerTotals(page, 'receivables')).totalCents)
      .toBe(footerBefore.totalCents - rowCents)
    expect((await footerTotals(page, 'receivables')).count).toBe(footerBefore.count - 1)
    if (groupBefore.count === 1) {
      await expect(group).toHaveCount(0)
    } else {
      await expect.poll(async () => (await groupTotals(group)).totalCents).toBe(groupBefore.totalCents - rowCents)
      expect((await groupTotals(group)).count).toBe(groupBefore.count - 1)
    }
    await expect.poll(() => indicatorCents(page, 'receivables-indicators', label)).toBe(indicatorBefore - rowCents)

    // Exportar: baixa o CSV do filtro atual, com cabeçalho e uma linha por conta em aberto.
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      visibleTestId(page, 'receivables-export').click()
    ])
    expect(download.suggestedFilename()).toBe(`contas-a-receber-${saoPauloDate()}.csv`)
    const stream = await download.createReadStream()
    const chunks: Buffer[] = []
    for await (const chunk of stream) chunks.push(chunk as Buffer)
    const raw = Buffer.concat(chunks).toString('utf-8')
    const csv = raw.startsWith(String.fromCharCode(0xFEFF)) ? raw.slice(1) : raw
    const lines = csv.split(/\r?\n/).filter(Boolean)
    expect(lines[0]).toBe('Paciente;Origem;Vencimento;Valor (R$);Forma;Situação;Recebimento')
    expect(lines.length - 1).toBe(footerBefore.count - 1)
  })

  test('dentista não acessa o Financeiro (nem vê Contas no menu)', async ({ page }) => {
    await login(page, EMAIL.dentist)
    await expect(page.getByRole('link', { name: 'Contas', exact: true })).toHaveCount(0)
    await page.goto('/finance/receivables')
    await page.waitForLoadState('networkidle')
    await expect(page).toHaveURL(/\/$/)
  })

  test('recepção não abre "A pagar"', async ({ page }) => {
    await login(page, EMAIL.reception)
    await page.goto('/finance/payables')
    await page.waitForLoadState('networkidle')
    await expect(page).toHaveURL(/\/$/)
  })
})

test.describe('Financeiro: A pagar', () => {
  test('admin cria uma conta, paga e desfaz', async ({ page }) => {
    const description = `E2E conta ${Date.now()}`
    await login(page, EMAIL.admin)
    await openFinance(page, '/finance/payables')
    await expect(page.getByTestId('finance-tabs').getByText('A pagar')).toBeVisible()
    for (const label of ['Vencido', 'Vence hoje', 'Próximos 7 dias', /Pago em/]) {
      await expect(indicator(page, 'payables-indicators', label)).toBeVisible()
    }

    // Nova conta a pagar: vencimento amanhã, "Em 1 dia" no grupo "Próximos dias".
    await visibleTestId(page, 'payables-new').click()
    const modal = page.getByRole('dialog')
    await expect(modal.getByRole('heading', { name: 'Nova conta a pagar' })).toBeVisible()
    await modal.getByTestId('payable-description').fill(description)
    await modal.getByTestId('payable-supplier').fill('Fornecedor E2E')
    await modal.getByTestId('payable-amount').fill('123,45')
    await modal.getByTestId('payable-due-date').fill(saoPauloDate(1))
    await modal.getByTestId('payable-submit').click()
    await expect(page.getByText('Conta criada', { exact: true })).toBeVisible()
    await expect(modal).toBeHidden()

    // Busca isola a conta criada: só ela na lista.
    await page.getByTestId('payables-search').locator('input').fill(description)
    const row = page.getByTestId('payable-row').filter({ hasText: description })
    await expect(row).toHaveCount(1)
    await expect(page.getByTestId('payable-row')).toHaveCount(1)
    await expect(row).toContainText('R$ 123,45')
    await expect(row).toContainText('Em 1 dia')
    await expect(page.getByTestId('payables-group-upcoming')).toContainText('Próximos dias')

    // Pagar: sai de "Em aberto" e o aviso traz "Desfazer".
    await row.getByTestId('payable-pay').click()
    await expect(page.getByText('Conta paga', { exact: true })).toBeVisible()
    await expect(page.getByTestId('payable-row')).toHaveCount(0)

    // Em "Pagas", o rodapé nomeia o mês (JBK-140) e a conta aparece como paga.
    await page.getByTestId('payables-status').getByRole('tab', { name: 'Pagas' }).click()
    await expect(page.getByTestId('payable-row').filter({ hasText: description })).toContainText('Paga')
    await expect(page.getByTestId('payables-footer')).toContainText(/contas? pagas? em [a-zç]+/)

    // Desfazer pelo aviso: a conta volta a "Em aberto".
    await page.getByRole('button', { name: 'Desfazer' }).click()
    await expect(page.getByText('Pagamento desfeito', { exact: true })).toBeVisible()
    await page.getByTestId('payables-status').getByRole('tab', { name: 'Em aberto' }).click()
    await expect(page.getByTestId('payable-row').filter({ hasText: description })).toContainText('Em 1 dia')
  })

  test('admin exporta o CSV de "A pagar"', async ({ page }) => {
    await login(page, EMAIL.admin)
    await openFinance(page, '/finance/payables')
    const [download] = await Promise.all([
      page.waitForEvent('download'),
      visibleTestId(page, 'payables-export').click()
    ])
    expect(download.suggestedFilename()).toBe(`contas-a-pagar-${saoPauloDate()}.csv`)
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  defaultPayableFilter, emptyPayableForm, filterToQuery, formToPayableInput, payableFormErrors, PAYABLE_PAGE_SIZE,
  usePayables
} from '~/composables/usePayables'
import type { PayableForm } from '~/composables/usePayables'
import type { PayableInput } from '~/types/payables'
import { stubUseApi } from '../helpers/api'

const form = (patch: Partial<PayableForm> = {}): PayableForm => ({
  ...emptyPayableForm(), description: 'Aluguel da sala', amount: '5.200,00', due_date: '2026-12-05', ...patch
})

describe('defaultPayableFilter', () => {
  it('em aberto, próximos 30 dias, sem categoria nem busca', () => {
    expect(defaultPayableFilter()).toEqual({ status: 'open', due: '30d', category: '', q: '' })
  })
})

describe('filterToQuery', () => {
  it('omite categoria e busca vazias', () => {
    expect(filterToQuery(defaultPayableFilter())).toEqual({ status: 'open', due: '30d' })
  })

  it('envia categoria e busca aparada', () => {
    expect(filterToQuery({ status: 'paid', due: 'all', category: 'lab', q: '  coroa ' }))
      .toEqual({ status: 'paid', due: 'all', category: 'lab', q: 'coroa' })
  })

  it('busca só com espaços não é enviada', () => {
    expect(filterToQuery({ ...defaultPayableFilter(), q: '   ' })).not.toHaveProperty('q')
  })
})

describe('emptyPayableForm', () => {
  it('categoria Outras, sem repetição e sem forma', () => {
    expect(emptyPayableForm()).toEqual({
      description: '', supplier: '', category: 'other', amount: '', due_date: '',
      method: undefined, recurrence: 'none', notes: ''
    })
  })
})

describe('payableFormErrors', () => {
  it('formulário completo não tem erro', () => {
    expect(payableFormErrors(form())).toEqual({})
  })

  it('descrição, valor e vencimento são obrigatórios', () => {
    expect(payableFormErrors(emptyPayableForm())).toEqual({
      description: 'Campo obrigatório',
      amount_cents: 'Informe um valor, como 150,00',
      due_date: 'Campo obrigatório'
    })
  })

  it('descrição só com espaços é vazia', () => {
    expect(payableFormErrors(form({ description: '   ' })).description).toBe('Campo obrigatório')
  })

  it.each([
    ['200 caracteres cabem', 200, undefined],
    ['201 caracteres não cabem', 201, 'Deve ter no máximo 200 caracteres']
  ])('descrição: %s', (_, length, expected) => {
    expect(payableFormErrors(form({ description: 'a'.repeat(length) })).description).toBe(expected)
  })

  it.each([
    [200, undefined], [201, 'Deve ter no máximo 200 caracteres']
  ])('fornecedor com %i caracteres', (length, expected) => {
    expect(payableFormErrors(form({ supplier: 'a'.repeat(length) })).supplier).toBe(expected)
  })

  it('espaços nas pontas não contam no limite', () => {
    expect(payableFormErrors(form({ supplier: ` ${'a'.repeat(200)} `, notes: ` ${'a'.repeat(2000)} ` }))).toEqual({})
  })

  it.each([
    [2000, undefined], [2001, 'Deve ter no máximo 2000 caracteres']
  ])('observações com %i caracteres', (length, expected) => {
    expect(payableFormErrors(form({ notes: 'a'.repeat(length) })).notes).toBe(expected)
  })

  it.each([
    ['0,00', 'Deve ser maior que zero'],
    ['abc', 'Informe um valor, como 150,00'],
    ['1.000.000.000,01', 'O valor é alto demais']
  ])('valor %s', (amount, expected) => {
    expect(payableFormErrors(form({ amount })).amount_cents).toBe(expected)
  })

  it('o teto de R$ 1 bilhão ainda vale', () => {
    expect(payableFormErrors(form({ amount: '1.000.000.000,00' }))).toEqual({})
  })
})

describe('formToPayableInput', () => {
  it('só com o obrigatório não envia texto vazio nem forma', () => {
    expect(formToPayableInput(form())).toEqual({
      description: 'Aluguel da sala', category: 'other', amount_cents: 520000, due_date: '2026-12-05', recurrence: 'none'
    })
  })

  it('apara os textos e envia o que foi preenchido', () => {
    expect(formToPayableInput(form({
      description: ' Aluguel ', supplier: ' Imobiliária ', category: 'rent', method: 'boleto',
      recurrence: 'monthly', notes: ' ok '
    }))).toEqual({
      description: 'Aluguel', supplier: 'Imobiliária', category: 'rent', amount_cents: 520000,
      due_date: '2026-12-05', method: 'boleto', recurrence: 'monthly', notes: 'ok'
    })
  })

  it('valor em reais vira centavos', () => {
    expect(formToPayableInput(form({ amount: 'R$ 12,5' })).amount_cents).toBe(1250)
  })
})

describe('PAYABLE_PAGE_SIZE', () => {
  it('50 linhas por página', () => {
    expect(PAYABLE_PAGE_SIZE).toBe(50)
  })
})

// --- Cliente HTTP -------------------------------------------------------

/** XMLHttpRequest falso: registra o PUT ao storage e responde com `status`. */
function stubStorage(status = 200, progress?: { loaded: number, total: number }) {
  const puts: { method: string, url: string, headers: Record<string, string>, body: unknown }[] = []
  class FakeXhr {
    upload: { onprogress?: (e: unknown) => void } = {}
    status = status
    onload?: () => void
    onerror?: () => void
    method = ''
    url = ''
    headers: Record<string, string> = {}
    open(m: string, u: string) {
      this.method = m
      this.url = u
    }

    setRequestHeader(k: string, v: string) {
      this.headers[k] = v
    }

    send(body: unknown) {
      puts.push({ method: this.method, url: this.url, headers: this.headers, body })
      if (progress) this.upload.onprogress?.({ lengthComputable: true, ...progress })
      this.onload?.()
    }
  }
  vi.stubGlobal('XMLHttpRequest', FakeXhr)
  return puts
}

const input: PayableInput = {
  description: 'Aluguel', category: 'rent', amount_cents: 520000, due_date: '2026-12-05', recurrence: 'monthly'
}
const pdf = () => new File(['%PDF-1'], 'boleto.pdf', { type: 'application/pdf' })
const uploadUrl = { data: { upload_url: 'https://s/put', expires_at: 'z' } }

describe('usePayables (cliente HTTP)', () => {
  let api: ReturnType<typeof stubUseApi>

  beforeEach(() => {
    api = stubUseApi()
  })
  afterEach(() => vi.unstubAllGlobals())

  const filled = { status: 'paid', due: 'all', category: 'lab', q: '  coroa ' } as const

  describe('list', () => {
    it('pede a primeira página com o filtro padrão e 50 por página', async () => {
      const envelope = { data: [{ id: 'a' }], meta: { page: 1, page_size: 50, total: 1 } }
      api.get.mockResolvedValue(envelope)

      expect(await usePayables().list(defaultPayableFilter())).toBe(envelope)

      expect(api.get).toHaveBeenCalledTimes(1)
      expect(api.get).toHaveBeenCalledWith('/payables', {
        query: { status: 'open', due: '30d', page: 1, page_size: 50 }
      })
    })

    it('envia categoria, busca aparada e a página pedida', async () => {
      api.get.mockResolvedValue({ data: [], meta: {} })

      await usePayables().list(filled, 4)

      expect(api.get).toHaveBeenCalledWith('/payables', {
        query: { status: 'paid', due: 'all', category: 'lab', q: 'coroa', page: 4, page_size: PAYABLE_PAGE_SIZE }
      })
    })

    it('repassa o erro da API', async () => {
      const err = new Error('falhou')
      api.get.mockRejectedValue(err)
      await expect(usePayables().list(defaultPayableFilter())).rejects.toBe(err)
    })
  })

  describe('summary', () => {
    it('usa o filtro padrão, sem paginação, e devolve só o dado', async () => {
      const summary = { overdue_count: 1 }
      api.get.mockResolvedValue({ data: summary })

      expect(await usePayables().summary(defaultPayableFilter())).toBe(summary)

      expect(api.get).toHaveBeenCalledTimes(1)
      expect(api.get).toHaveBeenCalledWith('/payables/summary', { query: { status: 'open', due: '30d' } })
    })

    it('envia categoria e busca aparada, sem página', async () => {
      api.get.mockResolvedValue({ data: {} })

      await usePayables().summary(filled)

      expect(api.get).toHaveBeenCalledWith('/payables/summary', {
        query: { status: 'paid', due: 'all', category: 'lab', q: 'coroa' }
      })
    })
  })

  describe('exportCsv', () => {
    it('pede o CSV do filtro padrão e devolve o texto', async () => {
      api.get.mockResolvedValue('Vencimento;Descrição')

      expect(await usePayables().exportCsv(defaultPayableFilter())).toBe('Vencimento;Descrição')

      expect(api.get).toHaveBeenCalledTimes(1)
      expect(api.get).toHaveBeenCalledWith('/payables/export', { query: { status: 'open', due: '30d' } })
    })

    it('envia categoria e busca aparada, sem página', async () => {
      api.get.mockResolvedValue('csv')

      await usePayables().exportCsv(filled)

      expect(api.get).toHaveBeenCalledWith('/payables/export', {
        query: { status: 'paid', due: 'all', category: 'lab', q: 'coroa' }
      })
    })
  })

  describe('pay e unpay', () => {
    it('pay faz POST na ação da conta, sem corpo, e devolve só o dado', async () => {
      const payable = { id: 'a', status: 'paid' }
      api.post.mockResolvedValue({ data: payable })

      expect(await usePayables().pay('a')).toBe(payable)

      expect(api.post).toHaveBeenCalledTimes(1)
      expect(api.post).toHaveBeenCalledWith('/payables/a/pay')
    })

    it('unpay faz POST em desfazer, sem corpo, e devolve só o dado', async () => {
      const payable = { id: 'a', status: 'open' }
      api.post.mockResolvedValue({ data: payable })

      expect(await usePayables().unpay('a')).toBe(payable)

      expect(api.post).toHaveBeenCalledTimes(1)
      expect(api.post).toHaveBeenCalledWith('/payables/a/unpay')
    })

    it('repassa o erro da API', async () => {
      const err = new Error('falhou')
      api.post.mockRejectedValue(err)
      await expect(usePayables().pay('a')).rejects.toBe(err)
      await expect(usePayables().unpay('a')).rejects.toBe(err)
    })
  })

  describe('attach', () => {
    it('pede a URL, envia o arquivo ao storage com o progresso e confirma', async () => {
      const confirmed = { id: 'a', attachment: { name: 'boleto.pdf' } }
      api.post.mockResolvedValueOnce(uploadUrl).mockResolvedValueOnce({ data: confirmed })
      const puts = stubStorage(200, { loaded: 1, total: 4 })
      const file = pdf()
      const onProgress = vi.fn()

      expect(await usePayables().attach('a', file, onProgress)).toBe(confirmed)

      expect(api.post).toHaveBeenCalledTimes(2)
      expect(api.post).toHaveBeenNthCalledWith(1, '/payables/a/attachment', {
        name: 'boleto.pdf', content_type: 'application/pdf', size_bytes: file.size
      })
      expect(puts).toEqual([{
        method: 'PUT', url: 'https://s/put', headers: { 'Content-Type': 'application/pdf' }, body: file
      }])
      expect(onProgress).toHaveBeenCalledWith(25)
      expect(api.post).toHaveBeenNthCalledWith(2, '/payables/a/attachment/confirm')
    })

    it('deduz o tipo pela extensão quando o navegador não informa', async () => {
      api.post.mockResolvedValueOnce(uploadUrl).mockResolvedValueOnce({ data: {} })
      stubStorage()
      const file = new File(['x'], 'nota.PNG')

      await usePayables().attach('a', file, () => {})

      expect(api.post).toHaveBeenNthCalledWith(1, '/payables/a/attachment', {
        name: 'nota.PNG', content_type: 'image/png', size_bytes: 1
      })
    })

    it('tipo não aceito falha antes de chamar a API', async () => {
      const file = new File(['x'], 'a.gif', { type: 'image/gif' })
      await expect(usePayables().attach('a', file, () => {})).rejects.toThrow('Tipo de arquivo não aceito')
      expect(api.post).not.toHaveBeenCalled()
    })

    it('storage recusando o arquivo falha e não confirma', async () => {
      api.post.mockResolvedValueOnce(uploadUrl)
      stubStorage(403)
      await expect(usePayables().attach('a', pdf(), () => {})).rejects.toThrow('storage 403')
      expect(api.post).toHaveBeenCalledTimes(1)
    })
  })

  describe('create', () => {
    it('sem arquivo só cria a conta, com o corpo do formulário', async () => {
      api.post.mockResolvedValue({ data: { id: 'a' } })

      expect(await usePayables().create(input)).toEqual({ payable: { id: 'a' }, attachmentFailed: false })

      expect(api.post).toHaveBeenCalledTimes(1)
      expect(api.post).toHaveBeenCalledWith('/payables', input)
    })

    it('com arquivo null também só cria a conta', async () => {
      api.post.mockResolvedValue({ data: { id: 'a' } })
      expect(await usePayables().create(input, null)).toEqual({ payable: { id: 'a' }, attachmentFailed: false })
      expect(api.post).toHaveBeenCalledTimes(1)
    })

    it('com arquivo cria, anexa e devolve a conta já com o anexo', async () => {
      api.post
        .mockResolvedValueOnce({ data: { id: 'a' } })
        .mockResolvedValueOnce(uploadUrl)
        .mockResolvedValueOnce({ data: { id: 'a', attachment: { name: 'boleto.pdf' } } })
      const puts = stubStorage(200, { loaded: 1, total: 2 })
      const onProgress = vi.fn()

      const res = await usePayables().create(input, pdf(), onProgress)

      expect(res).toEqual({ payable: { id: 'a', attachment: { name: 'boleto.pdf' } }, attachmentFailed: false })
      expect(api.post).toHaveBeenCalledTimes(3)
      expect(api.post).toHaveBeenNthCalledWith(1, '/payables', input)
      expect(api.post).toHaveBeenNthCalledWith(2, '/payables/a/attachment', {
        name: 'boleto.pdf', content_type: 'application/pdf', size_bytes: 6
      })
      expect(api.post).toHaveBeenNthCalledWith(3, '/payables/a/attachment/confirm')
      expect(puts).toHaveLength(1)
      expect(onProgress).toHaveBeenCalledWith(50)
    })

    it('sem callback de progresso, o envio funciona do mesmo jeito', async () => {
      api.post
        .mockResolvedValueOnce({ data: { id: 'a' } })
        .mockResolvedValueOnce(uploadUrl)
        .mockResolvedValueOnce({ data: { id: 'a' } })
      stubStorage(200, { loaded: 1, total: 2 })
      expect((await usePayables().create(input, pdf())).attachmentFailed).toBe(false)
    })

    it('tipo de arquivo não aceito mantém a conta criada e avisa', async () => {
      api.post.mockResolvedValue({ data: { id: 'a' } })
      const file = new File(['x'], 'a.gif', { type: 'image/gif' })

      expect(await usePayables().create(input, file)).toEqual({ payable: { id: 'a' }, attachmentFailed: true })
      expect(api.post).toHaveBeenCalledTimes(1)
    })

    it('URL de envio negada pela API mantém a conta criada e avisa', async () => {
      api.post.mockResolvedValueOnce({ data: { id: 'a' } }).mockRejectedValueOnce(new Error('422'))

      expect(await usePayables().create(input, pdf())).toEqual({ payable: { id: 'a' }, attachmentFailed: true })
      expect(api.post).toHaveBeenCalledTimes(2)
    })

    it('storage recusando o arquivo mantém a conta criada e não confirma', async () => {
      api.post.mockResolvedValueOnce({ data: { id: 'a' } }).mockResolvedValueOnce(uploadUrl)
      stubStorage(500)

      expect(await usePayables().create(input, pdf())).toEqual({ payable: { id: 'a' }, attachmentFailed: true })
      expect(api.post).toHaveBeenCalledTimes(2)
    })

    it('confirmação falhando mantém a conta criada e avisa', async () => {
      api.post
        .mockResolvedValueOnce({ data: { id: 'a' } })
        .mockResolvedValueOnce(uploadUrl)
        .mockRejectedValueOnce(new Error('409'))
      stubStorage()

      expect(await usePayables().create(input, pdf())).toEqual({ payable: { id: 'a' }, attachmentFailed: true })
      expect(api.post).toHaveBeenCalledTimes(3)
    })

    it('erro ao criar a conta sobe e não tenta anexar', async () => {
      const err = new Error('422')
      api.post.mockRejectedValue(err)

      await expect(usePayables().create(input, pdf())).rejects.toBe(err)
      expect(api.post).toHaveBeenCalledTimes(1)
    })
  })
})

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  addShortcut, CLINICAL_DOC_ISSUE_ROLES, emptyPrescriptionForm, emptyPrescriptionItem, formToPrescriptionInput,
  PRESCRIPTION_FIELD_MAX, PRESCRIPTION_INSTRUCTIONS_MAX, PRESCRIPTION_MAX_ITEMS, PRESCRIPTION_NOTES_MAX,
  PRESCRIPTION_SHORTCUTS, prescriptionFormErrors, useClinicalDocs
} from '~/composables/useClinicalDocs'
import type { PrescriptionForm } from '~/types/api'
import { stubUseApi } from '../helpers/api'

const item = (over: Partial<PrescriptionForm['items'][number]> = {}) => ({
  medication: 'Amoxicilina', dosage: '500 mg', quantity: '21 cápsulas', instructions: '', ...over
})
const form = (over: Partial<PrescriptionForm> = {}): PrescriptionForm => ({
  dentist_id: '', items: [item()], notes: '', ...over
})

describe('CLINICAL_DOC_ISSUE_ROLES', () => {
  it('exclui a recepção (AGENTS.md §7)', () => {
    expect(CLINICAL_DOC_ISSUE_ROLES).toEqual(['admin', 'dentist'])
  })
})

describe('emptyPrescriptionForm', () => {
  it('começa com um item vazio e sem dentista', () => {
    expect(emptyPrescriptionForm()).toEqual({ dentist_id: '', items: [emptyPrescriptionItem()], notes: '' })
    expect(emptyPrescriptionItem()).toEqual({ medication: '', dosage: '', quantity: '', instructions: '' })
  })

  it('cada formulário tem o seu item (sem estado compartilhado)', () => {
    expect(emptyPrescriptionForm().items[0]).not.toBe(emptyPrescriptionForm().items[0])
  })
})

describe('PRESCRIPTION_SHORTCUTS', () => {
  it('todo atalho passa na validação e tem rótulo único', () => {
    for (const s of PRESCRIPTION_SHORTCUTS) {
      expect(prescriptionFormErrors(form({ items: [s.item] }), false), s.label).toEqual({})
    }
    const labels = PRESCRIPTION_SHORTCUTS.map(s => s.label)
    expect(new Set(labels).size).toBe(labels.length)
  })
})

describe('addShortcut', () => {
  const shortcut = PRESCRIPTION_SHORTCUTS[0]!

  it('troca o item vazio inicial pelo atalho', () => {
    expect(addShortcut([emptyPrescriptionItem()], shortcut)).toEqual([shortcut.item])
  })

  it('acrescenta ao que já foi preenchido, inclusive a item só com um campo', () => {
    const filled = item()
    expect(addShortcut([filled], shortcut)).toEqual([filled, shortcut.item])
    const partial = { ...emptyPrescriptionItem(), instructions: 'x' }
    expect(addShortcut([partial], shortcut)).toEqual([partial, shortcut.item])
  })

  it('item só com espaços conta como vazio', () => {
    expect(addShortcut([{ ...emptyPrescriptionItem(), medication: '   ' }], shortcut)).toEqual([shortcut.item])
  })

  it('o item adicionado é uma cópia: editar não muda o atalho', () => {
    const [added] = addShortcut([], shortcut)
    expect(added).not.toBe(shortcut.item)
  })
})

describe('prescriptionFormErrors', () => {
  it('formulário válido não tem erro', () => {
    expect(prescriptionFormErrors(form(), false)).toEqual({})
    expect(prescriptionFormErrors(form({ dentist_id: 'd1' }), true)).toEqual({})
  })

  it('admin precisa escolher o dentista; o dentista não', () => {
    expect(prescriptionFormErrors(form(), true)).toEqual({ dentist_id: 'Escolha o dentista emissor' })
    expect(prescriptionFormErrors(form(), false)).toEqual({})
  })

  it('exige ao menos um item e no máximo o limite da API', () => {
    expect(prescriptionFormErrors(form({ items: [] }), false)).toEqual({ items: 'Informe ao menos um medicamento' })
    const many = Array.from({ length: PRESCRIPTION_MAX_ITEMS + 1 }, () => item())
    expect(prescriptionFormErrors(form({ items: many }), false).items).toBe(`No máximo ${PRESCRIPTION_MAX_ITEMS} medicamentos`)
    expect(prescriptionFormErrors(form({ items: many.slice(1) }), false)).toEqual({})
  })

  it.each(['medication', 'dosage', 'quantity'] as const)('%s é obrigatório, com a chave da API', (field) => {
    const errors = prescriptionFormErrors(form({ items: [item(), item({ [field]: '   ' })] }), false)
    expect(errors).toEqual({ [`items[1].${field}`]: 'Campo obrigatório' })
  })

  it('posologia é opcional', () => {
    expect(prescriptionFormErrors(form({ items: [item({ instructions: '' })] }), false)).toEqual({})
  })

  it('limites de tamanho contam caracteres, não bytes', () => {
    const at = (field: 'medication' | 'instructions', n: number) =>
      prescriptionFormErrors(form({ items: [item({ [field]: 'é'.repeat(n) })] }), false)
    expect(at('medication', PRESCRIPTION_FIELD_MAX)).toEqual({})
    expect(at('medication', PRESCRIPTION_FIELD_MAX + 1)).toEqual({
      'items[0].medication': `Máximo de ${PRESCRIPTION_FIELD_MAX} caracteres`
    })
    expect(at('instructions', PRESCRIPTION_INSTRUCTIONS_MAX)).toEqual({})
    expect(at('instructions', PRESCRIPTION_INSTRUCTIONS_MAX + 1)).toEqual({
      'items[0].instructions': `Máximo de ${PRESCRIPTION_INSTRUCTIONS_MAX} caracteres`
    })
  })

  it('limite das observações', () => {
    expect(prescriptionFormErrors(form({ notes: 'ã'.repeat(PRESCRIPTION_NOTES_MAX) }), false)).toEqual({})
    expect(prescriptionFormErrors(form({ notes: 'ã'.repeat(PRESCRIPTION_NOTES_MAX + 1) }), false)).toEqual({
      notes: `Máximo de ${PRESCRIPTION_NOTES_MAX} caracteres`
    })
  })

  it('aponta todos os campos de uma vez', () => {
    const errors = prescriptionFormErrors(form({ items: [emptyPrescriptionItem()] }), true)
    expect(Object.keys(errors).sort()).toEqual(['dentist_id', 'items[0].dosage', 'items[0].medication', 'items[0].quantity'])
  })
})

describe('formToPrescriptionInput', () => {
  it('apara os textos e omite o dentista quando vazio', () => {
    expect(formToPrescriptionInput(form({
      items: [item({ medication: '  Dipirona ', instructions: ' 1 a cada 6 h ' })], notes: '  Evitar álcool  '
    }))).toEqual({
      items: [{ medication: 'Dipirona', dosage: '500 mg', quantity: '21 cápsulas', instructions: '1 a cada 6 h' }],
      notes: 'Evitar álcool'
    })
  })

  it('envia o dentista quando o admin escolheu', () => {
    expect(formToPrescriptionInput(form({ dentist_id: 'd1' })).dentist_id).toBe('d1')
  })
})

describe('useClinicalDocs', () => {
  let api: ReturnType<typeof stubUseApi>
  beforeEach(() => {
    api = stubUseApi()
  })
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('emite o receituário no paciente e devolve o data', async () => {
    api.post.mockResolvedValue({ data: { id: 'r1', document_id: 'doc1' } })
    const out = await useClinicalDocs().issuePrescription('p1', form({ dentist_id: 'd1', notes: ' x ' }))
    expect(api.post).toHaveBeenCalledWith('/patients/p1/prescriptions', {
      dentist_id: 'd1', items: [item()], notes: 'x'
    })
    expect(out).toEqual({ id: 'r1', document_id: 'doc1' })
  })
})

import { describe, expect, it } from 'vitest'
import {
  categoriesForRole, CATEGORY_COLOR, CATEGORY_LABEL, DOCUMENT_DELETE_ROLES, DOCUMENT_MAX_BYTES, documentContentType, documentFileError, downloadFileName,
  formatFileSize, isGeneratedDocument, visibleCategoriesForRole
} from '~/composables/useDocuments'

const file = (name: string, type: string, size = 1000) => ({ name, type, size })

describe('categoriesForRole', () => {
  it.each([
    ['admin', ['clinical', 'administrative']],
    ['dentist', ['clinical', 'administrative']],
    ['reception', ['administrative']],
    [undefined, []]
  ] as const)('%s → %j', (role, expected) => {
    expect(categoriesForRole(role)).toEqual(expected)
  })
})

describe('visibleCategoriesForRole', () => {
  it.each([
    ['admin', ['clinical', 'administrative', 'visit_term', 'issued']],
    ['dentist', ['clinical', 'administrative', 'visit_term', 'issued']],
    ['reception', ['administrative', 'visit_term']],
    [undefined, []]
  ] as const)('%s → %j', (role, expected) => {
    expect(visibleCategoriesForRole(role)).toEqual(expected)
  })

  it('termo e documento emitido não são categorias de envio', () => {
    expect(categoriesForRole('admin')).not.toContain('visit_term')
    expect(categoriesForRole('admin')).not.toContain('issued')
  })

  it('a recepção não vê documento emitido (receita)', () => {
    expect(visibleCategoriesForRole('reception')).not.toContain('issued')
  })
})

describe('downloadFileName', () => {
  it.each([
    ['Termo de atendimento 01/11/2026 14:05', 'application/pdf', 'Termo de atendimento 01-11-2026 14:05.pdf'],
    ['RG da Maria.pdf', 'application/pdf', 'RG da Maria.pdf'],
    ['RG.PDF', 'application/pdf', 'RG.PDF'],
    ['foto', 'image/png', 'foto'],
    ['raio-x.png', 'image/png', 'raio-x.png']
  ])('%s (%s) → %s', (name, content_type, expected) => {
    expect(downloadFileName({ name, content_type })).toBe(expected)
  })
})

describe('DOCUMENT_DELETE_ROLES', () => {
  it('exclui a recepção (AGENTS.md §7)', () => {
    expect(DOCUMENT_DELETE_ROLES).toEqual(['admin', 'dentist'])
  })
})

describe('documentContentType', () => {
  it.each([
    ['a.pdf', 'application/pdf', 'application/pdf'],
    ['a.jpg', 'image/jpeg', 'image/jpeg'],
    ['a.png', 'image/png', 'image/png'],
    ['a.heic', 'image/heic', 'image/heic'],
    ['foto.HEIC', '', 'image/heic'], // navegador sem tipo para HEIC
    ['foto.JPEG', '', 'image/jpeg'],
    ['a.pdf', 'image/png', 'image/png'], // o tipo do navegador vale mais que a extensão
    ['a.gif', 'image/gif', null],
    ['a.exe', 'application/x-msdownload', null],
    ['a.exe', '', null],
    ['semextensao', '', null],
    ['a.pdf', 'text/plain', null] // tipo informado e não aceito não é salvo pela extensão
  ])('%s (%s) → %s', (name, type, expected) => {
    expect(documentContentType(file(name, type))).toBe(expected)
  })
})

describe('documentFileError', () => {
  it.each([
    [file('a.pdf', 'application/pdf', 1), null],
    [file('a.pdf', 'application/pdf', DOCUMENT_MAX_BYTES), null],
    [file('a.pdf', 'application/pdf', DOCUMENT_MAX_BYTES + 1), 'O arquivo passa de 15 MB'],
    [file('a.pdf', 'application/pdf', 0), 'O arquivo está vazio'],
    [file('a.gif', 'image/gif'), 'Tipo não aceito. Envie PDF, JPG, PNG ou HEIC']
  ])('%j → %j', (f, expected) => {
    expect(documentFileError(f)).toBe(expected)
  })
})

describe('formatFileSize', () => {
  it.each([
    [0, '0 B'],
    [1023, '1023 B'],
    [1024, '1 KB'],
    [870 * 1024, '870 KB'],
    [1024 * 1024 - 1, '1024 KB'],
    [1024 * 1024, '1,0 MB'],
    [Math.round(2.5 * 1024 * 1024), '2,5 MB'],
    [DOCUMENT_MAX_BYTES, '15,0 MB']
  ])('%d → %s', (bytes, expected) => {
    expect(formatFileSize(bytes)).toBe(expected)
  })
})

describe('isGeneratedDocument', () => {
  it.each([
    ['clinical', false],
    ['administrative', false],
    ['visit_term', true],
    ['issued', true]
  ] as const)('%s → %s', (category, expected) => {
    expect(isGeneratedDocument({ category })).toBe(expected)
  })
})

describe('rótulo e cor por categoria', () => {
  it('o documento emitido tem rótulo e cor', () => {
    expect(CATEGORY_LABEL.issued).toBe('Emitido')
    expect(CATEGORY_COLOR).toEqual({ clinical: 'primary', administrative: 'neutral', visit_term: 'success', issued: 'primary' })
  })
})

import { describe, expect, it } from 'vitest'
import { NOTE_MAX_LENGTH, NOTE_ROLES, visitNoteError } from '~/composables/useVisitNotes'

describe('visitNoteError', () => {
  it.each([
    ['', 'Escreva a nota antes de salvar'],
    ['   \n ', 'Escreva a nota antes de salvar'],
    ['a'.repeat(NOTE_MAX_LENGTH + 1), `Máximo de ${NOTE_MAX_LENGTH} caracteres`],
    ['a'.repeat(NOTE_MAX_LENGTH), null],
    [` ${'a'.repeat(NOTE_MAX_LENGTH)} `, null], // espaços das pontas não contam
    ['😀'.repeat(NOTE_MAX_LENGTH), null], // conta caracteres, não unidades UTF-16
    ['Limpeza e orientação de higiene', null]
  ])('%j → %j', (body, expected) => {
    expect(visitNoteError(body)).toBe(expected)
  })
})

describe('NOTE_ROLES', () => {
  it('exclui a recepção (AGENTS.md §7)', () => {
    expect(NOTE_ROLES).toEqual(['admin', 'dentist'])
  })
})

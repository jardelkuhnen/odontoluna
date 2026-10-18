import { describe, expect, it } from 'vitest'
import {
  emptyTeamMemberForm, formToTeamMemberCreateInput, formToTeamMemberInput, ROLE_LABEL, ROLE_OPTIONS,
  teamMemberFormErrors, teamMemberToForm
} from '~/composables/useUsers'
import type { TeamMember } from '~/types/api'

const member: TeamMember = { id: 'u1', name: 'Ana', email: 'ana@x.com', role: 'dentist', cro: 'SP-1', active: true }

describe('ROLE_OPTIONS', () => {
  it('lista os três papéis com o rótulo pt-BR', () => {
    expect(ROLE_OPTIONS).toEqual([
      { value: 'admin', label: 'Administrador' },
      { value: 'dentist', label: 'Dentista' },
      { value: 'reception', label: 'Recepção' }
    ])
    expect(ROLE_LABEL.reception).toBe('Recepção')
  })
})

describe('formulário', () => {
  it('vazio começa como recepção', () => {
    expect(emptyTeamMemberForm()).toEqual({ name: '', email: '', role: 'reception', cro: '', password: '' })
  })

  it.each([
    [member, { name: 'Ana', email: 'ana@x.com', role: 'dentist', cro: 'SP-1', password: '' }],
    [{ ...member, role: 'admin', cro: null }, { name: 'Ana', email: 'ana@x.com', role: 'admin', cro: '', password: '' }]
  ] as const)('teamMemberToForm %#', (u, expected) => {
    expect(teamMemberToForm(u)).toEqual(expected)
  })

  it('formToTeamMemberInput apara e CRO vazio vira null', () => {
    const form = { name: ' Ana ', email: ' ana@x.com ', role: 'reception' as const, cro: '  ', password: 'x' }
    expect(formToTeamMemberInput(form)).toEqual({ name: 'Ana', email: 'ana@x.com', role: 'reception', cro: null })
    expect(formToTeamMemberInput({ ...form, cro: ' SP-1 ' }).cro).toBe('SP-1')
  })

  it('formToTeamMemberCreateInput leva a senha sem aparar', () => {
    const form = { name: 'Ana', email: 'a@x.com', role: 'admin' as const, cro: '', password: ' senha 123 ' }
    expect(formToTeamMemberCreateInput(form)).toEqual({
      name: 'Ana', email: 'a@x.com', role: 'admin', cro: null, password: ' senha 123 '
    })
  })
})

describe('teamMemberFormErrors', () => {
  const ok = { name: 'Ana', email: 'a@x.com', role: 'reception' as const, cro: '', password: '12345678' }

  it.each([
    ['válido no cadastro', ok, true, {}],
    ['nome em branco', { ...ok, name: '  ' }, true, { name: 'Campo obrigatório' }],
    ['e-mail em branco', { ...ok, email: ' ' }, true, { email: 'Campo obrigatório' }],
    ['dentista sem CRO', { ...ok, role: 'dentist' as const, cro: '  ' }, true, { cro: 'Obrigatório para dentista' }],
    ['dentista com CRO', { ...ok, role: 'dentist' as const, cro: 'SP-1' }, true, {}],
    ['admin sem CRO', { ...ok, role: 'admin' as const }, true, {}],
    ['senha com 7', { ...ok, password: '1234567' }, true, { password: 'Mínimo de 8 caracteres' }],
    ['senha curta na edição', { ...ok, password: '' }, false, {}]
  ])('%s', (_, form, creating, expected) => {
    expect(teamMemberFormErrors(form, creating)).toEqual(expected)
  })
})

import { describe, expect, it } from 'vitest'
import {
  emptyPatientForm, formToPatientInput, isMinor, parsePatientListQuery, patientAddressLines, patientAge,
  patientDisplayName, patientInitials, patientListRouteQuery, patientToForm, telUrl, todayInSaoPaulo,
  mailtoUrl, whatsappUrl
} from '~/composables/usePatients'
import type { Patient } from '~/types/api'

const base: Patient = {
  id: 'p1', full_name: 'Maria da Silva', social_name: null, cpf: null, birth_date: null, sex: null,
  phone: null, whatsapp: null, email: null, zip_code: null, street: null, number: null,
  complement: null, district: null, city: null, state: null, notes: null, guardian_name: null,
  guardian_cpf: null, guardian_phone: null, guardian_relationship: null, emergency_contact_name: null,
  emergency_contact_phone: null, archived_at: null,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

describe('patientDisplayName', () => {
  it.each([
    [null, 'Maria da Silva'],
    ['', 'Maria da Silva'],
    ['Mia', 'Mia']
  ])('nome social %s → %s', (social, expected) => {
    expect(patientDisplayName({ full_name: 'Maria da Silva', social_name: social })).toBe(expected)
  })
})

describe('patientInitials', () => {
  it.each([
    ['Maria da Silva', 'MS'],
    ['  joão   pereira  ', 'JP'],
    ['Ana', 'A'],
    ['', '?'],
    ['   ', '?']
  ])('%s → %s', (name, expected) => {
    expect(patientInitials(name)).toBe(expected)
  })
})

describe('todayInSaoPaulo', () => {
  it.each([
    ['2026-03-12T02:59:00Z', '2026-03-11'], // 23h59 do dia anterior em SP
    ['2026-03-12T03:00:00Z', '2026-03-12'],
    ['2026-12-31T23:00:00Z', '2026-12-31']
  ])('%s → %s', (now, expected) => {
    expect(todayInSaoPaulo(new Date(now))).toBe(expected)
  })
})

describe('patientAge', () => {
  it.each([
    ['1988-03-12', '2026-03-12', 38], // aniversário hoje
    ['1988-03-12', '2026-03-11', 37], // véspera
    ['1988-03-12', '2026-02-28', 37], // mês anterior
    ['1988-03-12', '2026-04-01', 38], // mês seguinte
    ['2026-03-12', '2026-03-12', 0],
    ['2027-01-01', '2026-03-12', null], // futuro
    [null, '2026-03-12', null],
    ['12/03/1988', '2026-03-12', null],
    ['1988-03-12', 'hoje', null],
    ['x1988-03-12', '2026-03-12', null],
    ['1988-03-12x', '2026-03-12', null],
    ['1988-03-12', 'x2026-03-12', null],
    ['1988-03-12', '2026-03-12x', null]
  ])('%s em %s → %s', (birth, today, expected) => {
    expect(patientAge(birth, today)).toBe(expected)
  })
})

describe('whatsappUrl', () => {
  it.each([
    ['11987654321', 'https://wa.me/5511987654321'],
    ['(11) 98765-4321', 'https://wa.me/5511987654321'],
    ['5511987654321', 'https://wa.me/5511987654321'],
    ['551134567890', 'https://wa.me/551134567890']
  ])('%s → %s', (phone, expected) => {
    expect(whatsappUrl(phone)).toBe(expected)
  })
})

describe('telUrl', () => {
  it.each([
    ['1134567890', 'tel:+551134567890'],
    ['5511987654321', 'tel:+5511987654321']
  ])('%s → %s', (phone, expected) => {
    expect(telUrl(phone)).toBe(expected)
  })
})

describe('mailtoUrl', () => {
  it.each([
    ['maria@exemplo.com.br', 'mailto:maria@exemplo.com.br'],
    // `?`, `#` e `%` são válidos antes do @ e não podem virar parâmetro do link.
    ['a?b#c%d@exemplo.com', 'mailto:a%3Fb%23c%25d@exemplo.com'],
    ['a@b@exemplo.com', 'mailto:a%40b@exemplo.com'],
    ['sem-arroba?', 'mailto:sem-arroba%3F'],
    ['@exemplo.com', 'mailto:@exemplo.com']
  ])('%s → %s', (email, expected) => {
    expect(mailtoUrl(email)).toBe(expected)
  })
})

describe('patientAddressLines', () => {
  it('monta logradouro, bairro, cidade/UF e CEP', () => {
    expect(patientAddressLines({
      ...base, street: 'Av. Paulista', number: '1000', complement: 'Sala 2', district: 'Bela Vista',
      city: 'São Paulo', state: 'SP', zip_code: '01310100'
    })).toEqual(['Av. Paulista, 1000, Sala 2', 'Bela Vista', 'São Paulo - SP', 'CEP 01310-100'])
  })

  it('pula partes vazias', () => {
    expect(patientAddressLines({ ...base, city: 'Curitiba' })).toEqual(['Curitiba'])
    expect(patientAddressLines({ ...base, state: 'PR', number: '10' })).toEqual(['10', 'PR'])
  })

  it('sem endereço é vazio', () => {
    expect(patientAddressLines(base)).toEqual([])
  })
})

describe('formulário', () => {
  it('emptyPatientForm tem todos os campos vazios', () => {
    const form = emptyPatientForm()
    expect(Object.values(form).every(v => v === '')).toBe(true)
    expect(Object.keys(form).sort()).toEqual(Object.keys(formToPatientInput(form)).sort())
  })

  it('patientToForm mascara documentos e troca null por vazio', () => {
    const form = patientToForm({
      ...base, social_name: 'Mia', cpf: '52998224725', birth_date: '1988-03-12', sex: 'female',
      phone: '551134567890', whatsapp: '5511987654321', email: 'mia@ex.com', zip_code: '01310100',
      street: 'Rua A', number: '1', complement: 'casa', district: 'Centro', city: 'SP', state: 'SP',
      notes: 'alergia', guardian_name: 'Ana', guardian_cpf: '52998224725', guardian_phone: '5511987654321',
      guardian_relationship: 'Mãe', emergency_contact_name: 'Rafa', emergency_contact_phone: '551134567890'
    })
    expect(form).toEqual({
      full_name: 'Maria da Silva', social_name: 'Mia', cpf: '529.982.247-25', birth_date: '1988-03-12',
      sex: 'female', phone: '(11) 3456-7890', whatsapp: '(11) 98765-4321', email: 'mia@ex.com',
      zip_code: '01310-100', street: 'Rua A', number: '1', complement: 'casa', district: 'Centro',
      city: 'SP', state: 'SP', notes: 'alergia', guardian_name: 'Ana', guardian_cpf: '529.982.247-25',
      guardian_phone: '(11) 98765-4321', guardian_relationship: 'Mãe', emergency_contact_name: 'Rafa',
      emergency_contact_phone: '(11) 3456-7890'
    })
    expect(patientToForm(base)).toEqual({ ...emptyPatientForm(), full_name: 'Maria da Silva' })
  })

  it('formToPatientInput apara textos e manda vazio como null', () => {
    const input = formToPatientInput({
      ...emptyPatientForm(), full_name: '  Maria  ', cpf: ' 529.982.247-25 ', sex: 'male', notes: '   ',
      guardian_name: ' Ana ', guardian_cpf: ' 529.982.247-25', guardian_phone: '(11) 98765-4321 ',
      guardian_relationship: 'Mãe', emergency_contact_name: '  ', emergency_contact_phone: ' (11) 3456-7890'
    })
    expect(input).toEqual({
      full_name: 'Maria', social_name: null, cpf: '529.982.247-25', birth_date: null, sex: 'male',
      phone: null, whatsapp: null, email: null, zip_code: null, street: null, number: null,
      complement: null, district: null, city: null, state: null, notes: null, guardian_name: 'Ana',
      guardian_cpf: '529.982.247-25', guardian_phone: '(11) 98765-4321', guardian_relationship: 'Mãe',
      emergency_contact_name: null, emergency_contact_phone: '(11) 3456-7890'
    })
  })

  it('ida e volta preserva os dados', () => {
    const p: Patient = { ...base, social_name: 'Mia', birth_date: '1990-01-02', sex: 'other', email: 'a@b.co',
      street: 'R', number: '2', complement: 'c', district: 'd', city: 'e', state: 'RS', notes: 'n' }
    const back = formToPatientInput(patientToForm(p))
    expect(back).toMatchObject({ social_name: 'Mia', birth_date: '1990-01-02', sex: 'other', email: 'a@b.co',
      street: 'R', number: '2', complement: 'c', district: 'd', city: 'e', state: 'RS', notes: 'n' })
  })
})

describe('isMinor', () => {
  it.each([
    ['2008-03-13', '2026-03-12', true], // faz 18 amanhã
    ['2008-03-12', '2026-03-12', false], // faz 18 hoje
    ['2026-03-12', '2026-03-12', true],
    ['1990-01-01', '2026-03-12', false],
    [null, '2026-03-12', false],
    ['2030-01-01', '2026-03-12', false] // data inválida (futuro) não é menor
  ])('%s em %s → %s', (birth, today, expected) => {
    expect(isMinor(birth, today)).toBe(expected)
  })
})

describe('parsePatientListQuery', () => {
  it.each([
    [{}, { q: '', archived: false, page: 1 }],
    [{ q: ' maria ', status: 'archived', page: '3' }, { q: 'maria', archived: true, page: 3 }],
    [{ q: ['ana', 'bia'], status: ['archived'], page: ['2'] }, { q: 'ana', archived: true, page: 2 }],
    [{ q: null, status: 'active', page: 'x' }, { q: '', archived: false, page: 1 }],
    [{ page: '0' }, { q: '', archived: false, page: 1 }],
    [{ page: '-2' }, { q: '', archived: false, page: 1 }],
    [{ page: '1' }, { q: '', archived: false, page: 1 }],
    [{ page: [] }, { q: '', archived: false, page: 1 }]
  ])('%o → %o', (query, expected) => {
    expect(parsePatientListQuery(query)).toEqual(expected)
  })
})

describe('patientListRouteQuery', () => {
  it.each([
    [{ q: '', archived: false, page: 1 }, {}],
    [{ q: 'maria', archived: true, page: 2 }, { q: 'maria', status: 'archived', page: '2' }]
  ])('%o → %o', (state, expected) => {
    expect(patientListRouteQuery(state)).toEqual(expected)
    expect(parsePatientListQuery(patientListRouteQuery(state))).toEqual(state)
  })
})

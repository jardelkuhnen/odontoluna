import { describe, expect, it } from 'vitest'
import {
  clinicAddressLines, clinicFormErrors, clinicToForm, formatDocument, formToClinicInput, TIMEZONE_OPTIONS
} from '~/composables/useClinic'
import type { ClinicProfile } from '~/types/api'

const base: ClinicProfile = {
  id: 'c1', legal_name: null, trade_name: 'Sorriso', document_type: 'cnpj',
  document: '11222333000181', cro_responsible: null, email: null, phone: null, zip_code: null,
  street: null, number: null, complement: null, district: null, city: null, state: null,
  timezone: 'America/Sao_Paulo', created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z'
}

describe('formatDocument', () => {
  it.each([
    ['cnpj', '11222333000181', '11.222.333/0001-81'],
    ['cpf', '52998224725', '529.982.247-25'],
    ['cpf', '11222333000181', '11222333000181'], // fora do formato do tipo: como veio
    ['cnpj', null, '']
  ] as const)('%s %s → %s', (type, value, expected) => {
    expect(formatDocument(type, value)).toBe(expected)
  })
})

describe('TIMEZONE_OPTIONS', () => {
  it('tem os 16 fusos do Brasil aceitos pela API, sem repetição', () => {
    const values = TIMEZONE_OPTIONS.map(o => o.value)
    expect(new Set(values).size).toBe(16)
    expect(values).toContain('America/Sao_Paulo')
  })
})

describe('clinicToForm', () => {
  it('nulos viram texto vazio e documentos ganham máscara', () => {
    expect(clinicToForm(base)).toEqual({
      legal_name: '', trade_name: 'Sorriso', document_type: 'cnpj', document: '11.222.333/0001-81',
      cro_responsible: '', email: '', phone: '', zip_code: '', street: '', number: '',
      complement: '', district: '', city: '', state: '', timezone: 'America/Sao_Paulo'
    })
  })

  it('preenche todos os campos', () => {
    const form = clinicToForm({
      ...base, legal_name: 'Sorriso Ltda', document_type: 'cpf', document: '52998224725',
      cro_responsible: 'SP-1', email: 'a@b.com', phone: '5511987654321', zip_code: '01310100',
      street: 'Av. Paulista', number: '1000', complement: 'sala 1', district: 'Bela Vista',
      city: 'São Paulo', state: 'SP', timezone: 'America/Manaus'
    })
    expect(form).toEqual({
      legal_name: 'Sorriso Ltda', trade_name: 'Sorriso', document_type: 'cpf', document: '529.982.247-25',
      cro_responsible: 'SP-1', email: 'a@b.com', phone: '(11) 98765-4321', zip_code: '01310-100',
      street: 'Av. Paulista', number: '1000', complement: 'sala 1', district: 'Bela Vista',
      city: 'São Paulo', state: 'SP', timezone: 'America/Manaus'
    })
  })
})

describe('formToClinicInput', () => {
  it('apara textos e opcional em branco vira null', () => {
    const form = { ...clinicToForm(base), trade_name: '  Sorriso  ', document: ' 11.222.333/0001-81 ', legal_name: '   ', city: ' Recife ' }
    expect(formToClinicInput(form)).toEqual({
      legal_name: null, trade_name: 'Sorriso', document_type: 'cnpj', document: '11.222.333/0001-81',
      cro_responsible: null, email: null, phone: null, zip_code: null, street: null, number: null,
      complement: null, district: null, city: 'Recife', state: null, timezone: 'America/Sao_Paulo'
    })
  })

  it('volta ao valor da API depois de clinicToForm', () => {
    const full: ClinicProfile = {
      ...base, legal_name: 'L', cro_responsible: 'C', email: 'e@x.com', phone: '5511987654321',
      zip_code: '01310100', street: 'S', number: 'N', complement: 'CP', district: 'D', city: 'CI', state: 'SP'
    }
    const input = formToClinicInput(clinicToForm(full))
    expect(input).toMatchObject({
      legal_name: 'L', cro_responsible: 'C', email: 'e@x.com', street: 'S', number: 'N',
      complement: 'CP', district: 'D', city: 'CI', state: 'SP'
    })
  })
})

describe('clinicFormErrors', () => {
  it.each([
    [{}, {}],
    [{ trade_name: '  ' }, { trade_name: 'Campo obrigatório' }],
    [{ document: '' }, { document: 'Campo obrigatório' }],
    [{ trade_name: '', document: ' ' }, { trade_name: 'Campo obrigatório', document: 'Campo obrigatório' }]
  ])('%o → %o', (patch, expected) => {
    expect(clinicFormErrors({ ...clinicToForm(base), ...patch })).toEqual(expected)
  })
})

describe('clinicAddressLines', () => {
  it.each([
    ['sem endereço', {}, []],
    ['completo', {
      street: 'Rua das Flores', number: '10', complement: 'Sala 2', district: 'Centro',
      city: 'Joinville', state: 'SC', zip_code: '89201000'
    }, ['Rua das Flores, 10, Sala 2', 'Centro', 'Joinville/SC · 89201-000']],
    ['só cidade', { city: 'Joinville' }, ['Joinville']],
    ['só CEP', { zip_code: '89201000' }, ['89201-000']],
    ['espaços em branco somem', { street: '  ', number: '10', city: ' ', state: 'SC' }, ['10', 'SC']]
  ] as const)('%s', (_name, fields, expected) => {
    expect(clinicAddressLines({ ...base, ...fields })).toEqual(expected)
  })
})

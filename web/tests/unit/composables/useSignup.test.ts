import { describe, expect, it } from 'vitest'
import { ApiError } from '~/composables/useApi'
import {
  apiFormErrors,
  emailError,
  passwordErrors,
  signupFieldErrors,
  toSignupInput,
  validateSignup,
  type SignupForm
} from '~/composables/useSignup'

const valid: SignupForm = {
  tradeName: 'Clínica Sorriso',
  documentType: 'cnpj',
  document: '11.222.333/0001-81',
  name: 'Ana Souza',
  email: 'ana@clinica.com.br',
  password: 'segredo123',
  passwordConfirm: 'segredo123'
}

describe('emailError', () => {
  it.each([
    ['ana@clinica.com.br', ''],
    ['  ana@clinica.com.br  ', ''],
    ['', 'Informe o e-mail'],
    ['   ', 'Informe o e-mail'],
    ['ana', 'E-mail inválido'],
    ['ana@clinica', 'E-mail inválido'],
    ['ana @clinica.com', 'E-mail inválido'],
    ['x ana@clinica.com.br', 'E-mail inválido'],
    ['ana@clinica.com.br x', 'E-mail inválido']
  ])('%j → %j', (email, want) => {
    expect(emailError(email)).toBe(want)
  })
})

describe('passwordErrors', () => {
  it.each([
    ['12345678', '12345678', {}],
    ['', '', { password: 'Informe a senha' }],
    ['1234567', '1234567', { password: 'Deve ter no mínimo 8 caracteres' }],
    ['12345678', '12345679', { password_confirm: 'As senhas não conferem' }],
    ['1234567', '', { password: 'Deve ter no mínimo 8 caracteres', password_confirm: 'As senhas não conferem' }]
  ])('%j / %j', (password, confirm, want) => {
    expect(passwordErrors(password, confirm)).toEqual(want)
  })

  it('usa o nome do campo pedido', () => {
    expect(passwordErrors('', '', 'admin.password')).toEqual({ 'admin.password': 'Informe a senha' })
  })
})

describe('validateSignup', () => {
  it('formulário válido não tem erros', () => {
    expect(validateSignup(valid)).toEqual({})
  })

  it('aponta cada campo vazio pelo caminho da API', () => {
    const blank: SignupForm = { ...valid, tradeName: ' ', document: ' ', name: ' ', email: '', password: '', passwordConfirm: '' }
    expect(validateSignup(blank)).toEqual({
      'clinic.trade_name': 'Campo obrigatório',
      'clinic.document': 'Campo obrigatório',
      'admin.name': 'Campo obrigatório',
      'admin.email': 'Informe o e-mail',
      'admin.password': 'Informe a senha'
    })
  })

  it('senha curta e confirmação diferente', () => {
    expect(validateSignup({ ...valid, password: 'curta', passwordConfirm: 'outra' })).toEqual({
      'admin.password': 'Deve ter no mínimo 8 caracteres',
      'password_confirm': 'As senhas não conferem'
    })
  })

  it('e-mail inválido', () => {
    expect(validateSignup({ ...valid, email: 'ana' })).toEqual({ 'admin.email': 'E-mail inválido' })
  })
})

describe('toSignupInput', () => {
  it('monta o corpo da API sem espaços nas pontas, salvo na senha', () => {
    expect(toSignupInput({
      ...valid,
      tradeName: ' Clínica Sorriso ',
      documentType: 'cpf',
      document: ' 529.982.247-25 ',
      name: ' Ana Souza ',
      email: ' ana@clinica.com.br ',
      password: ' segredo123 '
    })).toEqual({
      clinic: { trade_name: 'Clínica Sorriso', document_type: 'cpf', document: '529.982.247-25' },
      admin: { name: 'Ana Souza', email: 'ana@clinica.com.br', password: ' segredo123 ' }
    })
  })
})

describe('signupFieldErrors', () => {
  it('409 é o e-mail já usado', () => {
    const err = new ApiError(409, 'conflict', 'Já existe um usuário com este e-mail')
    expect(signupFieldErrors(err)).toEqual({ 'admin.email': 'Já existe um usuário com este e-mail' })
  })

  it('422 repassa os campos da API', () => {
    const err = new ApiError(422, 'validation_error', 'Dados inválidos', { 'clinic.document': 'CNPJ inválido' })
    expect(signupFieldErrors(err)).toEqual({ 'clinic.document': 'CNPJ inválido' })
  })

  it('outros erros não têm campos', () => {
    expect(signupFieldErrors(new ApiError(500, 'server_error', 'Erro no servidor'))).toEqual({})
  })
})

describe('apiFormErrors', () => {
  it('fica só com os campos que a tela mostra', () => {
    const err = new ApiError(422, 'validation_error', 'Dados inválidos', { password: 'Senha longa demais', token: 'Campo obrigatório' })
    expect(apiFormErrors(err, ['password'])).toEqual({ fields: { password: 'Senha longa demais' }, message: '' })
  })

  it('sem campo exibido, usa a mensagem da API', () => {
    const err = new ApiError(422, 'validation_error', 'Dados inválidos', { token: 'Campo obrigatório' })
    expect(apiFormErrors(err, ['password'])).toEqual({ fields: {}, message: 'Dados inválidos' })
  })

  it('erro sem fields (ex.: 429) vira mensagem', () => {
    const err = new ApiError(429, 'too_many_requests', 'Muitas tentativas. Aguarde um pouco.')
    expect(apiFormErrors(err, ['email'])).toEqual({ fields: {}, message: 'Muitas tentativas. Aguarde um pouco.' })
  })

  it('campo com mensagem vazia não conta', () => {
    const err = new ApiError(422, 'validation_error', 'Dados inválidos', { email: '' })
    expect(apiFormErrors(err, ['email'])).toEqual({ fields: {}, message: 'Dados inválidos' })
  })
})

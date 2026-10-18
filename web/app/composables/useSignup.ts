import type { ApiResponse, DocumentType, SignupInput, SignupResult } from '~/types/api'
import type { ApiError } from './useApi'

/** Erros por campo; a chave é o caminho do campo no JSON da API (`admin.email`). */
export type FieldErrors = Record<string, string>

/** Formulário do cadastro como a tela o preenche. */
export interface SignupForm {
  tradeName: string
  documentType: DocumentType
  document: string
  name: string
  email: string
  password: string
  passwordConfirm: string
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const PASSWORD_MIN = 8
const REQUIRED = 'Campo obrigatório'

/** Mensagem de erro do e-mail, ou '' quando válido. */
export function emailError(email: string): string {
  const value = email.trim()
  if (!value) return 'Informe o e-mail'
  return EMAIL_RE.test(value) ? '' : 'E-mail inválido'
}

/**
 * Valida a senha nova e a confirmação. `field` é o nome da senha no JSON da
 * API; a confirmação fica em `password_confirm`, que só existe na tela.
 */
export function passwordErrors(password: string, confirm: string, field = 'password'): FieldErrors {
  const errors: FieldErrors = {}
  if (!password) errors[field] = 'Informe a senha'
  else if (password.length < PASSWORD_MIN) errors[field] = `Deve ter no mínimo ${PASSWORD_MIN} caracteres`
  if (password !== confirm) errors.password_confirm = 'As senhas não conferem'
  return errors
}

/** Validação do cadastro no navegador; CPF/CNPJ inválido quem diz é a API. */
export function validateSignup(form: SignupForm): FieldErrors {
  const errors: FieldErrors = passwordErrors(form.password, form.passwordConfirm, 'admin.password')
  if (!form.tradeName.trim()) errors['clinic.trade_name'] = REQUIRED
  if (!form.document.trim()) errors['clinic.document'] = REQUIRED
  if (!form.name.trim()) errors['admin.name'] = REQUIRED
  const email = emailError(form.email)
  if (email) errors['admin.email'] = email
  return errors
}

/** Corpo de POST /auth/signup a partir do formulário. */
export function toSignupInput(form: SignupForm): SignupInput {
  return {
    clinic: {
      trade_name: form.tradeName.trim(),
      document_type: form.documentType,
      document: form.document.trim()
    },
    admin: {
      name: form.name.trim(),
      email: form.email.trim(),
      password: form.password
    }
  }
}

/**
 * Erros por campo da resposta do cadastro. O único 409 do cadastro é o
 * e-mail já usado, que a API devolve sem campo.
 */
export function signupFieldErrors(err: ApiError): FieldErrors {
  if (err.status === 409) return { 'admin.email': err.message }
  return err.fields
}

/**
 * Separa o erro da API entre os campos que a tela mostra e uma mensagem
 * geral. Sem nenhum desses campos (429, 4xx sem `fields`, campo que a tela
 * não tem), a mensagem da API vai para a tela em vez de sumir.
 */
export function apiFormErrors(err: ApiError, shown: string[]): { fields: FieldErrors, message: string } {
  const fields: FieldErrors = {}
  for (const field of shown) {
    const msg = err.fields[field]
    if (msg) fields[field] = msg
  }
  return { fields, message: Object.keys(fields).length ? '' : err.message }
}

/** Cadastro, confirmação de e-mail e recuperação de senha: rotas públicas. */
export function useSignup() {
  const { post } = useApi()
  const opts = { auth: false }

  return {
    signup: async (form: SignupForm) =>
      (await post<ApiResponse<SignupResult>>('/auth/signup', toSignupInput(form), opts)).data,
    verifyEmail: (token: string) => post<unknown>('/auth/verify-email', { token }, opts),
    resendVerification: (email: string) => post<unknown>('/auth/resend-verification', { email: email.trim() }, opts),
    forgotPassword: (email: string) => post<unknown>('/auth/forgot-password', { email: email.trim() }, opts),
    resetPassword: (token: string, password: string) => post<unknown>('/auth/reset-password', { token, password }, opts)
  }
}

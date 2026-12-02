import type { ApiResponse, Prescription, PrescriptionInput, PrescriptionItem, Role } from '~/types/api'

/** Papéis que emitem documentos clínicos; a recepção não (AGENTS.md §7). */
export const CLINICAL_DOC_ISSUE_ROLES: Role[] = ['admin', 'dentist']

// Limites do receituário (espelham api/internal/clinicaldocs/model.go).
export const PRESCRIPTION_MAX_ITEMS = 20
export const PRESCRIPTION_FIELD_MAX = 200
export const PRESCRIPTION_INSTRUCTIONS_MAX = 500
export const PRESCRIPTION_NOTES_MAX = 1000

export interface PrescriptionForm {
  /** Só o admin escolhe o dentista; para o dentista fica vazio (a API usa o próprio). */
  dentist_id: string
  items: PrescriptionItem[]
  notes: string
}

export function emptyPrescriptionItem(): PrescriptionItem {
  return { medication: '', dosage: '', quantity: '', instructions: '' }
}

export function emptyPrescriptionForm(): PrescriptionForm {
  return { dentist_id: '', items: [emptyPrescriptionItem()], notes: '' }
}

/** Atalho de prescrição: um clique preenche o item, que segue editável. */
export interface PrescriptionShortcut {
  label: string
  item: PrescriptionItem
}

/**
 * Prescrições odontológicas comuns em pt-BR. Doses e duração são sugestões
 * de partida: o dentista confere e ajusta cada item antes de emitir.
 */
export const PRESCRIPTION_SHORTCUTS: PrescriptionShortcut[] = [
  {
    label: 'Amoxicilina 500 mg',
    item: { medication: 'Amoxicilina', dosage: '500 mg', quantity: '21 cápsulas', instructions: 'Tomar 1 cápsula a cada 8 horas, por 7 dias.' }
  },
  {
    label: 'Amoxicilina + clavulanato',
    item: { medication: 'Amoxicilina + clavulanato de potássio', dosage: '875 mg + 125 mg', quantity: '14 comprimidos', instructions: 'Tomar 1 comprimido a cada 12 horas, por 7 dias.' }
  },
  {
    label: 'Azitromicina 500 mg',
    item: { medication: 'Azitromicina', dosage: '500 mg', quantity: '3 comprimidos', instructions: 'Tomar 1 comprimido ao dia, por 3 dias.' }
  },
  {
    label: 'Metronidazol 400 mg',
    item: { medication: 'Metronidazol', dosage: '400 mg', quantity: '21 comprimidos', instructions: 'Tomar 1 comprimido a cada 8 horas, por 7 dias.' }
  },
  {
    label: 'Ibuprofeno 600 mg',
    item: { medication: 'Ibuprofeno', dosage: '600 mg', quantity: '12 comprimidos', instructions: 'Tomar 1 comprimido a cada 8 horas, por 3 dias, após as refeições.' }
  },
  {
    label: 'Nimesulida 100 mg',
    item: { medication: 'Nimesulida', dosage: '100 mg', quantity: '10 comprimidos', instructions: 'Tomar 1 comprimido a cada 12 horas, por 3 dias, após as refeições.' }
  },
  {
    label: 'Dipirona 500 mg',
    item: { medication: 'Dipirona sódica', dosage: '500 mg', quantity: '10 comprimidos', instructions: 'Tomar 1 comprimido a cada 6 horas, se houver dor ou febre.' }
  },
  {
    label: 'Paracetamol 750 mg',
    item: { medication: 'Paracetamol', dosage: '750 mg', quantity: '10 comprimidos', instructions: 'Tomar 1 comprimido a cada 8 horas, se houver dor.' }
  },
  {
    label: 'Dexametasona 4 mg',
    item: { medication: 'Dexametasona', dosage: '4 mg', quantity: '3 comprimidos', instructions: 'Tomar 1 comprimido pela manhã, por 3 dias.' }
  },
  {
    label: 'Clorexidina 0,12%',
    item: { medication: 'Digluconato de clorexidina', dosage: '0,12%', quantity: '1 frasco de 250 mL', instructions: 'Bochechar 15 mL por 30 segundos, 2 vezes ao dia, por 7 dias. Não engolir.' }
  }
]

/** Acrescenta o atalho ao receituário; o item vazio que sobrou no início dá lugar a ele. */
export function addShortcut(items: PrescriptionItem[], shortcut: PrescriptionShortcut): PrescriptionItem[] {
  const filled = items.filter(it => Object.values(it).some(v => v.trim() !== ''))
  return [...filled, { ...shortcut.item }]
}

const trimmed = (it: PrescriptionItem): PrescriptionItem => ({
  medication: it.medication.trim(),
  dosage: it.dosage.trim(),
  quantity: it.quantity.trim(),
  instructions: it.instructions.trim()
})

/**
 * Erros do formulário, com as chaves da API (`items`, `items[0].medication`,
 * `notes`, `dentist_id`), para o servidor e o cliente falarem do mesmo campo.
 */
export function prescriptionFormErrors(form: PrescriptionForm, needsDentist: boolean): Record<string, string> {
  const errors: Record<string, string> = {}
  if (needsDentist && !form.dentist_id) errors.dentist_id = 'Escolha o dentista emissor'
  if (form.items.length === 0) errors.items = 'Informe ao menos um medicamento'
  if (form.items.length > PRESCRIPTION_MAX_ITEMS) errors.items = `No máximo ${PRESCRIPTION_MAX_ITEMS} medicamentos`
  form.items.map(trimmed).forEach((it, i) => {
    const required: [keyof PrescriptionItem, number][] = [
      ['medication', PRESCRIPTION_FIELD_MAX], ['dosage', PRESCRIPTION_FIELD_MAX], ['quantity', PRESCRIPTION_FIELD_MAX]
    ]
    for (const [field, max] of required) {
      if (!it[field]) errors[`items[${i}].${field}`] = 'Campo obrigatório'
      else if ([...it[field]].length > max) errors[`items[${i}].${field}`] = `Máximo de ${max} caracteres`
    }
    if ([...it.instructions].length > PRESCRIPTION_INSTRUCTIONS_MAX) {
      errors[`items[${i}].instructions`] = `Máximo de ${PRESCRIPTION_INSTRUCTIONS_MAX} caracteres`
    }
  })
  if ([...form.notes.trim()].length > PRESCRIPTION_NOTES_MAX) errors.notes = `Máximo de ${PRESCRIPTION_NOTES_MAX} caracteres`
  return errors
}

/** Corpo do POST: textos sem espaços nas pontas; `dentist_id` só quando o admin escolheu. */
export function formToPrescriptionInput(form: PrescriptionForm): PrescriptionInput {
  return {
    ...(form.dentist_id ? { dentist_id: form.dentist_id } : {}),
    items: form.items.map(trimmed),
    notes: form.notes.trim()
  }
}

/** Emissão de documentos clínicos do paciente (ADR 0015). */
export function useClinicalDocs() {
  const { post } = useApi()

  return {
    /** Emite o receituário simples; o PDF vai para o histórico de documentos do paciente. */
    issuePrescription: async (patientId: string, form: PrescriptionForm) =>
      (await post<ApiResponse<Prescription>>(`/patients/${patientId}/prescriptions`, formToPrescriptionInput(form))).data
  }
}

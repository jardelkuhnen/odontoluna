/* ---------------------------------------------------------------------------
 * Modelo do odontograma: espelho de web/app/utils/odontogram.ts e das regras
 * de api/internal/odontogram/model.go (Change.Resolve). No app real, a vista
 * 3D recebe `marks` por prop e emite `select`; aqui o estado fica em memória.
 * ------------------------------------------------------------------------- */
const SURFACES = ['occlusal', 'buccal', 'lingual', 'mesial', 'distal']
const SURFACE_KINDS = ['cavity', 'restoration', 'sealant']
const STATE_KINDS = ['absent', 'implant', 'crown', 'extraction_indicated']
const ORTHO_KINDS = ['bracket', 'band']

const KIND_LABELS = {
  cavity: 'Cárie', restoration: 'Restauração', sealant: 'Selante',
  absent: 'Ausente', implant: 'Implante', crown: 'Coroa', extraction_indicated: 'Extração indicada',
  bracket: 'Bráquete', band: 'Banda'
}
const STATUS_LABELS = { existing: 'Existente', planned: 'Planejado' }
const DENTITION_LABELS = { permanent: 'Permanentes', deciduous: 'Decíduos', mixed: 'Misto' }
const VIEW_LABELS = { arch: 'Arcada', compact: 'Compacta', '3d': '3D' }

const TOOTH_NAMES = [
  '', 'Incisivo central', 'Incisivo lateral', 'Canino', 'Primeiro pré-molar',
  'Segundo pré-molar', 'Primeiro molar', 'Segundo molar', 'Terceiro molar'
]

const isDeciduous = tooth => tooth >= 51
function isUpper(tooth) {
  const q = Math.floor(tooth / 10)
  return q === 1 || q === 2 || q === 5 || q === 6
}
/** Lado direito do paciente: quadrantes 1, 4, 5 e 8. */
function isRightSide(tooth) {
  const q = Math.floor(tooth / 10)
  return q === 1 || q === 4 || q === 5 || q === 8
}
const isAnterior = tooth => tooth % 10 <= 3

function toothType(tooth) {
  const p = tooth % 10
  if (p <= 2) return 'incisor'
  if (p === 3) return 'canine'
  if (p <= 5) return isDeciduous(tooth) ? 'molar' : 'premolar'
  return 'molar'
}

function toothName(tooth) {
  const side = isRightSide(tooth) ? 'direito' : 'esquerdo'
  return `${TOOTH_NAMES[tooth % 10]} ${isUpper(tooth) ? 'superior' : 'inferior'} ${side}`
}

function surfaceLabel(tooth, surface) {
  switch (surface) {
    case 'mesial': return 'Mesial'
    case 'distal': return 'Distal'
    case 'buccal': return 'Vestibular'
    case 'occlusal': return isAnterior(tooth) ? 'Incisal' : 'Oclusal'
    default: return isUpper(tooth) ? 'Palatina' : 'Lingual'
  }
}

const marksOfTooth = (marks, tooth) => marks.filter(m => m.tooth === tooth)
const toothState = (marks, tooth) => marks.find(m => m.tooth === tooth && STATE_KINDS.includes(m.kind)) || null
const toothOrtho = (marks, tooth) => marks.find(m => m.tooth === tooth && ORTHO_KINDS.includes(m.kind)) || null
const surfaceMarks = (marks, tooth, surface) => marks
  .filter(m => m.tooth === tooth && m.surface === surface)
  .sort((a, b) => Number(b.status === 'planned') - Number(a.status === 'planned'))
const isToothAbsent = (marks, tooth) => (toothState(marks, tooth) || {}).kind === 'absent'
const canMarkAbsent = (marks, tooth) => !marks.some(m => m.tooth === tooth && (m.surface !== null || ORTHO_KINDS.includes(m.kind)))

const markLabel = m => m.surface ? `${KIND_LABELS[m.kind]} · ${surfaceLabel(m.tooth, m.surface)}` : KIND_LABELS[m.kind]

function toothSummary(marks, tooth) {
  const own = marksOfTooth(marks, tooth)
  if (!own.length) return `Dente ${tooth}: presente, sem marcações`
  return `Dente ${tooth}: ${own.map(m => `${markLabel(m)} (${STATUS_LABELS[m.status]})`).join('; ')}`
}

function surfaceSummary(marks, tooth, surface) {
  const list = surfaceMarks(marks, tooth, surface)
  if (!list.length) return 'sem marcação'
  return list.map(m => `${KIND_LABELS[m.kind]} (${STATUS_LABELS[m.status]})`).join('; ')
}

function range(from, to) {
  const step = from <= to ? 1 : -1
  return Array.from({ length: Math.abs(to - from) + 1 }, (_, i) => from + i * step)
}
const archTeeth = (rightQ, leftQ, count) => [...range(rightQ * 10 + count, rightQ * 10 + 1), ...range(leftQ * 10 + 1, leftQ * 10 + count)]
const ROWS = {
  upperPermanent: { key: 'upper-permanent', upper: true, teeth: archTeeth(1, 2, 8) },
  lowerPermanent: { key: 'lower-permanent', upper: false, teeth: archTeeth(4, 3, 8) },
  upperDeciduous: { key: 'upper-deciduous', upper: true, teeth: archTeeth(5, 6, 5) },
  lowerDeciduous: { key: 'lower-deciduous', upper: false, teeth: archTeeth(8, 7, 5) }
}
function archRows(dentition) {
  switch (dentition) {
    case 'permanent': return [ROWS.upperPermanent, ROWS.lowerPermanent]
    case 'deciduous': return [ROWS.upperDeciduous, ROWS.lowerDeciduous]
    default: return [ROWS.upperPermanent, ROWS.upperDeciduous, ROWS.lowerDeciduous, ROWS.lowerPermanent]
  }
}

/* --- Regras de gravação (Change.Resolve do backend) ------------------------ */
const kindGroup = k => STATE_KINDS.includes(k) ? 'state' : ORTHO_KINDS.includes(k) ? 'ortho' : 'surface'

/**
 * Aplica uma mudança às marcações. Devolve `{ marks }` ou `{ error }` com a
 * mesma mensagem que a API devolveria (409).
 */
function applyChange(marks, change) {
  const group = kindGroup(change.kind)
  const current = marksOfTooth(marks, change.tooth)
  let same = null
  const replaced = []
  for (const m of current) {
    const mg = kindGroup(m.kind)
    if (m.surface === change.surface && m.kind === change.kind) same = m
    else if (group !== 'surface' && mg === group) replaced.push(m)
    else if (m.kind === 'absent' && group !== 'state') return { error: 'Dente ausente não aceita marcação de face nem ortodontia' }
    else if (change.kind === 'absent' && mg !== 'state') return { error: 'Remova as marcações de face e a ortodontia do dente antes de marcá-lo como ausente' }
  }
  if (same && same.status === change.status) return { marks }
  let next = marks.filter(m => !replaced.includes(m))
  if (same) next = next.map(m => m === same ? { ...m, status: change.status } : m)
  else next = [...next, { id: newId(), tooth: change.tooth, surface: change.surface, kind: change.kind, status: change.status }]
  return { marks: next }
}

let idSeq = 0
const newId = () => `mock-${++idSeq}`

/**
 * Dados de demonstração: o `demoOdontogram()` do seed (paciente do aparelho
 * fixo) mais quatro marcações para exercitar todos os tipos na vista 3D:
 * selante, implante planejado e duas bandas.
 */
function demoMarks() {
  const E = 'existing', P = 'planned'
  const list = [
    { tooth: 36, surface: 'occlusal', kind: 'restoration', status: E },
    { tooth: 26, surface: 'mesial', kind: 'restoration', status: E },
    { tooth: 26, surface: 'occlusal', kind: 'restoration', status: E },
    { tooth: 16, surface: 'distal', kind: 'cavity', status: P },
    { tooth: 46, surface: null, kind: 'crown', status: E },
    { tooth: 18, surface: null, kind: 'absent', status: E },
    { tooth: 28, surface: null, kind: 'extraction_indicated', status: P },
    ...[13, 12, 11, 21, 22, 23, 33, 32, 31, 41, 42, 43].map(tooth => ({ tooth, surface: null, kind: 'bracket', status: E })),
    // Extras do mock (não estão no seed):
    { tooth: 37, surface: 'occlusal', kind: 'sealant', status: E },
    { tooth: 35, surface: null, kind: 'implant', status: P },
    { tooth: 16, surface: null, kind: 'band', status: E },
    { tooth: 26, surface: null, kind: 'band', status: E }
  ]
  return list.map(m => ({ id: newId(), ...m }))
}

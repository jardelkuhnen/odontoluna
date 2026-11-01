import type {
  OdontogramEvent, OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface
} from '~/types/api'

/** Faces na ordem em que a tela as lista. */
export const SURFACES: OdontogramSurface[] = ['occlusal', 'buccal', 'lingual', 'mesial', 'distal']

/** Marcações de face (exigem uma face). */
export const SURFACE_KINDS: OdontogramKind[] = ['cavity', 'restoration', 'sealant']
/** Estado do dente: um por dente; "presente" é não ter nenhum. */
export const STATE_KINDS: OdontogramKind[] = ['absent', 'implant', 'crown', 'extraction_indicated']
/** Ortodontia: um aparelho por dente. */
export const ORTHO_KINDS: OdontogramKind[] = ['bracket', 'band']

export const KIND_LABELS: Record<OdontogramKind, string> = {
  cavity: 'Cárie',
  restoration: 'Restauração',
  sealant: 'Selante',
  absent: 'Ausente',
  implant: 'Implante',
  crown: 'Coroa',
  extraction_indicated: 'Extração indicada',
  bracket: 'Bráquete',
  band: 'Banda'
}

export const STATUS_LABELS: Record<OdontogramStatus, string> = {
  existing: 'Existente',
  planned: 'Planejado'
}

export type Dentition = 'permanent' | 'deciduous' | 'mixed'

export const DENTITION_LABELS: Record<Dentition, string> = {
  permanent: 'Permanentes',
  deciduous: 'Decíduos',
  mixed: 'Misto'
}

/** Uma arcada na tela: dentes da esquerda para a direita de quem olha. */
export interface ArchRow {
  key: string
  upper: boolean
  teeth: number[]
}

function range(from: number, to: number): number[] {
  const step = from <= to ? 1 : -1
  return Array.from({ length: Math.abs(to - from) + 1 }, (_, i) => from + i * step)
}

/** Dentes da arcada: lado direito do paciente (à esquerda na tela) e lado esquerdo. */
function arch(rightQuadrant: number, leftQuadrant: number, count: number): number[] {
  return [
    ...range(rightQuadrant * 10 + count, rightQuadrant * 10 + 1),
    ...range(leftQuadrant * 10 + 1, leftQuadrant * 10 + count)
  ]
}

const ROWS: Record<'upperPermanent' | 'lowerPermanent' | 'upperDeciduous' | 'lowerDeciduous', ArchRow> = {
  upperPermanent: { key: 'upper-permanent', upper: true, teeth: arch(1, 2, 8) },
  lowerPermanent: { key: 'lower-permanent', upper: false, teeth: arch(4, 3, 8) },
  upperDeciduous: { key: 'upper-deciduous', upper: true, teeth: arch(5, 6, 5) },
  lowerDeciduous: { key: 'lower-deciduous', upper: false, teeth: arch(8, 7, 5) }
}

/** Arcadas mostradas, de cima para baixo. No misto, decíduos entre os permanentes. */
export function archRows(dentition: Dentition): ArchRow[] {
  switch (dentition) {
    case 'permanent': return [ROWS.upperPermanent, ROWS.lowerPermanent]
    case 'deciduous': return [ROWS.upperDeciduous, ROWS.lowerDeciduous]
    default: return [ROWS.upperPermanent, ROWS.upperDeciduous, ROWS.lowerDeciduous, ROWS.lowerPermanent]
  }
}

/** Dentição aberta ao entrar: mista se o paciente já tem marcação em decíduo. */
export function defaultDentition(marks: Pick<OdontogramMark, 'tooth'>[]): Dentition {
  return marks.some(m => isDeciduous(m.tooth)) ? 'mixed' : 'permanent'
}

/** Dente decíduo: quadrantes 5 a 8 da numeração FDI. */
export function isDeciduous(tooth: number): boolean {
  return tooth >= 51
}

/** Arcada superior: quadrantes 1, 2, 5 e 6. */
export function isUpper(tooth: number): boolean {
  const quadrant = Math.floor(tooth / 10)
  return quadrant === 1 || quadrant === 2 || quadrant === 5 || quadrant === 6
}

/** Incisivos e caninos (posições 1 a 3 do quadrante) têm borda incisal. */
function isAnterior(tooth: number): boolean {
  return tooth % 10 <= 3
}

/** Nome da face em pt-BR, conforme o dente (incisal, palatina). */
export function surfaceLabel(tooth: number, surface: OdontogramSurface): string {
  switch (surface) {
    case 'mesial': return 'Mesial'
    case 'distal': return 'Distal'
    case 'buccal': return 'Vestibular'
    case 'occlusal': return isAnterior(tooth) ? 'Incisal' : 'Oclusal'
    default: return isUpper(tooth) ? 'Palatina' : 'Lingual'
  }
}

export type FacePosition = 'top' | 'bottom' | 'left' | 'right' | 'center'

/**
 * Onde a face fica no desenho do dente. O mapa mostra o paciente de frente:
 * o lado direito dele (quadrantes 1, 4, 5 e 8) fica à esquerda, então a face
 * mesial (para a linha média) fica à direita do dente nesses quadrantes.
 * Vestibular fica para fora do mapa: em cima na arcada superior, embaixo na
 * inferior.
 */
export function facePosition(tooth: number, surface: OdontogramSurface): FacePosition {
  const upper = isUpper(tooth)
  const quadrant = Math.floor(tooth / 10)
  const midlineOnRight = quadrant === 1 || quadrant === 4 || quadrant === 5 || quadrant === 8
  switch (surface) {
    case 'occlusal': return 'center'
    case 'buccal': return upper ? 'top' : 'bottom'
    case 'lingual': return upper ? 'bottom' : 'top'
    case 'mesial': return midlineOnRight ? 'right' : 'left'
    default: return midlineOnRight ? 'left' : 'right'
  }
}

export function marksOfTooth(marks: OdontogramMark[], tooth: number): OdontogramMark[] {
  return marks.filter(m => m.tooth === tooth)
}

/** Estado do dente (ausente, implante, coroa, extração); null: presente. */
export function toothState(marks: OdontogramMark[], tooth: number): OdontogramMark | null {
  return marks.find(m => m.tooth === tooth && STATE_KINDS.includes(m.kind)) ?? null
}

/** Aparelho do dente (bráquete ou banda), se houver. */
export function toothOrtho(marks: OdontogramMark[], tooth: number): OdontogramMark | null {
  return marks.find(m => m.tooth === tooth && ORTHO_KINDS.includes(m.kind)) ?? null
}

/** Marcações da face. Planejada primeiro: é o que falta fazer. */
export function surfaceMarks(marks: OdontogramMark[], tooth: number, surface: OdontogramSurface): OdontogramMark[] {
  return marks
    .filter(m => m.tooth === tooth && m.surface === surface)
    .sort((a, b) => Number(b.status === 'planned') - Number(a.status === 'planned'))
}

/** Dente ausente não aceita face nem ortodontia (regra da API). */
export function isToothAbsent(marks: OdontogramMark[], tooth: number): boolean {
  return toothState(marks, tooth)?.kind === 'absent'
}

/** Dente com face ou aparelho não pode virar ausente (regra da API). */
export function canMarkAbsent(marks: OdontogramMark[], tooth: number): boolean {
  return !marks.some(m => m.tooth === tooth && (m.surface !== null || ORTHO_KINDS.includes(m.kind)))
}

/** Descrição de uma marcação: "Cárie · Mesial" ou "Coroa". */
export function markLabel(m: Pick<OdontogramMark, 'tooth' | 'surface' | 'kind'>): string {
  return m.surface ? `${KIND_LABELS[m.kind]} · ${surfaceLabel(m.tooth, m.surface)}` : KIND_LABELS[m.kind]
}

/** "Planejado → Existente"; null é "Sem marcação". */
export function eventChange(e: Pick<OdontogramEvent, 'from_status' | 'to_status'>): string {
  const side = (s: OdontogramStatus | null) => s ? STATUS_LABELS[s] : 'Sem marcação'
  return `${side(e.from_status)} → ${side(e.to_status)}`
}

/** Cor da marcação: azul para o que existe, vermelho para o planejado. */
export function statusColor(status: OdontogramStatus): string {
  return status === 'planned' ? 'var(--color-danger-accent)' : 'var(--color-info-accent)'
}

/**
 * Preenchimento de uma face: restauração é sólida; cárie e selante usam os
 * padrões listrado e pontilhado de `OdontogramDefs` (não dependem só da cor).
 */
export function faceFill(kind: OdontogramKind, status: OdontogramStatus): string {
  return kind === 'restoration' ? statusColor(status) : `url(#odo-${kind}-${status})`
}

/** Resumo para leitor de tela e dica do dente: "Dente 36: Coroa (Existente); Cárie · Mesial (Planejado)". */
export function toothSummary(marks: OdontogramMark[], tooth: number): string {
  const own = marksOfTooth(marks, tooth)
  if (!own.length) return `Dente ${tooth}: presente, sem marcações`
  return `Dente ${tooth}: ${own.map(m => `${markLabel(m)} (${STATUS_LABELS[m.status]})`).join('; ')}`
}

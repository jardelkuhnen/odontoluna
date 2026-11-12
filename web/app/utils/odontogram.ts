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

/* ---------------------------------------------------------------------------
 * Vista em arcada: dentes em SVG por tipo, dispostos em ferradura.
 * ------------------------------------------------------------------------- */

export type OdontogramView = 'arch' | 'compact' | '3d'

export const VIEW_LABELS: Record<OdontogramView, string> = {
  'arch': 'Arcada',
  'compact': 'Compacta',
  '3d': '3D'
}

/** A vista 3D só tem os dentes permanentes; as outras aceitam qualquer dentição. */
export function viewSupportsDentition(view: OdontogramView, dentition: Dentition): boolean {
  return view !== '3d' || dentition === 'permanent'
}

export type ToothType = 'incisor' | 'canine' | 'premolar' | 'molar'

/** Forma do dente: incisivos 1-2, canino 3; 4-5 pré-molares (nos decíduos, molares) e 6-8 molares. */
export function toothType(tooth: number): ToothType {
  const position = tooth % 10
  if (position <= 2) return 'incisor'
  if (position === 3) return 'canine'
  if (position <= 5) return isDeciduous(tooth) ? 'molar' : 'premolar'
  return 'molar'
}

/** Desenho oclusal de cada tipo, numa caixa `w`×`h` com a face vestibular em cima. */
export const TOOTH_SHAPES: Record<ToothType, { w: number, h: number, outline: string }> = {
  incisor: {
    w: 26,
    h: 30,
    outline: 'M8 0H18Q26 0 26 8V22Q26 30 18 30H8Q0 30 0 22V8Q0 0 8 0Z'
  },
  canine: {
    w: 26,
    h: 32,
    outline: 'M13 0L23 7Q26 16 24 24Q20 32 13 32Q6 32 2 24Q0 16 3 7Z'
  },
  premolar: {
    w: 30,
    h: 28,
    outline: 'M15 0Q30 0 30 14Q30 28 15 28Q0 28 0 14Q0 0 15 0Z'
  },
  molar: {
    w: 38,
    h: 36,
    outline: 'M9 1Q19 -1 29 1Q38 3 38 14V22Q38 34 28 35Q19 37 10 35Q0 34 0 22V14Q0 3 9 1Z'
  }
}

/** Fração da caixa ocupada pelo anel das quatro faces laterais. */
const FACE_INSET = 0.3

const fixed = (n: number) => Number(n.toFixed(2))

/** Pontos do polígono de uma face dentro da caixa `w`×`h` (as cinco faces cobrem a caixa inteira). */
export function facePolygon(position: FacePosition, w: number, h: number): string {
  const ix = fixed(w * FACE_INSET)
  const iy = fixed(h * FACE_INSET)
  const points: Record<FacePosition, number[][]> = {
    top: [[0, 0], [w, 0], [w - ix, iy], [ix, iy]],
    bottom: [[ix, h - iy], [w - ix, h - iy], [w, h], [0, h]],
    left: [[0, 0], [ix, iy], [ix, h - iy], [0, h]],
    right: [[w, 0], [w, h], [w - ix, h - iy], [w - ix, iy]],
    center: [[ix, iy], [w - ix, iy], [w - ix, h - iy], [ix, h - iy]]
  }
  return points[position].map(([x, y]) => `${x},${y}`).join(' ')
}

/**
 * Onde a face fica no desenho do dente na arcada. O dente é desenhado com a
 * face vestibular para fora da curva (em cima) e a lingual/palatina para
 * dentro (embaixo). A mesial (para a linha média) fica à direita nos
 * quadrantes em que o desenho da arcada gira o dente para a direita:
 * lado direito do paciente na arcada superior e lado esquerdo na inferior.
 */
export function archFacePosition(tooth: number, surface: OdontogramSurface): FacePosition {
  const quadrant = Math.floor(tooth / 10)
  const midlineOnRight = quadrant === 1 || quadrant === 4 || quadrant === 5 || quadrant === 8
  const mesialOnRight = isUpper(tooth) === midlineOnRight
  switch (surface) {
    case 'occlusal': return 'center'
    case 'buccal': return 'top'
    case 'lingual': return 'bottom'
    case 'mesial': return mesialOnRight ? 'right' : 'left'
    default: return mesialOnRight ? 'left' : 'right'
  }
}

/** Marcações da face em texto: "Cárie (Planejado)"; "sem marcação" se vazia. */
export function surfaceSummary(marks: OdontogramMark[], tooth: number, surface: OdontogramSurface): string {
  const list = surfaceMarks(marks, tooth, surface)
  if (!list.length) return 'sem marcação'
  return list.map(m => `${KIND_LABELS[m.kind]} (${STATUS_LABELS[m.status]})`).join('; ')
}

/** Um dente posicionado na arcada: centro, giro (graus) e escala do desenho, e onde vai o número. */
export interface ArchSlot {
  tooth: number
  type: ToothType
  x: number
  y: number
  rotation: number
  scale: number
  labelX: number
  labelY: number
}

/** Área de desenho de uma arcada (viewBox). */
export const ARCH_BOX = { width: 540, height: 200 } as const

const ARCH_CENTER_X = ARCH_BOX.width / 2
/** Y das pontas da ferradura (molares): embaixo na superior, em cima na inferior. */
const ARCH_BASE_Y = { upper: 205, lower: -5 } as const

interface ArchGeometry {
  rx: number
  ry: number
  /** Ângulo (graus) em que a curva termina, a partir da linha média. */
  span: number
  scale: number
  /** O número fica por fora da curva ou por dentro (decíduos dentro dos permanentes). */
  label: 'out' | 'in'
}

const GEOMETRY = {
  permanent: { rx: 210, ry: 165, span: 90, scale: 1, label: 'out' },
  deciduous: { rx: 165, ry: 130, span: 75, scale: 0.9, label: 'out' },
  nested: { rx: 152, ry: 108, span: 72, scale: 0.78, label: 'in' }
} satisfies Record<string, ArchGeometry>

const SAMPLES = 360
const GAP = 2

/**
 * Posiciona os dentes de uma arcada em ferradura (meia elipse) com a linha
 * média no topo (superior) ou embaixo (inferior). Os dentes ocupam o
 * comprimento da curva em proporção à largura de cada um; o giro mantém a
 * face vestibular voltada para fora. `nested` é a arcada decídua desenhada
 * dentro da permanente (dentição mista).
 */
export function archSlots(row: ArchRow, nested = false): ArchSlot[] {
  const g: ArchGeometry = nested ? GEOMETRY.nested : row.key.endsWith('deciduous') ? GEOMETRY.deciduous : GEOMETRY.permanent
  const sign = row.upper ? -1 : 1
  const baseY = row.upper ? ARCH_BASE_Y.upper : ARCH_BASE_Y.lower
  const maxT = (g.span * Math.PI) / 180

  // Comprimento da curva acumulado, para espaçar os dentes pela distância percorrida.
  const ts: number[] = []
  const lengths: number[] = [0]
  for (let i = 0; i <= SAMPLES; i++) {
    ts.push(-maxT + (2 * maxT * i) / SAMPLES)
    if (i > 0) {
      const t0 = ts[i - 1]!
      const t1 = ts[i]!
      lengths.push(lengths[i - 1]! + Math.hypot(g.rx * (Math.sin(t1) - Math.sin(t0)), g.ry * (Math.cos(t1) - Math.cos(t0))))
    }
  }
  const total = lengths[SAMPLES]!

  const widths = row.teeth.map(t => (TOOTH_SHAPES[toothType(t)].w + GAP) * g.scale)
  const widthSum = widths.reduce((a, b) => a + b, 0)
  // Se os dentes não enchem a curva, centraliza; se passam, a curva é só escala.
  const used = Math.min(widthSum, total)
  let walked = (total - used) / 2
  const factor = used / widthSum

  return row.teeth.map((tooth, i) => {
    const step = widths[i]! * factor
    const target = walked + step / 2
    walked += step

    let j = 1
    while (j < SAMPLES && lengths[j]! < target) j++
    const span = lengths[j]! - lengths[j - 1]!
    const ratio = span === 0 ? 0 : (target - lengths[j - 1]!) / span
    const t = ts[j - 1]! + (ts[j]! - ts[j - 1]!) * ratio

    const x = ARCH_CENTER_X + g.rx * Math.sin(t)
    const y = baseY + sign * g.ry * Math.cos(t)
    // Normal para fora da elipse; o desenho gira para a face vestibular acompanhá-la.
    const nx = Math.sin(t) / g.rx
    const ny = (sign * Math.cos(t)) / g.ry
    const norm = Math.hypot(nx, ny)
    const rotation = (Math.atan2(nx, -ny) * 180) / Math.PI
    const reach = (TOOTH_SHAPES[toothType(tooth)].h * g.scale) / 2 + 13
    const dir = g.label === 'out' ? 1 : -1

    return {
      tooth,
      type: toothType(tooth),
      x: fixed(x),
      y: fixed(y),
      rotation: fixed(rotation),
      scale: g.scale,
      labelX: fixed(x + (dir * reach * nx) / norm),
      labelY: fixed(y + (dir * reach * ny) / norm)
    }
  })
}

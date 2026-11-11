/**
 * Decisão da cena da arcada, sem tocar em WebGL: dado as marcações, a seleção
 * e as opções da vista, `buildArchFrame` devolve o que desenhar e em que passe
 * (opaco, translúcido, osso em raio-X), os candidatos a rótulo e glifo e a
 * lista de seleção por cor. O renderizador (O3D-07) só executa o que vem daqui.
 * Funções puras; as regras vêm do mock (`toothMaterial`, `refreshInfo`,
 * ordem de `renderArch`, `labelRank`, setas de `onKey`).
 */
import type { OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface } from '~/types/api'
import { archRows, surfaceMarks, toothOrtho, toothState } from '~/utils/odontogram'
import { FOV } from '~/utils/odontogram3d/camera'
import type { ArchOnly, Size } from '~/utils/odontogram3d/camera'
import { FACE_ORDER, crownFaceParams } from '~/utils/odontogram3d/faces'
import { ARCH_TO_SKULL, jawMatrix, layoutTeeth } from '~/utils/odontogram3d/layout'
import type { ToothPlacement } from '~/utils/odontogram3d/layout'
import { DEG, M4, V3, clamp, mix } from '~/utils/odontogram3d/math'
import type { Mat4, Vec3 } from '~/utils/odontogram3d/math'
import type { Arch } from '~/utils/odontogram3d/teeth'

export type Rgb = readonly [number, number, number]
export type Rgba = readonly [number, number, number, number]

/** Cores da vista, lidas dos tokens CSS (a leitura fica fora, no componente). */
export interface Palette {
  canvas: Rgb
  tooth: Rgb
  root: Rgb
  outline: Rgb
  gold: Rgb
  bone: Rgb
  /** Marcação existente e planejada. */
  existing: Rgb
  planned: Rgb
}

export type BoneMode = 'solid' | 'xray' | 'none'
export type ArrowKey = 'ArrowLeft' | 'ArrowRight' | 'ArrowUp' | 'ArrowDown'

/** Abertura máxima da boca (graus). */
export const JAW_MAX = 26

/** Código do padrão de cada tipo de marcação de face, no shader. */
export const PATTERN: Record<'restoration' | 'cavity' | 'sealant', number> = { restoration: 1, cavity: 2, sealant: 3 }

/** Malha a desenhar: peças de um dente (por arcada e posição) ou um osso. */
export type MeshRef
  = | { kind: 'tooth' | 'crown' | 'implant' | 'bracket' | 'band', arch: Arch, pos: number }
    | { kind: 'skull' | 'mandible' }

/** Chave estável da malha, para cache de buffers. */
export function meshKey(ref: MeshRef): string {
  return 'arch' in ref ? `${ref.kind}-${ref.arch}${ref.pos}` : ref.kind
}

export interface SolidMaterial {
  color: Rgb
  /** Cor da raiz (abaixo do colo), nos dentes. */
  color2?: Rgb
  tooth?: boolean
  /** Cinco faces × (r, g, b, padrão); padrão 0: sem marcação. */
  faces?: Float32Array
  crown?: Vec3
  table?: readonly [number, number]
  rim: Rgb
  rimK: number
  spec: number
  gold?: Rgb
  /** Seleção: [1 selecionado, 0,5 sob o cursor; índice da face (−1: nenhuma); 0]. */
  sel?: Vec3
  /** Cor e força do tingimento (coroa protética). */
  tint?: Rgba
  alpha?: number
}

export interface GhostMaterial {
  color: Rgb
  ghost: Vec3
}

export interface DrawItem {
  /** Dente a que a peça pertence (número FDI); null no osso. */
  tooth: number | null
  mesh: MeshRef
  model: Mat4
  material: SolidMaterial
}

export interface GhostItem {
  mesh: MeshRef
  model: Mat4
  material: GhostMaterial
}

/** Item da passada de seleção por cor: `id` 0 só esconde o que está atrás (osso). */
export interface PickItem {
  mesh: MeshRef
  model: Mat4
  id: number
  faces: boolean
  crown?: Vec3
  table?: readonly [number, number]
}

export interface LabelItem {
  tooth: number
  /** 0 selecionado, 1 com marcação, 2 o resto: quem fica quando faltar espaço. */
  rank: 0 | 1 | 2
  selected: boolean
  /** Centro da coroa no espaço do mundo. */
  centre: Vec3
  /** Onde ancorar o número, no mundo. */
  numberAnchor: Vec3
  /** Direção vestibular e eixo oclusal do dente, no mundo. */
  facingDir: Vec3
  axialDir: Vec3
  /** Glifo da situação do dente (ausente, implante, coroa, extração), se houver. */
  badge: { kind: OdontogramKind, status: OdontogramStatus, sizeMm: number } | null
}

export interface ArchFrame {
  /** Passe opaco, na ordem de desenho: dentes e aparelhos, depois o osso sólido. */
  opaque: DrawItem[]
  /** Passe com mistura: dentes ausentes e coroas de implantes planejados. */
  translucent: DrawItem[]
  /** Osso em raio-X, depois do translúcido. */
  ghost: GhostItem[]
  pick: PickItem[]
  /** Dos mais prioritários para os menos. */
  labels: LabelItem[]
}

/* --- Cores ------------------------------------------------------------------ */

export const mixColor = (a: Rgb, b: Rgb, t: number): Rgb => [mix(a[0], b[0], t), mix(a[1], b[1], t), mix(a[2], b[2], t)]

/** Metal do implante e aparelhos: a cor da situação puxada para cinza. */
const METAL: Rgb = [0.62, 0.62, 0.64]

/* --- Dentes ----------------------------------------------------------------- */

/** Os 32 dentes permanentes, na ordem do layout. O `id` da seleção por cor é o índice + 1. */
export const LAYOUT: readonly ToothPlacement[] = layoutTeeth()

/** Dente de um id da seleção por cor, ou null (0 e ids fora da faixa). */
export function toothFromPickId(id: number): number | null {
  return LAYOUT[id - 1]?.tooth ?? null
}

/** Marcação do dente com a cor da sua situação: existe a marcação, existe a cor. */
export interface ColoredMark {
  mark: OdontogramMark
  color: Rgb
}

export interface ToothInfo {
  state: ColoredMark | null
  ortho: ColoredMark | null
  faces: Float32Array
  marked: boolean
}

/** O que as marcações de um dente pedem do desenho: cores, padrões por face, aparelho e situação. */
export function toothInfo(marks: OdontogramMark[], tooth: number, pal: Palette): ToothInfo {
  const colored = (mark: OdontogramMark | null): ColoredMark | null => mark && { mark, color: pal[mark.status] }
  const faces = new Float32Array(20)
  FACE_ORDER.forEach((surface, i) => {
    const top = surfaceMarks(marks, tooth, surface)[0]
    if (!top) return
    faces.set([...pal[top.status], PATTERN[top.kind as keyof typeof PATTERN]], i * 4)
  })
  return {
    state: colored(toothState(marks, tooth)),
    ortho: colored(toothOrtho(marks, tooth)),
    faces,
    marked: marks.some(m => m.tooth === tooth)
  }
}

export interface ToothMaterialInput {
  selected: boolean
  hover: boolean
  surface: OdontogramSurface | null
}

/** Material do dente: cores, faces marcadas, contorno, seleção e o efeito da situação. */
export function toothMaterial(t: ToothPlacement, info: ToothInfo, pal: Palette, input: ToothMaterialInput): SolidMaterial {
  const cp = crownFaceParams(t.spec)
  const mat: SolidMaterial = {
    color: pal.tooth,
    color2: pal.root,
    tooth: true,
    faces: info.faces,
    crown: [cp.height, cp.incisalFrom, 0],
    table: cp.table ?? [0, 0],
    rim: pal.outline,
    rimK: 0.5,
    spec: 0.2,
    gold: pal.gold,
    sel: [
      input.selected ? 1 : input.hover ? 0.5 : 0,
      input.selected && input.surface ? FACE_ORDER.indexOf(input.surface) : -1,
      0
    ]
  }
  const state = info.state
  if (state?.mark.kind === 'crown') mat.tint = [...state.color, 0.42]
  if (state?.mark.kind === 'extraction_indicated') {
    mat.color = mixColor(pal.tooth, state.color, 0.2)
    mat.color2 = mixColor(pal.root, state.color, 0.2)
    mat.rim = state.color
    mat.rimK = 0.85
  }
  return mat
}

/* --- Arcada ------------------------------------------------------------------ */

/** Matriz de cada arcada: a superior fica no crânio; a inferior gira com a mandíbula. */
export function jawModels(jawDegrees: number): { upper: Mat4, lower: Mat4 } {
  return { upper: ARCH_TO_SKULL, lower: M4.mul(ARCH_TO_SKULL, jawMatrix(clamp(jawDegrees, 0, JAW_MAX) * DEG)) }
}

export interface ArchFrameInput {
  marks: OdontogramMark[]
  selectedTooth: number | null
  selectedSurface: OdontogramSurface | null
  hoverTooth: number | null
  bone: BoneMode
  /** 0 a `JAW_MAX`; valores fora da faixa são limitados. */
  jawDegrees: number
  /** Vistas oclusais: mostra só uma arcada. */
  only: ArchOnly
  palette: Palette
}

/** Prioridade do rótulo na disputa por espaço: selecionado, com marcação, depois o resto. */
export function labelRank(selected: boolean, marked: boolean): 0 | 1 | 2 {
  if (selected) return 0
  return marked ? 1 : 2
}

export function buildArchFrame(input: ArchFrameInput): ArchFrame {
  const { marks, selectedTooth, selectedSurface, hoverTooth, bone, only, palette: pal } = input
  const models = jawModels(input.jawDegrees)
  const opaque: DrawItem[] = []
  const translucent: DrawItem[] = []
  const ghost: GhostItem[] = []
  const pick: PickItem[] = []
  const labels: LabelItem[] = []

  LAYOUT.forEach((t, index) => {
    if (only && only !== t.arch) return
    const model = M4.mul(t.upper ? models.upper : models.lower, t.local)
    const info = toothInfo(marks, t.tooth, pal)
    const selected = selectedTooth === t.tooth
    const mat = toothMaterial(t, info, pal, { selected, hover: hoverTooth === t.tooth, surface: selectedSurface })
    const ref = (kind: 'tooth' | 'crown' | 'implant' | 'bracket' | 'band'): MeshRef => ({ kind, arch: t.arch, pos: t.pos })
    const state = info.state

    if (state?.mark.kind === 'absent') {
      translucent.push({ tooth: t.tooth, mesh: ref('tooth'), model, material: { ...mat, alpha: 0.16, spec: 0 } })
    } else if (state?.mark.kind === 'implant') {
      // Implante: parafuso e pilar na cor da situação; a coroa fica translúcida enquanto é plano.
      opaque.push({
        tooth: t.tooth,
        mesh: ref('implant'),
        model,
        material: { color: mixColor(state.color, METAL, 0.3), rim: pal.outline, rimK: 0.35, spec: 0.4 }
      })
      if (state.mark.status === 'planned') translucent.push({ tooth: t.tooth, mesh: ref('crown'), model, material: { ...mat, alpha: 0.34 } })
      else opaque.push({ tooth: t.tooth, mesh: ref('crown'), model, material: mat })
    } else {
      opaque.push({ tooth: t.tooth, mesh: ref('tooth'), model, material: mat })
    }
    if (info.ortho) {
      opaque.push({
        tooth: t.tooth,
        mesh: ref(info.ortho.mark.kind === 'bracket' ? 'bracket' : 'band'),
        model,
        material: { color: info.ortho.color, rim: pal.outline, rimK: 0.3, spec: 0.35 }
      })
    }

    const cp = crownFaceParams(t.spec)
    pick.push({ mesh: ref('tooth'), model, id: index + 1, faces: true, crown: [cp.height, cp.incisalFrom, 0], table: cp.table ?? [0, 0] })

    const centre = M4.point(model, [0, t.spec.CH * 0.5, 0])
    labels.push({
      tooth: t.tooth,
      rank: labelRank(selected, info.marked),
      selected,
      centre,
      numberAnchor: M4.point(model, [0, -3.2, t.spec.BL / 2 + 5.6]),
      facingDir: V3.norm(M4.dir(model, [0, 0, 1])),
      axialDir: V3.norm(M4.dir(model, [0, 1, 0])),
      badge: state ? { kind: state.mark.kind, status: state.mark.status, sizeMm: Math.max(t.spec.MD, t.spec.BL) * 1.05 } : null
    })
  })

  const showUpper = only !== 'lower'
  const showLower = only !== 'upper'
  const boneMat: SolidMaterial = { color: pal.bone, rim: pal.outline, rimK: 0.45, spec: 0.04 }
  const ident = M4.ident()
  if (bone === 'solid') {
    if (showUpper) opaque.push({ tooth: null, mesh: { kind: 'skull' }, model: ident, material: boneMat })
    if (showLower) opaque.push({ tooth: null, mesh: { kind: 'mandible' }, model: models.lower, material: boneMat })
    // O osso sólido esconde o que está atrás: entra na seleção sem id.
    if (showUpper) pick.push({ mesh: { kind: 'skull' }, model: ident, id: 0, faces: false })
    if (showLower) pick.push({ mesh: { kind: 'mandible' }, model: models.lower, id: 0, faces: false })
  } else if (bone === 'xray') {
    const material: GhostMaterial = { color: pal.outline, ghost: [0.05, 0.6, 1.7] }
    if (showUpper) ghost.push({ mesh: { kind: 'skull' }, model: ident, material })
    if (showLower) ghost.push({ mesh: { kind: 'mandible' }, model: models.lower, material })
  }

  labels.sort((a, b) => a.rank - b.rank)
  return { opaque, translucent, ghost, pick, labels }
}

/* --- Rótulos e glifos ---------------------------------------------------------- */

/** O número some nos dentes de costas para a câmera, menos nas vistas oclusais. */
export function numberFacesCamera(label: Pick<LabelItem, 'centre' | 'facingDir' | 'axialDir'>, eye: Vec3): boolean {
  const toEye = V3.norm(V3.sub(eye, label.centre))
  const facing = V3.dot(label.facingDir, toEye)
  const axial = Math.abs(V3.dot(label.axialDir, toEye))
  return facing > -0.05 || axial > 0.75
}

export interface LabelCandidate {
  tooth: number
  x: number
  y: number
  selected: boolean
}

/** Margem da tela e caixa de colisão entre números, em pixels. */
const LABEL_EDGE = 8
const LABEL_BOX = { w: 19, h: 14 }

/**
 * Quais números cabem: os candidatos vêm do mais prioritário ao menos; o
 * selecionado sempre fica, os demais só se não colidirem com um já aceito e
 * estiverem dentro da tela.
 */
export function placeLabels(candidates: readonly LabelCandidate[], size: Size): Set<number> {
  const placed: LabelCandidate[] = []
  const shown = new Set<number>()
  for (const c of candidates) {
    const inside = c.x > LABEL_EDGE && c.x < size.w - LABEL_EDGE && c.y > LABEL_EDGE && c.y < size.h - LABEL_EDGE
    if (!inside) continue
    if (!c.selected && placed.some(q => Math.abs(q.x - c.x) < LABEL_BOX.w && Math.abs(q.y - c.y) < LABEL_BOX.h)) continue
    placed.push(c)
    shown.add(c.tooth)
  }
  return shown
}

/** Tamanho do glifo em pixels: acompanha o dente na tela, entre 16 e 46. `depthW` é o w de clip do ponto. */
export function badgeSizePx(sizeMm: number, size: Size, depthW: number, fov = FOV): number {
  return clamp((size.h / 2) / (Math.tan(fov / 2) * depthW) * sizeMm, 16, 46)
}

/* --- Teclado -------------------------------------------------------------------- */

const KEY_ROWS = archRows('permanent').map(r => r.teeth)

/**
 * Próximo dente pelas setas, na ordem da ficha (da direita à esquerda do
 * paciente, em cada arcada). Sem seleção, esquerda/direita entram pelo meio da
 * arcada superior e cima/baixo pela coluna central. Nas pontas fica onde está.
 */
export function nextTooth(current: number | null, key: ArrowKey): number {
  let row = current === null ? -1 : KEY_ROWS.findIndex(r => r.includes(current))
  let col = row >= 0 ? KEY_ROWS[row]!.indexOf(current!) : -1
  if (key === 'ArrowRight' || key === 'ArrowLeft') {
    if (row < 0) {
      row = 0
      col = key === 'ArrowRight' ? 7 : 8
    }
    col = clamp(col + (key === 'ArrowRight' ? 1 : -1), 0, 15)
  } else {
    if (row < 0) col = 7
    row = key === 'ArrowDown' ? 1 : 0
  }
  return KEY_ROWS[row]![col]!
}

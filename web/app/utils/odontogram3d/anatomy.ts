/**
 * Estrutura do dente para a vista de corte: camadas aninhadas como sólidos
 * fechados (esmalte ⊃ dentina ⊃ polpa; cemento ⊃ dentina; ligamento, osso e
 * gengiva em volta da raiz) e o plano que as atravessa. Cada camada ganha a
 * sua "tampa" colorida pelo stencil, da mais externa para a mais interna, e
 * por isso toda malha precisa ser fechada.
 *
 * Funções puras, sem DOM nem WebGL: `buildStructureFrame` decide o que
 * desenhar e com que material; o executor fica em `gl/draw.ts`. Vem do mock
 * (`60-anatomy.js` e `renderStructure`, `setCut` e `enterStructure` de
 * `50-scene.js`).
 */
import type { OdontogramMark } from '~/types/api'
import { isUpper, toothState } from '~/utils/odontogram'
import { fitDistance } from '~/utils/odontogram3d/camera'
import type { CameraState, Size } from '~/utils/odontogram3d/camera'
import { DEG, M4, clamp, smoothstep } from '~/utils/odontogram3d/math'
import type { Mat4, Vec3 } from '~/utils/odontogram3d/math'
import { mapMesh, mergeMeshes } from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import { LAYOUT, toothInfo, toothMaterial } from '~/utils/odontogram3d/scene'
import type { GhostMaterial, Palette, Rgb, SolidMaterial } from '~/utils/odontogram3d/scene'
import { smax, surfaceNets } from '~/utils/odontogram3d/sdf'
import { DETAIL, buildCrown, buildRootTube, buildRootsMesh, isPosterior, specOf } from '~/utils/odontogram3d/teeth'
import type { ToothSpec } from '~/utils/odontogram3d/teeth'

/* --- Camadas -------------------------------------------------------------------- */

export type LayerKey = 'enamel' | 'dentin' | 'pulp' | 'cementum' | 'ligament' | 'bone' | 'gum'

export interface LayerInfo {
  key: LayerKey
  label: string
  text: string
}

/** As sete camadas, na ordem da legenda. */
export const LAYERS: readonly LayerInfo[] = [
  { key: 'enamel', label: 'Esmalte', text: 'Camada externa da coroa. É o tecido mais duro do corpo.' },
  { key: 'dentin', label: 'Dentina', text: 'Forma o corpo do dente, sob o esmalte e o cemento.' },
  { key: 'pulp', label: 'Polpa', text: 'Câmara pulpar e canais radiculares, com nervos e vasos.' },
  { key: 'cementum', label: 'Cemento', text: 'Reveste a raiz e ancora as fibras do ligamento.' },
  { key: 'ligament', label: 'Ligamento periodontal', text: 'Fibras que prendem a raiz ao osso.' },
  { key: 'bone', label: 'Osso alveolar', text: 'Sustenta o dente. O alvéolo acompanha a forma da raiz.' },
  { key: 'gum', label: 'Gengiva', text: 'Recobre o osso e sela o colo do dente.' }
]

/** Ordem das tampas: de fora para dentro, a de dentro pinta por cima. */
export const CAP_ORDER: readonly LayerKey[] = ['gum', 'bone', 'ligament', 'cementum', 'enamel', 'dentin', 'pulp']

/** Camadas que ficam em volta do dente e podem ser escondidas. */
export const SUPPORT_LAYERS: readonly LayerKey[] = ['gum', 'bone', 'ligament']

/** Espessura do esmalte (mm) por tipo de dente. */
const ENAMEL_MM = { molar: 1.5, premolar: 1.3, canine: 1.15, incisor: 0.95 } as const

export interface Anatomy {
  meshes: Record<LayerKey, Mesh>
  /** Meia-extensão do bloco de osso e gengiva (mm) e fundo do osso. */
  extent: { x: number, z: number, yBot: number }
  /** Altura do meio do dente (mm), no referencial local. */
  centerY: number
  /** Raio (mm) que envolve o dente e o suporte, para enquadrar. */
  radius: number
}

/** Bloco de osso alveolar e gengiva em volta da raiz, com as faces proximais cortadas retas. */
function buildSupport(spec: ToothSpec): { bone: Mesh, gum: Mesh, extent: Anatomy['extent'] } {
  const X = spec.MD / 2 + 2.3
  const Zb = spec.BL / 2 + 2.5
  const Zg = Zb + 1.7
  const maxLen = Math.max(...spec.roots.map(r => r.len))
  const yBot = -(maxLen + 3.4)
  // A crista óssea fica ~2 mm abaixo do colo e sobe um pouco no septo interdental.
  const crest = (x: number): number => -1.9 + 0.9 * smoothstep(spec.cMD / 2, X, x)
  // A margem gengival cobre o colo; a papila sobe entre os dentes.
  const margin = (x: number): number => 1.15 + 1.5 * smoothstep(spec.cMD / 2 * 0.9, X, x)
  const sdBone = (x: number, y: number, z: number): number => {
    x = Math.abs(x)
    z = Math.abs(z)
    const c = crest(x)
    let d = smax(y - c, z - (Zb + 0.04 * (c - y)), 1.5)
    d = Math.max(d, yBot - y)
    return Math.max(d, x - X)
  }
  const gumBottom = -10.5
  const sdGum = (x: number, y: number, z: number): number => {
    x = Math.abs(x)
    z = Math.abs(z)
    const m = margin(x)
    let d = smax(y - m, z - (Zg + 0.04 * (m - y)), 2.4)
    d = smax(d, gumBottom - y, 0.8)
    return Math.max(d, x - (X - 0.06))
  }
  const h = 0.45
  const bone = surfaceNets(sdBone, { x1: X + 1, y0: yBot - 1, y1: 1, z0: -(Zb + 1.5), z1: Zb + 1.5 }, h)
  const gum = surfaceNets(sdGum, { x1: X + 1, y0: gumBottom - 1.5, y1: 4.6, z0: -(Zg + 1.5), z1: Zg + 1.5 }, h)
  return { bone, gum, extent: { x: X, z: Zg, yBot } }
}

/** Todas as camadas de um dente, no referencial local (coroa em +Y). */
export function buildAnatomy(spec: ToothSpec): Anatomy {
  const d = DETAIL.close
  const molar = spec.cls === 'molar'
  const enamel = buildCrown(spec, d)
  const cementum = buildRootsMesh(spec, d)
  const dentin = mergeMeshes([buildCrown(spec, d, ENAMEL_MM[spec.cls]), buildRootsMesh(spec, d, { grow: -0.3 })])
  // Polpa: a câmara repete a coroa em miniatura (os cornos pulpares seguem as cúspides).
  const trunk = isPosterior(spec) ? spec.trunk : undefined
  const floor = trunk ? -Math.min(2.4, trunk * 0.5) : -1.4
  const roof = spec.CH * (isPosterior(spec) ? 0.5 : 0.62)
  const kx = molar ? 0.5 : 0.38
  const kz = isPosterior(spec) ? 0.5 : 0.36
  const chamber = mapMesh(enamel, (x, y, z) => [x * kx, floor + (y / spec.CH) * (roof - floor), z * kz])
  const canals = spec.roots.map(r => buildRootTube(r, d, { canal: true, yTop: floor + 0.7, w1: 0.94 }))
  const pulp = mergeMeshes([chamber, ...canals])
  const ligament = buildRootsMesh(spec, d, { grow: 0.34 })
  const support = buildSupport(spec)
  const maxLen = Math.max(...spec.roots.map(r => r.len))
  return {
    meshes: { enamel, cementum, dentin, pulp, ligament, bone: support.bone, gum: support.gum },
    extent: support.extent,
    centerY: (spec.CH - maxLen) / 2,
    radius: (spec.CH + maxLen) / 2 + 4.5
  }
}

/* --- Corte -------------------------------------------------------------------------- */

/** Plano do corte: mésio-distal (normal em Z) ou vestíbulo-lingual (normal em X). */
export type CutAxis = 'md' | 'vl'

export interface Cut {
  axis: CutAxis
  /** Posição (mm) ao longo da normal, no mundo. */
  offset: number
}

/**
 * Corte que melhor mostra cada dente: mésio-distal nos molares (nos superiores,
 * passando pelas raízes vestibulares) e vestíbulo-lingual nos demais.
 */
export function defaultCut(tooth: number): Cut {
  const spec = specOf(tooth)
  if (spec.cls !== 'molar') return { axis: 'vl', offset: 0 }
  const buccal = isUpper(tooth) ? spec.roots.filter(r => r.z > 0) : []
  const offset = buccal.reduce((sum, r) => sum + r.z, 0) / (buccal.length || 1)
  return { axis: 'md', offset }
}

/** Meia-extensão do dente ao longo da normal do corte (mm), para a escala do controle. */
export function cutExtent(anatomy: Pick<Anatomy, 'extent'>, axis: CutAxis): number {
  return (axis === 'md' ? anatomy.extent.z : anatomy.extent.x) + 0.6
}

/** Profundidade máxima do controle (%): 0 não corta, 50 passa pelo meio. */
export const DEPTH_MAX = 90

export function cutOffset(depth: number, extent: number): number {
  return extent * (1 - depth / 50)
}

export function cutDepth(offset: number, extent: number): number {
  return Math.round(clamp(50 * (1 - offset / extent), 0, DEPTH_MAX))
}

/** O plano só corta quando entra no dente (folga de 0,05 mm). */
export function isCutting(offset: number, extent: number): boolean {
  return offset < extent - 0.05
}

export type Plane = readonly [number, number, number, number]

export interface CutQuad {
  /** Seis vértices (dois triângulos) no mundo. */
  vertices: Float32Array
  /** Eixos do plano, usados na textura do osso. */
  u: Vec3
  v: Vec3
  plane: Plane
}

/** Quadrilátero do plano de corte no mundo, grande o bastante para cobrir o dente. */
export function cutQuad(axis: CutAxis, offset: number, centerY: number, size: number): CutQuad {
  const n: Vec3 = axis === 'md' ? [0, 0, 1] : [1, 0, 0]
  const u: Vec3 = axis === 'md' ? [1, 0, 0] : [0, 0, 1]
  const v: Vec3 = [0, 1, 0]
  const c: Vec3 = [n[0] * offset, centerY, n[2] * offset]
  const corner = (a: number, b: number): Vec3 => [
    c[0] + u[0] * a * size + v[0] * b * size,
    c[1] + u[1] * a * size + v[1] * b * size,
    c[2] + u[2] * a * size + v[2] * b * size
  ]
  const p = [corner(-1, -1), corner(1, -1), corner(1, 1), corner(-1, -1), corner(1, 1), corner(-1, 1)]
  return { vertices: new Float32Array(p.flat()), u, v, plane: [n[0], n[1], n[2], -offset] }
}

/** Lado direito do paciente: quadrantes 1, 4, 5 e 8. */
export function isRightSide(tooth: number): boolean {
  const q = Math.floor(tooth / 10)
  return q === 1 || q === 4 || q === 5 || q === 8
}

/** Coroa para baixo nos superiores; mesial sempre do lado da linha média. */
export function structureModel(tooth: number): Mat4 {
  return M4.scale(isRightSide(tooth) ? -1 : 1, isUpper(tooth) ? -1 : 1, 1)
}

/** Altura do meio do dente no mundo (nos superiores o dente está de cabeça para baixo). */
export function structureCenterY(tooth: number, anatomy: Pick<Anatomy, 'centerY'>): number {
  return (isUpper(tooth) ? -1 : 1) * anatomy.centerY
}

/** Câmera que mostra a face cortada de frente, um pouco de lado para dar volume. */
export function structureView(axis: CutAxis, centerY: number, radius: number, size: Size): CameraState {
  return {
    target: [0, centerY, 0],
    yaw: (axis === 'md' ? 18 : 72) * DEG,
    pitch: 5 * DEG,
    dist: fitDistance(radius * 0.8, size)
  }
}

/** Dente ausente ou com implante não tem estrutura natural para mostrar. */
export function hasNaturalStructure(marks: OdontogramMark[], tooth: number): boolean {
  const kind = toothState(marks, tooth)?.kind
  return kind !== 'absent' && kind !== 'implant'
}

/* --- Quadro da estrutura ---------------------------------------------------------- */

/** Cores das camadas, lidas dos tokens `--color-anat-*` (a leitura fica no visualizador). */
export interface AnatomyPalette {
  enamel: Rgb
  dentin: Rgb
  pulp: Rgb
  cementum: Rgb
  ligament: Rgb
  bone: Rgb
  /** Poros do osso na face cortada. */
  bonePore: Rgb
  gum: Rgb
}

export interface CapStyle {
  color: Rgb
  colorB: Rgb
  texture: boolean
  shade: number
}

export interface StructureInput {
  tooth: number
  anatomy: Pick<Anatomy, 'extent' | 'centerY' | 'radius'>
  cut: Cut
  /** Mostra ligamento, osso e gengiva. */
  support: boolean
  /** Camada em destaque: aparece inteira e sólida; o resto vira silhueta. */
  focus: LayerKey | null
  marks: OdontogramMark[]
  palette: Palette
  colors: AnatomyPalette
}

export interface StructureFrame {
  model: Mat4
  /** Plano que descarta o lado positivo, ou null quando o corte não entra no dente. */
  clip: Plane | null
  quad: CutQuad
  /** Camadas sólidas, de fora para dentro. */
  solids: Array<{ layer: LayerKey, material: SolidMaterial }>
  /** Camadas translúcidas (silhueta), só com uma camada em destaque. */
  ghosts: LayerKey[]
  ghost: GhostMaterial
  /** Tampas do corte, de fora para dentro; vazio sem corte ou com destaque. */
  caps: Array<{ layer: LayerKey, style: CapStyle }>
}

/** O que desenhar na estrutura: materiais por camada, o corte e as tampas. */
export function buildStructureFrame(input: StructureInput): StructureFrame {
  const { tooth, anatomy, cut, support, focus, palette: pal, colors } = input
  const placement = LAYOUT.find(t => t.tooth === tooth)
  if (!placement) throw new RangeError(`Dente sem vista 3D: ${tooth}`)
  const info = toothInfo(input.marks, tooth, pal)
  const centerY = structureCenterY(tooth, anatomy)
  const extent = cutExtent(anatomy, cut.axis)
  const cutting = isCutting(cut.offset, extent)
  const quad = cutQuad(cut.axis, cut.offset, centerY, anatomy.radius * 1.6)
  const shown = (k: LayerKey): boolean => support || !SUPPORT_LAYERS.includes(k)
  const layers = CAP_ORDER.filter(shown)

  // Por fora, esmalte e cemento têm a cor do dente da arcada; o tom anatômico fica para a face cortada.
  const outer = toothMaterial(placement, info, pal, { selected: false, hover: false, surface: null })
  const material = (k: LayerKey): SolidMaterial => {
    if (k === 'enamel') return { ...outer, color2: outer.color, rimK: 0.4, spec: 0.22 }
    return { color: k === 'cementum' ? pal.root : colors[k], rim: pal.outline, rimK: 0.3, spec: 0.03 }
  }
  const ghost: GhostMaterial = { color: pal.outline, ghost: [0.02, 0.4, 1.9] }

  if (focus) {
    const base = material(focus)
    return {
      model: structureModel(tooth),
      clip: null,
      quad,
      solids: [{ layer: focus, material: { ...base, color: focus === 'enamel' ? pal.tooth : colors[focus], rimK: 0.45 } }],
      ghosts: layers.filter(k => k !== focus),
      ghost,
      caps: []
    }
  }
  return {
    model: structureModel(tooth),
    clip: cutting ? quad.plane : null,
    quad,
    solids: layers.map(layer => ({ layer, material: material(layer) })),
    ghosts: [],
    ghost,
    caps: cutting
      ? layers.map(layer => ({ layer, style: { color: colors[layer], colorB: colors.bonePore, texture: layer === 'bone', shade: 0.97 } }))
      : []
  }
}

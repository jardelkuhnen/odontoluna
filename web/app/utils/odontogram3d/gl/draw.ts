/**
 * Executa um `ArchFrame` (decidido em `scene.ts`) no `Renderer`: a ordem dos
 * passes e a seleção por cor. Também guarda as malhas, em memória e na GPU,
 * para reenviar se o contexto WebGL cair.
 */
import { buildAnatomy } from '~/utils/odontogram3d/anatomy'
import type { Anatomy, LayerKey, StructureFrame } from '~/utils/odontogram3d/anatomy'
import { buildBandMesh, buildBracketMesh, buildCrown, buildImplantMesh, buildToothMesh, DETAIL, specOf, toothSpec } from '~/utils/odontogram3d/teeth'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import { FACE_ORDER } from '~/utils/odontogram3d/faces'
import { meshKey, toothFromPickId } from '~/utils/odontogram3d/scene'
import type { ArchFrame, MeshRef } from '~/utils/odontogram3d/scene'
import type { Mat4 } from '~/utils/odontogram3d/math'
import type { OdontogramSurface } from '~/types/api'
import { isUpper } from '~/utils/odontogram'
import type { GpuMesh, Renderer } from '~/utils/odontogram3d/gl/renderer'

/** Geometria em memória e na GPU. Ossos entram por `setBone` (são gerados depois da primeira imagem). */
export class MeshStore {
  private geo = new Map<string, Mesh>()
  private gpu = new Map<string, GpuMesh>()
  /** Anatomia por tipo de dente (arcada e posição): 16 no máximo, gerada ao abrir a estrutura. */
  private anat = new Map<string, Anatomy>()

  constructor(private renderer: Renderer) {}

  private build(ref: MeshRef): Mesh | null {
    if (!('arch' in ref)) return null
    const spec = toothSpec(ref.arch, ref.pos)
    switch (ref.kind) {
      case 'tooth': return buildToothMesh(spec)
      case 'crown': return buildCrown(spec, DETAIL.arch)
      case 'implant': return buildImplantMesh(spec)
      case 'bracket': return buildBracketMesh(spec)
      default: return buildBandMesh(spec)
    }
  }

  /** Malha na GPU, criada sob demanda; `null` enquanto o osso não foi gerado. */
  get(ref: MeshRef): GpuMesh | null {
    const key = meshKey(ref)
    let g = this.gpu.get(key)
    if (g) return g
    let m = this.geo.get(key)
    if (!m) {
      const built = this.build(ref)
      if (!built) return null
      m = built
      this.geo.set(key, m)
    }
    g = this.renderer.mesh(m)
    this.gpu.set(key, g)
    return g
  }

  /** Camadas do dente em corte, geradas na primeira vez que o tipo do dente é aberto. */
  anatomy(tooth: number): Anatomy {
    const key = anatomyKey(tooth)
    let a = this.anat.get(key)
    if (!a) {
      a = buildAnatomy(specOf(tooth))
      this.anat.set(key, a)
    }
    return a
  }

  /** Malha de uma camada do dente na GPU. */
  layer(tooth: number, layer: LayerKey): GpuMesh {
    const key = `anat-${anatomyKey(tooth)}-${layer}`
    let g = this.gpu.get(key)
    if (!g) {
      g = this.renderer.mesh(this.anatomy(tooth).meshes[layer])
      this.gpu.set(key, g)
    }
    return g
  }

  setBone(kind: 'skull' | 'mandible', mesh: Mesh): void {
    this.geo.set(kind, mesh)
    const old = this.gpu.get(kind)
    if (old) this.renderer.dispose(old)
    this.gpu.delete(kind)
  }

  hasBone(kind: 'skull' | 'mandible'): boolean {
    return this.geo.has(kind)
  }

  /** Perdeu o contexto: descarta o que está na GPU, mantém a geometria. */
  dropGpu(): void {
    this.gpu.clear()
  }

  /** Troca o renderizador (contexto restaurado). */
  attach(renderer: Renderer): void {
    this.renderer = renderer
    this.gpu.clear()
  }

  dispose(): void {
    for (const g of this.gpu.values()) this.renderer.dispose(g)
    this.gpu.clear()
    this.geo.clear()
    this.anat.clear()
  }
}

/** Chave do tipo de dente: o 16 e o 26 têm a mesma anatomia (o espelho vem da matriz). */
function anatomyKey(tooth: number): string {
  return `${isUpper(tooth) ? 'upper' : 'lower'}${tooth % 10}`
}

/** Passes: opaco, depois (com mistura) o translúcido e o osso em raio-X. */
export function drawArchFrame(r: Renderer, frame: ArchFrame, store: MeshStore): void {
  for (const item of frame.opaque) {
    const mesh = store.get(item.mesh)
    if (mesh) r.drawSolid(mesh, item.model, item.material)
  }
  r.blend(true)
  for (const item of frame.translucent) {
    const mesh = store.get(item.mesh)
    if (mesh) r.drawSolid(mesh, item.model, item.material)
  }
  for (const item of frame.ghost) {
    const mesh = store.get(item.mesh)
    if (mesh) r.drawGhost(mesh, item.model, item.material)
  }
  r.blend(false)
}

export interface ArchPick {
  tooth: number
  surface: OdontogramSurface | null
}

/** Dente (e face) sob o ponto, em pixels CSS, ou null. O osso sólido esconde o que está atrás. */
export function pickArch(
  r: Renderer, frame: ArchFrame, store: MeshStore, x: number, y: number, size: { w: number, h: number }, viewProj: Mat4
): ArchPick | null {
  const hit = r.pick(x, y, size.w, size.h, viewProj, (draw) => {
    for (const item of frame.pick) {
      const mesh = store.get(item.mesh)
      if (mesh) draw(mesh, item.model, item.id, item.faces, item.crown, item.table)
    }
  })
  if (!hit.hit || hit.id === 0) return null
  const tooth = toothFromPickId(hit.id)
  if (tooth === null) return null
  return { tooth, surface: hit.face >= 0 ? FACE_ORDER[hit.face] ?? null : null }
}

/**
 * Estrutura do dente: camadas sólidas cortadas pelo plano, silhuetas das outras
 * quando há uma em destaque e, por último, as tampas do corte por stencil. Sem
 * stencil, as faces internas pintadas de cor chapada fazem as vezes da tampa.
 */
export function drawStructureFrame(r: Renderer, frame: StructureFrame, store: MeshStore, tooth: number): void {
  const fallback = frame.clip !== null && !r.stencil
  if (fallback) r.cull('none')
  for (const s of frame.solids) {
    r.drawSolid(store.layer(tooth, s.layer), frame.model, { ...s.material, clip: frame.clip ?? undefined })
  }
  if (fallback) r.cull('back')
  if (frame.ghosts.length) {
    r.blend(true)
    for (const layer of frame.ghosts) r.drawGhost(store.layer(tooth, layer), frame.model, frame.ghost)
    r.blend(false)
  }
  for (const c of frame.caps) r.drawCap([{ mesh: store.layer(tooth, c.layer), model: frame.model }], frame.quad.plane, frame.quad, c.style)
}

import { describe, expect, it } from 'vitest'
import { CAP_ORDER, buildStructureFrame } from '~/utils/odontogram3d/anatomy'
import type { AnatomyPalette, LayerKey, StructureFrame } from '~/utils/odontogram3d/anatomy'
import { MeshStore, drawStructureFrame } from '~/utils/odontogram3d/gl/draw'
import type { Renderer } from '~/utils/odontogram3d/gl/renderer'
import type { Palette } from '~/utils/odontogram3d/scene'

const pal: Palette = {
  canvas: [0.1, 0.1, 0.1], tooth: [0.9, 0.88, 0.8], root: [0.8, 0.7, 0.6], outline: [0.2, 0.2, 0.25],
  gold: [0.9, 0.7, 0.2], bone: [0.7, 0.65, 0.6], existing: [0.1, 0.4, 0.9], planned: [0.9, 0.2, 0.2]
}
const colors: AnatomyPalette = {
  enamel: [0.1, 0, 0], dentin: [0.2, 0, 0], pulp: [0.3, 0, 0], cementum: [0.4, 0, 0],
  ligament: [0.5, 0, 0], bone: [0.6, 0, 0], bonePore: [0.7, 0, 0], gum: [0.8, 0, 0]
}
const anatomy = { extent: { x: 7, z: 11, yBot: -20 }, centerY: -3.5, radius: 20 }

const frame = (over: { offset?: number, focus?: LayerKey | null } = {}): StructureFrame => buildStructureFrame({
  tooth: 36, anatomy, cut: { axis: 'md', offset: over.offset ?? 0 }, support: true, focus: over.focus ?? null,
  marks: [], palette: pal, colors
})

/** Renderizador falso: registra a ordem das chamadas; a malha de cada camada é o próprio nome. */
function run(f: StructureFrame, stencil: boolean) {
  const calls: string[] = []
  const clips: Array<readonly number[] | undefined> = []
  const renderer = {
    stencil,
    cull: (mode: string) => calls.push(`cull:${mode}`),
    blend: (on: boolean) => calls.push(`blend:${on}`),
    drawSolid: (mesh: string, _model: unknown, mat: { clip?: readonly number[] }) => {
      calls.push(`solid:${mesh}`)
      clips.push(mat.clip)
    },
    drawGhost: (mesh: string) => calls.push(`ghost:${mesh}`),
    drawCap: (meshes: Array<{ mesh: string }>) => calls.push(`cap:${meshes[0]!.mesh}`)
  } as unknown as Renderer
  const store = { layer: (_tooth: number, layer: string) => layer } as unknown as MeshStore
  drawStructureFrame(renderer, f, store, 36)
  return { calls, clips }
}

const solids = CAP_ORDER.map(k => `solid:${k}`)
const caps = CAP_ORDER.map(k => `cap:${k}`)

describe('drawStructureFrame', () => {
  it('com corte e stencil: camadas cortadas pelo plano e uma tampa por camada, de fora para dentro', () => {
    const { calls, clips } = run(frame(), true)
    expect(calls).toEqual([...solids, ...caps])
    expect(clips).toHaveLength(7)
    for (const clip of clips) expect(clip).toEqual([0, 0, 1, -0])
  })

  it('sem stencil, as faces internas fazem as vezes da tampa: sem descarte de faces só durante as camadas', () => {
    const { calls } = run(frame(), false)
    expect(calls).toEqual(['cull:none', ...solids, 'cull:back', ...caps])
  })

  it('sem corte não há clip, nem reserva, nem tampa, com ou sem stencil', () => {
    for (const stencil of [true, false]) {
      const { calls, clips } = run(frame({ offset: 100 }), stencil)
      expect(calls).toEqual(solids)
      expect(clips.every(c => c === undefined)).toBe(true)
    }
  })

  it('camada em destaque: ela sólida e inteira, depois as outras em silhueta com mistura', () => {
    const { calls, clips } = run(frame({ focus: 'pulp' }), false)
    expect(calls).toEqual([
      'solid:pulp', 'blend:true', ...CAP_ORDER.filter(k => k !== 'pulp').map(k => `ghost:${k}`), 'blend:false'
    ])
    expect(clips).toEqual([undefined])
  })
})

describe('MeshStore.anatomy', () => {
  it('é a mesma anatomia para o 16 e o 26, e outra para o 36', () => {
    const store = new MeshStore({} as Renderer)
    const a = store.anatomy(16)
    expect(store.anatomy(26)).toBe(a)
    expect(store.anatomy(36)).not.toBe(a)
    expect(Object.keys(a.meshes)).toHaveLength(7)
  })
})

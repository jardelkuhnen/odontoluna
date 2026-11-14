import { beforeAll, describe, expect, it } from 'vitest'
import {
  CAP_ORDER, DEPTH_MAX, LAYERS, SUPPORT_LAYERS, buildAnatomy, buildStructureFrame, cutDepth, cutExtent, cutOffset,
  cutQuad, defaultCut, hasNaturalStructure, isCutting, isRightSide, structureCenterY, structureModel, structureView
} from '~/utils/odontogram3d/anatomy'
import type { Anatomy, AnatomyPalette, LayerKey, StructureInput } from '~/utils/odontogram3d/anatomy'
import { fitDistance } from '~/utils/odontogram3d/camera'
import { DEG } from '~/utils/odontogram3d/math'
import { signedVolume } from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import type { Palette } from '~/utils/odontogram3d/scene'
import { toothSpec } from '~/utils/odontogram3d/teeth'
import type { Arch } from '~/utils/odontogram3d/teeth'
import type { OdontogramKind, OdontogramMark } from '~/types/api'
import { isClosed } from './helpers'

const KEYS: LayerKey[] = LAYERS.map(l => l.key)
const vol = (m: Mesh): number => signedVolume(m.positions, m.indices)

interface Box { min: number[], max: number[] }

function bbox(m: Mesh): Box {
  const min = [Infinity, Infinity, Infinity]
  const max = [-Infinity, -Infinity, -Infinity]
  for (let k = 0; k < m.positions.length; k += 3) {
    for (let j = 0; j < 3; j++) {
      min[j] = Math.min(min[j]!, m.positions[k + j]!)
      max[j] = Math.max(max[j]!, m.positions[k + j]!)
    }
  }
  return { min, max }
}

const union = (a: Box, b: Box): Box => ({ min: a.min.map((v, j) => Math.min(v, b.min[j]!)), max: a.max.map((v, j) => Math.max(v, b.max[j]!)) })
const within = (inner: Box, outer: Box): boolean => [0, 1, 2].every(j => inner.min[j]! >= outer.min[j]! - 1e-6 && inner.max[j]! <= outer.max[j]! + 1e-6)

/** Medido em cada camada dos 16 tipos (caracterização): vértices, triângulos e volume. Ordem de `LAYERS`. */
const GOLDEN: Array<[Arch, number, Array<[number, number, number]>]> = [
  ['upper', 1, [[1066, 2128, 266.7], [1572, 3136, 261.9], [1572, 3136, 34.3], [506, 1008, 190.0], [506, 1008, 252.0], [5720, 11436, 2409.0], [5768, 11532, 2444.2]]],
  ['upper', 2, [[1066, 2128, 154.5], [1572, 3136, 143.6], [1572, 3136, 23.1], [506, 1008, 121.6], [506, 1008, 172.0], [4716, 9428, 1876.2], [5036, 10068, 1941.9]]],
  ['upper', 3, [[1066, 2128, 281.4], [1572, 3136, 310.0], [1572, 3136, 38.1], [506, 1008, 260.1], [506, 1008, 343.0], [6864, 13724, 3123.9], [5760, 11516, 2423.2]]],
  ['upper', 4, [[1682, 3360, 299.0], [3032, 6048, 344.4], [2694, 5376, 57.3], [1350, 2688, 262.2], [1350, 2688, 360.2], [5892, 11780, 2582.6], [6044, 12084, 2450.0]]],
  ['upper', 5, [[1682, 3360, 286.2], [2188, 4368, 304.3], [2188, 4368, 48.9], [506, 1008, 212.8], [506, 1008, 282.4], [6044, 12084, 2607.8], [6048, 12092, 2405.1]]],
  ['upper', 6, [[1682, 3360, 569.6], [3538, 7056, 645.1], [3200, 6384, 132.7], [1856, 3696, 445.6], [1856, 3696, 583.5], [7188, 14372, 3631.5], [7410, 14816, 3462.8]]],
  ['upper', 7, [[1682, 3360, 476.8], [3538, 7056, 549.9], [3200, 6384, 117.0], [1856, 3696, 399.4], [1856, 3696, 523.3], [6616, 13228, 3152.4], [7130, 14256, 3231.0]]],
  ['upper', 8, [[1682, 3360, 375.3], [2526, 5040, 521.3], [2188, 4368, 86.7], [844, 1680, 414.6], [844, 1680, 506.4], [5974, 11944, 2617.0], [6906, 13808, 2966.7]]],
  ['lower', 1, [[1066, 2128, 118.7], [1572, 3136, 105.3], [1572, 3136, 23.7], [506, 1008, 96.1], [506, 1008, 141.4], [4352, 8700, 1603.2], [4804, 9604, 1720.6]]],
  ['lower', 2, [[1066, 2128, 148.1], [1572, 3136, 145.1], [1572, 3136, 22.9], [506, 1008, 128.6], [506, 1008, 183.3], [5118, 10232, 1972.7], [4902, 9800, 1882.9]]],
  ['lower', 3, [[1066, 2128, 264.4], [1572, 3136, 281.5], [1572, 3136, 35.5], [506, 1008, 235.9], [506, 1008, 312.9], [6198, 12392, 2719.4], [5662, 11320, 2251.3]]],
  ['lower', 4, [[1682, 3360, 246.5], [2188, 4368, 248.0], [2188, 4368, 38.5], [506, 1008, 174.6], [506, 1008, 237.0], [5654, 11304, 2398.4], [5666, 11328, 2255.9]]],
  ['lower', 5, [[1682, 3360, 254.4], [2188, 4368, 267.2], [2188, 4368, 40.3], [506, 1008, 192.0], [506, 1008, 258.8], [5894, 11784, 2597.0], [5772, 11540, 2351.8]]],
  ['lower', 6, [[1682, 3360, 601.5], [3032, 6048, 713.9], [2694, 5376, 140.1], [1350, 2688, 502.8], [1350, 2688, 642.9], [7566, 15128, 3893.4], [7550, 15096, 3534.8]]],
  ['lower', 7, [[1682, 3360, 494.2], [3032, 6048, 596.6], [2694, 5376, 121.8], [1350, 2688, 441.1], [1350, 2688, 567.5], [7090, 14176, 3414.7], [7440, 14876, 3334.4]]],
  ['lower', 8, [[1682, 3360, 440.3], [3032, 6048, 522.3], [2694, 5376, 111.0], [1350, 2688, 383.7], [1350, 2688, 488.2], [6012, 12020, 2776.9], [7032, 14060, 3176.2]]]
]

describe('buildAnatomy', () => {
  // Cada tipo é construído uma vez por execução (são os 16 sólidos mais caros dos testes).
  // Sem cache em nível de módulo: o teste de mutação troca o código no mesmo processo.
  const built = new Map<string, Anatomy>()
  beforeAll(() => {
    built.clear()
    for (const [arch, pos] of GOLDEN) built.set(`${arch}${pos}`, buildAnatomy(toothSpec(arch, pos)))
  }, 60_000)
  const anatomyOf = (arch: Arch, pos: number): Anatomy => built.get(`${arch}${pos}`)!

  it.each(GOLDEN)('%s %i: toda camada é malha fechada, com a geometria medida', (arch, pos, layers) => {
    const a = anatomyOf(arch, pos)
    expect(Object.keys(a.meshes).sort()).toEqual([...KEYS].sort())
    KEYS.forEach((key, i) => {
      const m = a.meshes[key]
      const [vertices, triangles, volume] = layers[i]!
      expect(isClosed(m), `${key} fechada`).toBe(true)
      expect(m.positions.length / 3, `${key} vértices`).toBe(vertices)
      expect(m.indices.length / 3, `${key} triângulos`).toBe(triangles)
      expect(vol(m), `${key} volume`).toBeCloseTo(volume, 0)
    })
  })

  it.each(GOLDEN)('%s %i: a caixa de cada camada interna fica dentro da externa', (arch, pos) => {
    const { meshes } = anatomyOf(arch, pos)
    const enamel = bbox(meshes.enamel)
    const cementum = bbox(meshes.cementum)
    const dentin = bbox(meshes.dentin)
    expect(within(bbox(meshes.pulp), dentin), 'polpa na dentina').toBe(true)
    expect(within(dentin, union(enamel, cementum)), 'dentina no esmalte mais cemento').toBe(true)
    expect(within(cementum, bbox(meshes.ligament)), 'cemento no ligamento').toBe(true)
  })

  it.each(GOLDEN)('%s %i: medidas de enquadramento', (arch, pos) => {
    const spec = toothSpec(arch, pos)
    const a = anatomyOf(arch, pos)
    const maxLen = Math.max(...spec.roots.map(r => r.len))
    expect(a.centerY).toBeCloseTo((spec.CH - maxLen) / 2, 10)
    expect(a.radius).toBeCloseTo((spec.CH + maxLen) / 2 + 4.5, 10)
    expect(a.extent.x).toBeCloseTo(spec.MD / 2 + 2.3, 10)
    expect(a.extent.z).toBeCloseTo(spec.BL / 2 + 2.5 + 1.7, 10)
    expect(a.extent.yBot).toBeCloseTo(-(maxLen + 3.4), 10)
  })

  it('o osso e a gengiva cobrem o dente: o fundo do osso passa do ápice', () => {
    const a = anatomyOf('upper', 6)
    expect(bbox(a.meshes.bone).min[1]).toBeLessThan(bbox(a.meshes.cementum).min[1]!)
  })
})

describe('camadas', () => {
  it('são sete, com nome e texto em pt-BR, e cada uma tem tampa', () => {
    expect(KEYS).toEqual(['enamel', 'dentin', 'pulp', 'cementum', 'ligament', 'bone', 'gum'])
    for (const l of LAYERS) {
      expect(l.label.length).toBeGreaterThan(3)
      expect(l.text.endsWith('.')).toBe(true)
    }
    expect([...CAP_ORDER].sort()).toEqual([...KEYS].sort())
  })

  it('as tampas vão de fora para dentro e o suporte vem primeiro', () => {
    expect(CAP_ORDER.slice(0, 3)).toEqual(SUPPORT_LAYERS)
    expect(CAP_ORDER.at(-1)).toBe('pulp')
    expect(CAP_ORDER.indexOf('dentin')).toBeGreaterThan(CAP_ORDER.indexOf('enamel'))
  })
})

describe('defaultCut', () => {
  // Molares: mésio-distal; nos superiores, pela média das raízes vestibulares (z > 0). Demais: vestíbulo-lingual.
  it.each([
    [11, 'vl', 0], [12, 'vl', 0], [13, 'vl', 0], [14, 'vl', 0], [15, 'vl', 0],
    [16, 'md', 2.45], [17, 'md', 2.25], [18, 'md', 0],
    [21, 'vl', 0], [24, 'vl', 0], [26, 'md', 2.45], [27, 'md', 2.25], [28, 'md', 0],
    [31, 'vl', 0], [33, 'vl', 0], [35, 'vl', 0], [36, 'md', 0], [37, 'md', 0], [38, 'md', 0],
    [41, 'vl', 0], [44, 'vl', 0], [46, 'md', 0], [47, 'md', 0], [48, 'md', 0]
  ] as const)('dente %i: %s a %f mm', (tooth, axis, offset) => {
    const cut = defaultCut(tooth)
    expect(cut.axis).toBe(axis)
    expect(cut.offset).toBeCloseTo(offset, 10)
  })

  it('nos superiores o plano passa pelas raízes vestibulares', () => {
    for (const tooth of [16, 17]) {
      const buccal = toothSpec('upper', tooth % 10).roots.filter(r => r.z > 0)
      expect(buccal).toHaveLength(2)
      expect(defaultCut(tooth).offset).toBeGreaterThanOrEqual(Math.min(...buccal.map(r => r.z)))
      expect(defaultCut(tooth).offset).toBeLessThanOrEqual(Math.max(...buccal.map(r => r.z)))
    }
  })
})

describe('controle de profundidade', () => {
  it('0% não corta, 50% passa pelo meio e 90% entra mais fundo', () => {
    expect(cutOffset(0, 10)).toBe(10)
    expect(cutOffset(50, 10)).toBe(0)
    expect(cutOffset(90, 10)).toBeCloseTo(-8, 10)
  })

  it('cutDepth é o inverso de cutOffset, arredondado e limitado a 0–90', () => {
    for (const depth of [0, 1, 25, 50, 73, 90]) expect(cutDepth(cutOffset(depth, 8.4), 8.4)).toBe(depth)
    expect(cutDepth(100, 10)).toBe(0)
    expect(cutDepth(-100, 10)).toBe(DEPTH_MAX)
    expect(cutDepth(2.45, 8)).toBe(35)
  })

  it('só corta quando o plano entra no dente, com folga de 0,05 mm', () => {
    expect(isCutting(9.94, 10)).toBe(true)
    expect(isCutting(9.95, 10)).toBe(false)
    expect(isCutting(10, 10)).toBe(false)
    expect(isCutting(0, 10)).toBe(true)
    expect(isCutting(-3, 10)).toBe(true)
  })

  it('a extensão vem de Z no corte mésio-distal e de X no vestíbulo-lingual, mais 0,6 mm', () => {
    const anatomy = { extent: { x: 7, z: 11, yBot: -20 } }
    expect(cutExtent(anatomy, 'md')).toBeCloseTo(11.6, 10)
    expect(cutExtent(anatomy, 'vl')).toBeCloseTo(7.6, 10)
  })
})

describe('cutQuad', () => {
  it('mésio-distal: normal em Z, eixos X e Y, plano z = deslocamento', () => {
    const q = cutQuad('md', 2, 5, 10)
    expect(q.plane).toEqual([0, 0, 1, -2])
    expect(q.u).toEqual([1, 0, 0])
    expect(q.v).toEqual([0, 1, 0])
    expect(Array.from(q.vertices)).toEqual([
      -10, -5, 2, 10, -5, 2, 10, 15, 2,
      -10, -5, 2, 10, 15, 2, -10, 15, 2
    ])
  })

  it('vestíbulo-lingual: normal em X, eixos Z e Y, plano x = deslocamento', () => {
    const q = cutQuad('vl', -1.5, 0, 4)
    expect(q.plane).toEqual([1, 0, 0, 1.5])
    expect(q.u).toEqual([0, 0, 1])
    expect(q.v).toEqual([0, 1, 0])
    expect(Array.from(q.vertices)).toEqual([
      -1.5, -4, -4, -1.5, -4, 4, -1.5, 4, 4,
      -1.5, -4, -4, -1.5, 4, 4, -1.5, 4, -4
    ])
  })

  it('todos os vértices ficam no plano', () => {
    for (const axis of ['md', 'vl'] as const) {
      const q = cutQuad(axis, 3.3, -7, 20)
      for (let k = 0; k < q.vertices.length; k += 3) {
        const d = q.vertices[k]! * q.plane[0] + q.vertices[k + 1]! * q.plane[1] + q.vertices[k + 2]! * q.plane[2] + q.plane[3]
        expect(d).toBeCloseTo(0, 4)
      }
    }
  })
})

describe('posição do dente na vista', () => {
  it('lado direito: quadrantes 1, 4, 5 e 8', () => {
    for (const t of [11, 18, 41, 48, 51, 81]) expect(isRightSide(t), String(t)).toBe(true)
    for (const t of [21, 28, 31, 38, 61, 71]) expect(isRightSide(t), String(t)).toBe(false)
  })

  it('o modelo espelha X no lado direito e vira os superiores de cabeça para baixo', () => {
    const scale = (t: number) => [structureModel(t)[0], structureModel(t)[5], structureModel(t)[10]]
    expect(scale(11)).toEqual([-1, -1, 1])
    expect(scale(21)).toEqual([1, -1, 1])
    expect(scale(31)).toEqual([1, 1, 1])
    expect(scale(41)).toEqual([-1, 1, 1])
  })

  it('o centro sobe nos inferiores e desce nos superiores', () => {
    expect(structureCenterY(36, { centerY: -3.5 })).toBe(-3.5)
    expect(structureCenterY(16, { centerY: -3.5 })).toBe(3.5)
  })

  it('a câmera mira o centro; o ângulo depende do corte', () => {
    const size = { w: 800, h: 500 }
    const md = structureView('md', 4, 20, size)
    const vl = structureView('vl', 4, 20, size)
    expect(md.target).toEqual([0, 4, 0])
    expect(md.yaw).toBeCloseTo(18 * DEG, 10)
    expect(vl.yaw).toBeCloseTo(72 * DEG, 10)
    expect(md.pitch).toBeCloseTo(5 * DEG, 10)
    expect(md.dist).toBeCloseTo(fitDistance(16, size), 10)
  })
})

describe('hasNaturalStructure', () => {
  const mark = (tooth: number, kind: OdontogramKind): OdontogramMark => ({
    id: `${tooth}-${kind}`, tooth, kind, status: 'existing', surface: null, created_at: '', updated_at: ''
  })

  it('dente ausente ou com implante não abre a estrutura', () => {
    expect(hasNaturalStructure([mark(16, 'absent')], 16)).toBe(false)
    expect(hasNaturalStructure([mark(16, 'implant')], 16)).toBe(false)
  })

  it('dente natural, com coroa, extração indicada ou marcação de face abre', () => {
    expect(hasNaturalStructure([], 16)).toBe(true)
    expect(hasNaturalStructure([mark(16, 'crown')], 16)).toBe(true)
    expect(hasNaturalStructure([mark(16, 'extraction_indicated')], 16)).toBe(true)
    expect(hasNaturalStructure([mark(16, 'cavity')], 16)).toBe(true)
  })

  it('só vale o estado do próprio dente', () => {
    expect(hasNaturalStructure([mark(26, 'absent')], 16)).toBe(true)
  })
})

describe('buildStructureFrame', () => {
  const pal: Palette = {
    canvas: [0.1, 0.1, 0.1], tooth: [0.9, 0.88, 0.8], root: [0.8, 0.7, 0.6], outline: [0.2, 0.2, 0.25],
    gold: [0.9, 0.7, 0.2], bone: [0.7, 0.65, 0.6], existing: [0.1, 0.4, 0.9], planned: [0.9, 0.2, 0.2]
  }
  const colors: AnatomyPalette = {
    enamel: [0.1, 0, 0], dentin: [0.2, 0, 0], pulp: [0.3, 0, 0], cementum: [0.4, 0, 0],
    ligament: [0.5, 0, 0], bone: [0.6, 0, 0], bonePore: [0.7, 0, 0], gum: [0.8, 0, 0]
  }
  const anatomy = { extent: { x: 7, z: 11, yBot: -20 }, centerY: -3.5, radius: 20 }
  const input = (over: Partial<StructureInput> = {}): StructureInput => ({
    tooth: 36, anatomy, cut: { axis: 'md', offset: 0 }, support: true, focus: null, marks: [], palette: pal, colors, ...over
  })
  const layersOf = (f: ReturnType<typeof buildStructureFrame>) => f.solids.map(s => s.layer)

  it('com corte: sete camadas de fora para dentro, cada uma com clip e tampa', () => {
    const f = buildStructureFrame(input())
    expect(layersOf(f)).toEqual([...CAP_ORDER])
    expect(f.caps.map(c => c.layer)).toEqual([...CAP_ORDER])
    expect(f.clip).toEqual([0, 0, 1, -0])
    expect(f.ghosts).toEqual([])
    expect(f.model).toEqual(structureModel(36))
  })

  it('a tampa usa a cor anatômica da camada; só o osso tem textura de poros', () => {
    const f = buildStructureFrame(input())
    for (const c of f.caps) {
      expect(c.style.color).toEqual(colors[c.layer])
      expect(c.style.colorB).toEqual(colors.bonePore)
      expect(c.style.texture).toBe(c.layer === 'bone')
      expect(c.style.shade).toBe(0.97)
    }
  })

  it('por fora, esmalte e cemento têm a cor do dente da arcada; o resto, a anatômica', () => {
    const f = buildStructureFrame(input())
    const mat = (k: LayerKey) => f.solids.find(s => s.layer === k)!.material
    expect(mat('enamel').color).toEqual(pal.tooth)
    expect(mat('enamel').tooth).toBe(true)
    expect(mat('enamel').color2).toEqual(pal.tooth)
    expect(mat('enamel').spec).toBe(0.22)
    expect(mat('cementum').color).toEqual(pal.root)
    for (const k of ['dentin', 'pulp', 'ligament', 'bone', 'gum'] as const) expect(mat(k).color).toEqual(colors[k])
    expect(mat('dentin').tooth).toBeUndefined()
    expect(mat('dentin').rim).toEqual(pal.outline)
  })

  it('esmalte leva as marcações das faces e o tingimento da coroa', () => {
    const marks: OdontogramMark[] = [
      { id: 'a', tooth: 36, kind: 'cavity', status: 'planned', surface: 'occlusal', created_at: '', updated_at: '' },
      { id: 'b', tooth: 36, kind: 'crown', status: 'existing', surface: null, created_at: '', updated_at: '' }
    ]
    const enamel = buildStructureFrame(input({ marks })).solids[4]!.material
    expect(enamel.faces?.[0]).toBeCloseTo(pal.planned[0], 5)
    expect(enamel.faces?.[3]).toBe(2)
    expect(enamel.tint?.[3]).toBeCloseTo(0.42, 5)
  })

  it('sem o suporte, ligamento, osso e gengiva somem das camadas e das tampas', () => {
    const f = buildStructureFrame(input({ support: false }))
    expect(layersOf(f)).toEqual(['cementum', 'enamel', 'dentin', 'pulp'])
    expect(f.caps.map(c => c.layer)).toEqual(['cementum', 'enamel', 'dentin', 'pulp'])
  })

  it('com o plano fora do dente não há clip nem tampa', () => {
    const f = buildStructureFrame(input({ cut: { axis: 'md', offset: cutExtent(anatomy, 'md') } }))
    expect(f.clip).toBeNull()
    expect(f.caps).toEqual([])
    expect(layersOf(f)).toEqual([...CAP_ORDER])
  })

  it('o plano do corte e o quadrilátero acompanham o eixo e o deslocamento', () => {
    const f = buildStructureFrame(input({ cut: { axis: 'vl', offset: 1.5 } }))
    expect(f.clip).toEqual([1, 0, 0, -1.5])
    expect(f.quad.plane).toEqual(f.clip)
    expect(f.quad.vertices[0]).toBeCloseTo(1.5, 5)
    // Tamanho 1,6 vez o raio, centrado na altura do dente.
    expect(f.quad.vertices[2]).toBeCloseTo(-32, 5)
    expect(f.quad.vertices[1]).toBeCloseTo(-3.5 - 32, 5)
  })

  it('nos superiores o centro do quadrilátero acompanha o dente de cabeça para baixo', () => {
    const f = buildStructureFrame(input({ tooth: 16 }))
    expect(f.quad.vertices[1]).toBeCloseTo(3.5 - 32, 5)
  })

  it('camada em destaque: só ela é sólida, sem clip nem tampas, e o resto vira silhueta', () => {
    const f = buildStructureFrame(input({ focus: 'dentin' }))
    expect(layersOf(f)).toEqual(['dentin'])
    expect(f.solids[0]!.material.color).toEqual(colors.dentin)
    expect(f.solids[0]!.material.rimK).toBe(0.45)
    expect(f.clip).toBeNull()
    expect(f.caps).toEqual([])
    expect(f.ghosts).toEqual(CAP_ORDER.filter(k => k !== 'dentin'))
    expect(f.ghost.color).toEqual(pal.outline)
  })

  it('em destaque, esmalte e cemento aparecem na cor anatômica, menos o esmalte (cor do dente)', () => {
    expect(buildStructureFrame(input({ focus: 'enamel' })).solids[0]!.material.color).toEqual(pal.tooth)
    expect(buildStructureFrame(input({ focus: 'cementum' })).solids[0]!.material.color).toEqual(colors.cementum)
  })

  it('em destaque, sem o suporte a silhueta também o omite; destacar o suporte o mostra mesmo assim', () => {
    expect(buildStructureFrame(input({ focus: 'pulp', support: false })).ghosts).toEqual(['cementum', 'enamel', 'dentin'])
    const f = buildStructureFrame(input({ focus: 'bone', support: false }))
    expect(layersOf(f)).toEqual(['bone'])
    expect(f.ghosts).toEqual(['cementum', 'enamel', 'dentin', 'pulp'])
  })

  it('recusa dente fora dos 32 permanentes', () => {
    expect(() => buildStructureFrame(input({ tooth: 55 }))).toThrow(new RangeError('Dente sem vista 3D: 55'))
  })
})

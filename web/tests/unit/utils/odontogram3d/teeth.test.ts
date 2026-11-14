import { describe, expect, it, vi } from 'vitest'
import {
  DETAIL, POSTERIOR_PROFILE, TOOTH_SPECS, anteriorCrown, buildBandMesh, buildBracketMesh, buildCrown,
  buildImplantMesh, buildRootTube, buildRootsMesh, buildToothMesh, buildTrunk, crownRadiusAt, isPosterior,
  occlusalHeight, posteriorCrown, rootAxis, specOf, toothSpec
} from '~/utils/odontogram3d/teeth'
import type { Arch, PosteriorSpec } from '~/utils/odontogram3d/teeth'
import { signedVolume } from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import { isClosed } from './helpers'

// A malha dos 32 dentes e a dos ossos levam mais de 5 s com o código instrumentado
// do Stryker e a CPU disputada; o teste de mutação não pode falhar na rodada inicial.
vi.setConfig({ testTimeout: 30_000 })

const vol = (m: Mesh): number => signedVolume(m.positions, m.indices)

function bbox(m: Mesh): { min: number[], max: number[] } {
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

/** Valores medidos na malha de arcada de cada um dos 16 tipos (caracterização). */
const GOLDEN: Array<[Arch, number, number, number, number, number, number, number]> = [
  // arco, posição, vértices, triângulos, volume da coroa, volume das raízes, y mínimo, y máximo
  ['upper', 1, 416, 824, 263.6, 184.1, -13, 10.55],
  ['upper', 2, 416, 824, 152.7, 117.7, -13, 9.35],
  ['upper', 3, 416, 824, 277.8, 251.9, -17, 10.65],
  ['upper', 4, 760, 1504, 295.7, 251.8, -13.6, 8.34],
  ['upper', 5, 546, 1084, 283, 206.1, -14, 8.14],
  ['upper', 6, 888, 1756, 565.6, 427.9, -13.2, 7.46],
  ['upper', 7, 888, 1756, 473.5, 383.3, -12.2, 6.93],
  ['upper', 8, 632, 1252, 372.2, 397.7, -11, 6.42],
  ['lower', 1, 416, 824, 117.4, 93.1, -12.5, 9.25],
  ['lower', 2, 416, 824, 146.5, 124.5, -14, 9.65],
  ['lower', 3, 416, 824, 261.1, 228.5, -16, 11.25],
  ['lower', 4, 546, 1084, 243.8, 169.1, -14, 8.37],
  ['lower', 5, 546, 1084, 251.6, 186, -14.5, 7.84],
  ['lower', 6, 760, 1504, 596, 483.3, -14, 7.64],
  ['lower', 7, 760, 1504, 490.7, 423.9, -13, 6.92],
  ['lower', 8, 760, 1504, 437.2, 368.3, -11, 6.72]
]

describe('TOOTH_SPECS e especificações', () => {
  it('tem 8 dentes por arcada', () => {
    expect(TOOTH_SPECS.upper).toHaveLength(8)
    expect(TOOTH_SPECS.lower).toHaveLength(8)
  })

  it.each([[1, 'incisor'], [2, 'incisor'], [3, 'canine'], [4, 'premolar'], [5, 'premolar'], [6, 'molar'], [7, 'molar'], [8, 'molar']])(
    'a posição %i é %s nas duas arcadas', (pos: number, cls: string) => {
      expect(toothSpec('upper', pos).cls).toBe(cls)
      expect(toothSpec('lower', pos).cls).toBe(cls)
    })

  it('rejeita posição fora de 1 a 8', () => {
    for (const pos of [0, 9, -1, 1.5]) expect(() => toothSpec('upper', pos)).toThrow()
  })

  it('specOf usa o número FDI', () => {
    expect(specOf(11)).toBe(toothSpec('upper', 1))
    expect(specOf(28)).toBe(toothSpec('upper', 8))
    expect(specOf(36)).toBe(toothSpec('lower', 6))
    expect(specOf(45)).toBe(toothSpec('lower', 5))
  })

  it('isPosterior distingue anteriores de posteriores', () => {
    expect(isPosterior(specOf(11))).toBe(false)
    expect(isPosterior(specOf(13))).toBe(false)
    expect(isPosterior(specOf(14))).toBe(true)
    expect(isPosterior(specOf(46))).toBe(true)
  })

  it('posteriores têm cúspides; só multirradiculares têm tronco', () => {
    for (const arch of ['upper', 'lower'] as const) {
      for (const spec of TOOTH_SPECS[arch]) {
        if (!isPosterior(spec)) continue
        expect(spec.cusps.length).toBeGreaterThanOrEqual(2)
        expect(spec.trunk !== undefined).toBe(spec.roots.length > 1 || spec.cls === 'molar')
      }
    }
  })

  it('o colo é menor que a largura máxima da coroa', () => {
    for (const arch of ['upper', 'lower'] as const) {
      for (const spec of TOOTH_SPECS[arch]) {
        expect(spec.cMD).toBeLessThan(spec.MD)
      }
    }
  })
})

describe('malhas dos 16 tipos de dente', () => {
  it.each(GOLDEN)('%s %i: contagens, volumes e altura', (arch, pos, verts, tris, crownVol, rootVol, yMin, yMax) => {
    const spec = toothSpec(arch as Arch, pos as number)
    const tooth = buildToothMesh(spec)
    expect(tooth.positions.length / 3).toBe(verts)
    expect(tooth.indices.length / 3).toBe(tris)
    expect(Math.abs(vol(buildCrown(spec, DETAIL.arch)) - (crownVol as number))).toBeLessThan(0.15)
    expect(Math.abs(vol(buildRootsMesh(spec, DETAIL.arch)) - (rootVol as number))).toBeLessThan(0.15)
    const { min, max } = bbox(tooth)
    expect(Math.abs(min[1]! - (yMin as number))).toBeLessThan(0.02)
    expect(Math.abs(max[1]! - (yMax as number))).toBeLessThan(0.02)
  })

  it('coroa e raízes são fechadas, com volume positivo, nos dois níveis de detalhe', () => {
    for (const d of [DETAIL.arch, DETAIL.close]) {
      for (const arch of ['upper', 'lower'] as const) {
        for (const spec of TOOTH_SPECS[arch]) {
          const crown = buildCrown(spec, d)
          const roots = buildRootsMesh(spec, d)
          expect(isClosed(crown)).toBe(true)
          expect(isClosed(roots)).toBe(true)
          expect(vol(crown)).toBeGreaterThan(0)
          expect(vol(roots)).toBeGreaterThan(0)
        }
      }
    }
  })

  it('as normais são unitárias', () => {
    const m = buildToothMesh(specOf(16))
    for (let k = 0; k < m.normals.length; k += 3) {
      expect(Math.hypot(m.normals[k]!, m.normals[k + 1]!, m.normals[k + 2]!)).toBeCloseTo(1, 4)
    }
  })

  it('o detalhe de perto tem mais triângulos que o da arcada', () => {
    const spec = specOf(16)
    expect(buildToothMesh(spec, DETAIL.close).indices.length).toBeGreaterThan(buildToothMesh(spec, DETAIL.arch).indices.length * 2)
  })

  it('a coroa começa no colo e sobe até perto da altura prevista', () => {
    for (const arch of ['upper', 'lower'] as const) {
      for (const spec of TOOTH_SPECS[arch]) {
        const { min, max } = bbox(buildCrown(spec, DETAIL.arch))
        expect(min[1]).toBeCloseTo(0, 5)
        expect(max[1]).toBeGreaterThan(spec.CH * 0.95)
        expect(max[1]).toBeLessThan(spec.CH * 1.1)
      }
    }
  })

  it('a largura da coroa respeita a medida mésio-distal', () => {
    for (const arch of ['upper', 'lower'] as const) {
      for (const spec of TOOTH_SPECS[arch]) {
        const { min, max } = bbox(buildCrown(spec, DETAIL.arch))
        expect(max[0]! - min[0]!).toBeGreaterThan(spec.MD * 0.9)
        expect(max[0]! - min[0]!).toBeLessThan(spec.MD * 1.05)
      }
    }
  })

  it('o núcleo (inset) é menor que a coroa inteira, nos dois tipos', () => {
    const molar = specOf(16) as PosteriorSpec
    expect(vol(posteriorCrown(molar, DETAIL.arch, 1))).toBeLessThan(vol(posteriorCrown(molar, DETAIL.arch)))
    const incisor = specOf(11)
    if (incisor.cls === 'canine') throw new Error('inesperado')
    expect(vol(buildCrown(incisor, DETAIL.arch, 1))).toBeLessThan(vol(buildCrown(incisor, DETAIL.arch)))
  })

  it('o incisivo fica mais fino na borda incisal que no colo, o canino termina em ponta', () => {
    const incisor = specOf(11)
    if (isPosterior(incisor) || incisor.cls !== 'incisor') throw new Error('inesperado')
    const m = anteriorCrown(incisor, DETAIL.arch)
    const depthAt = (y0: number, y1: number): number => {
      let lo = Infinity
      let hi = -Infinity
      for (let k = 0; k < m.positions.length; k += 3) {
        const y = m.positions[k + 1]!
        if (y >= y0 && y <= y1) {
          lo = Math.min(lo, m.positions[k + 2]!)
          hi = Math.max(hi, m.positions[k + 2]!)
        }
      }
      return hi - lo
    }
    expect(depthAt(incisor.CH * 0.95, incisor.CH * 1.1)).toBeLessThan(depthAt(0, incisor.CH * 0.1))
  })
})

describe('occlusalHeight', () => {
  const molar = specOf(16) as PosteriorSpec

  it('a cúspide é mais alta que a fossa central', () => {
    const c = molar.cusps[0]!
    expect(occlusalHeight(molar, c.p * 1.2, c.q * 1.22)).toBeGreaterThan(occlusalHeight(molar, 0, 0))
  })

  it('longe das cúspides volta à base da mesa', () => {
    expect(occlusalHeight(molar, 6, 6)).toBeCloseTo(0.74, 3)
    expect(occlusalHeight(specOf(14) as PosteriorSpec, 6, 6)).toBeCloseTo(0.68, 3)
  })

  it('a altura fica entre 0,5 e 1,2 da coroa em toda a mesa', () => {
    for (const arch of ['upper', 'lower'] as const) {
      for (const spec of TOOTH_SPECS[arch]) {
        if (!isPosterior(spec)) continue
        for (let p = -1; p <= 1; p += 0.25) {
          for (let q = -1; q <= 1; q += 0.25) {
            const h = occlusalHeight(spec, p, q)
            expect(h).toBeGreaterThan(0.5)
            expect(h).toBeLessThan(1.2)
          }
        }
      }
    }
  })

  it('o pré-molar tem fossa menos funda que o molar (parâmetros por tipo)', () => {
    expect(POSTERIOR_PROFILE.molar.kA).toBeGreaterThan(POSTERIOR_PROFILE.premolar.kA)
    expect(POSTERIOR_PROFILE.molar.kB).toBeGreaterThan(POSTERIOR_PROFILE.premolar.kB)
  })
})

describe('raízes', () => {
  const molar = specOf(16)
  const root = molar.roots[0]!

  it('rootAxis: topo em yTop e ápice a len abaixo do colo', () => {
    const top = rootAxis(root, 0, 3)
    expect(top).toEqual([root.x, 3, root.z])
    const apex = rootAxis(root, 1, 3)
    expect(apex[1]).toBeCloseTo(-root.len, 6)
    expect(apex[0]).toBeCloseTo(root.x + root.sx + root.bx, 6)
    expect(apex[2]).toBeCloseTo(root.z + root.sz + root.bz, 6)
  })

  it('tubo da raiz: fechado, e o canal é mais fino que a raiz', () => {
    const tube = buildRootTube(root, DETAIL.arch)
    const canal = buildRootTube(root, DETAIL.arch, { canal: true })
    expect(isClosed(tube)).toBe(true)
    expect(isClosed(canal)).toBe(true)
    expect(vol(canal)).toBeGreaterThan(0)
    expect(vol(canal)).toBeLessThan(vol(tube) / 3)
  })

  it('canalScale escala o raio do canal: o volume vai com o quadrado', () => {
    const one = vol(buildRootTube(root, DETAIL.arch, { canal: true }))
    const two = vol(buildRootTube(root, DETAIL.arch, { canal: true, canalScale: 2 }))
    expect(two / one).toBeGreaterThan(3.6)
    expect(two / one).toBeLessThan(4.4)
  })

  it('raiz achatada (rb > 1,5 ra) tem o canal alargado em 1,7 só em Z', () => {
    const straight = { ...root, x: 0, z: 0, sx: 0, sz: 0, bx: 0, bz: 0, ra: 1 }
    const width = (m: Mesh, j: number): number => {
      let lo = Infinity
      let hi = -Infinity
      for (let k = 0; k < m.positions.length; k += 3) {
        lo = Math.min(lo, m.positions[k + j]!)
        hi = Math.max(hi, m.positions[k + j]!)
      }
      return hi - lo
    }
    const round = buildRootTube({ ...straight, rb: 1.5 }, DETAIL.arch, { canal: true })
    const flat = buildRootTube({ ...straight, rb: 1.6 }, DETAIL.arch, { canal: true })
    expect(width(flat, 0)).toBeCloseTo(width(round, 0), 6)
    expect(width(flat, 2) / width(round, 2)).toBeCloseTo(1.7, 2)
  })

  it('grow positivo engorda e negativo afina o tubo', () => {
    const base = vol(buildRootTube(root, DETAIL.arch))
    expect(vol(buildRootTube(root, DETAIL.arch, { grow: 0.3 }))).toBeGreaterThan(base)
    expect(vol(buildRootTube(root, DETAIL.arch, { grow: -0.3 }))).toBeLessThan(base)
  })

  it('w0 e w1 recortam o trecho do eixo', () => {
    const full = bbox(buildRootTube(root, DETAIL.close))
    const part = bbox(buildRootTube(root, DETAIL.close, { w0: 0.4, w1: 0.8 }))
    expect(part.max[1]!).toBeLessThan(full.max[1]!)
    expect(part.min[1]!).toBeGreaterThan(full.min[1]!)
  })

  it('o topo dos unirradiculares sobe 0,25 mm acima do colo; o dos multirradiculares nasce abaixo', () => {
    expect(bbox(buildRootTube(specOf(11).roots[0]!, DETAIL.arch)).max[1]).toBeCloseTo(0.25, 5)
    expect(bbox(buildRootTube(root, DETAIL.arch)).max[1]).toBeCloseTo(-(root.start ?? 0), 5)
    expect(bbox(buildRootTube(root, DETAIL.arch, { yTop: 1 })).max[1]).toBeCloseTo(1, 5)
  })

  it('o tronco é fechado e vai do colo até a furca', () => {
    const spec = specOf(16) as PosteriorSpec & { trunk: number }
    const trunk = buildTrunk(spec, DETAIL.arch)
    expect(isClosed(trunk)).toBe(true)
    const { min, max } = bbox(trunk)
    expect(max[1]).toBeCloseTo(0.25, 5)
    expect(min[1]).toBeCloseTo(-spec.trunk, 5)
    expect(vol(buildTrunk(spec, DETAIL.arch, 0.4))).toBeGreaterThan(vol(trunk))
  })

  it('o conjunto de raízes inclui o tronco, exceto no canal', () => {
    const spec = specOf(16)
    const withTrunk = buildRootsMesh(spec, DETAIL.arch)
    const canals = buildRootsMesh(spec, DETAIL.arch, { canal: true })
    const tubes = spec.roots.length * DETAIL.arch.rootRings
    expect(withTrunk.indices.length).toBeGreaterThan(canals.indices.length)
    expect(canals.positions.length / 3).toBe(spec.roots.length * (DETAIL.arch.rootRings * DETAIL.arch.rootSeg + 2))
    expect(tubes).toBeGreaterThan(0)
  })

  it('dente sem tronco tem só os tubos', () => {
    const spec = specOf(11)
    const m = buildRootsMesh(spec, DETAIL.arch)
    expect(m.positions.length / 3).toBe(DETAIL.arch.rootRings * DETAIL.arch.rootSeg + 2)
  })
})

describe('peças das marcações', () => {
  it('implante: malha fechada, descendo abaixo do colo', () => {
    const m = buildImplantMesh(specOf(36))
    expect(isClosed(m)).toBe(true)
    expect(vol(m)).toBeGreaterThan(0)
    const { min, max } = bbox(m)
    expect(min[1]!).toBeLessThan(-8)
    expect(max[1]!).toBeCloseTo(specOf(36).CH * 0.55, 5)
  })

  it('implante nunca passa do comprimento da raiz', () => {
    for (const arch of ['upper', 'lower'] as const) {
      for (const spec of TOOTH_SPECS[arch]) {
        expect(bbox(buildImplantMesh(spec)).min[1]!).toBeGreaterThan(-spec.roots[0]!.len - 1.5 - 1)
      }
    }
  })

  it('bráquete: fica na face vestibular, a meia altura', () => {
    const spec = specOf(11)
    const { min, max } = bbox(buildBracketMesh(spec))
    expect((min[1]! + max[1]!) / 2).toBeCloseTo(spec.CH * 0.52, 1)
    expect(min[2]!).toBeGreaterThan(0)
    expect(max[0]! - min[0]!).toBeGreaterThan(2)
    expect(max[0]! - min[0]!).toBeLessThan(5)
  })

  it('bráquete nos posteriores usa a vestibular da coroa', () => {
    const spec = specOf(16)
    expect(bbox(buildBracketMesh(spec)).max[2]!).toBeGreaterThan(spec.BL / 2 * 0.97)
  })

  it('banda: anel acima do colo, mais largo que a coroa naquela altura', () => {
    for (const tooth of [11, 13, 14, 16, 36]) {
      const spec = specOf(tooth)
      const m = buildBandMesh(spec)
      expect(isClosed(m)).toBe(true)
      const { min, max } = bbox(m)
      expect(min[1]).toBeCloseTo(spec.CH * 0.30 - 0.05, 5)
      expect(max[1]).toBeCloseTo(spec.CH * 0.62 + 0.05, 5)
    }
  })

  it('crownRadiusAt: acha o contorno da coroa na altura e direção pedidas', () => {
    const spec = specOf(16)
    const crown = buildCrown(spec, { ...DETAIL.arch, seg: 40 })
    const y = spec.CH * 0.4
    const east = crownRadiusAt(spec, crown, y, 0)
    const north = crownRadiusAt(spec, crown, y, Math.PI / 2)
    expect(east[1]).toBe(y)
    expect(east[0]).toBeGreaterThan(spec.cMD / 2 * 0.9)
    expect(east[0]).toBeLessThan(spec.MD / 2 * 1.02)
    expect(east[2]).toBeCloseTo(0, 6)
    expect(north[2]).toBeGreaterThan(spec.cBL / 2 * 0.9)
    expect(north[0]).toBeCloseTo(0, 6)
  })

  it('crownRadiusAt: sem vértice perto, o raio é zero', () => {
    const spec = specOf(16)
    const crown = buildCrown(spec, DETAIL.arch)
    const p = crownRadiusAt(spec, crown, spec.CH * 5, 0)
    expect(p).toEqual([0, spec.CH * 5, 0])
  })
})

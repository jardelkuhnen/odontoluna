import { beforeAll, describe, expect, it, vi } from 'vitest'
import {
  MANDIBLE_BODY, MANDIBLE_BOX, RAMUS, SKULL_BOX, buildMandibleMesh, buildSkullMesh, lowerBorder,
  makeMandibleSdf, makeSkullSdf, sdSockets, socketsFor
} from '~/utils/odontogram3d/bone'
import { ARCH_TO_SKULL, layoutTeeth } from '~/utils/odontogram3d/layout'
import { M4 } from '~/utils/odontogram3d/math'
import { rootAxis } from '~/utils/odontogram3d/teeth'
import { signedVolume } from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import { edgeStats, isMirrorSymmetricInX } from './helpers'

// A malha dos 32 dentes e a dos ossos levam mais de 5 s com o código instrumentado
// do Stryker e a CPU disputada; o teste de mutação não pode falhar na rodada inicial.
vi.setConfig({ testTimeout: 30_000 })

const layout = layoutTeeth()

describe('socketsFor e sdSockets', () => {
  const lower = socketsFor(layout, 'lower')
  const upper = socketsFor(layout, 'upper')

  it('um alvéolo por dente do lado esquerdo, por arcada', () => {
    expect(upper).toHaveLength(8)
    expect(lower).toHaveLength(8)
  })

  it('cápsulas: duas por raiz, mais o tronco nos que têm', () => {
    const caps = lower.map(s => s.caps.length)
    // Posições 1 a 8 da mandíbula: 1 raiz; 1; 1; 1; 1; 2 + tronco; 2 + tronco; 2 + tronco.
    expect(caps).toEqual([2, 2, 2, 2, 2, 5, 5, 5])
    expect(upper.map(s => s.caps.length)).toEqual([2, 2, 2, 5, 2, 7, 7, 3])
  })

  it('o alcance cobre a raiz mais longa e o centro fica abaixo do colo', () => {
    for (const s of [...upper, ...lower]) {
      expect(s.reach).toBeGreaterThan(14)
      expect(s.cy).toBeLessThan(0)
    }
  })

  it('o campo é negativo no eixo da raiz e positivo longe dos dentes', () => {
    const t = layout.find(x => x.tooth === 36)!
    const r = t.spec.roots[0]!
    const axis = M4.point(t.local, rootAxis(r, 0.4, -r.start!))
    expect(sdSockets(lower, axis[0]!, axis[1]!, axis[2]!)).toBeLessThan(0)
    expect(sdSockets(lower, 0, 100, 100)).toBeGreaterThan(50)
    expect(sdSockets([], 0, 0, 0)).toBe(1e9)
  })

  it('a crista alveolar corta o osso acima do colo', () => {
    const t = layout.find(x => x.tooth === 31)!
    const above = M4.point(t.local, [0, 8, 0])
    expect(sdSockets(lower, above[0]!, above[1]!, above[2]!)).toBeGreaterThan(0)
  })
})

describe('contornos da mandíbula', () => {
  it('lowerBorder vai de -43 no mento a -22 no gônio e fica limitada', () => {
    expect(lowerBorder(-4)).toBeCloseTo(-43, 10)
    expect(lowerBorder(0)).toBeCloseTo(-43, 10)
    expect(lowerBorder(-70)).toBeCloseTo(-22, 10)
    expect(lowerBorder(-200)).toBeCloseTo(-22, 10)
    expect(lowerBorder(-37)).toBeCloseTo(-32.5, 10)
  })

  it('o corpo avança para trás e para fora', () => {
    for (let i = 1; i < MANDIBLE_BODY.length; i++) {
      expect(MANDIBLE_BODY[i]![0]).toBeGreaterThan(MANDIBLE_BODY[i - 1]![0])
      expect(MANDIBLE_BODY[i]![1]).toBeLessThan(MANDIBLE_BODY[i - 1]![1])
    }
  })

  it('o contorno do ramo é um polígono com o côndilo no ponto mais alto', () => {
    expect(RAMUS.length).toBeGreaterThan(20)
    const top = Math.max(...RAMUS.map(p => p[1]))
    expect(top).toBe(39)
    expect(RAMUS.find(p => p[1] === top)![0]).toBeLessThan(-80)
  })
})

describe('crânio e mandíbula', () => {
  let skull: Mesh
  let mandible: Mesh
  // Gerar os dois ossos leva alguns segundos e passa de 10 s com a suíte toda
  // disputando CPU.
  beforeAll(() => {
    skull = buildSkullMesh(layout)
    mandible = buildMandibleMesh(layout)
  }, 60_000)

  it('são simétricos em X', () => {
    expect(isMirrorSymmetricInX(skull)).toBe(true)
    expect(isMirrorSymmetricInX(mandible)).toBe(true)
  })

  it('sem aresta de borda; no máximo duas arestas não-variedade (as do mock)', () => {
    for (const m of [skull, mandible]) {
      const { boundary, nonManifold } = edgeStats(m)
      expect(boundary).toBe(0)
      expect(nonManifold).toBeLessThanOrEqual(2)
    }
  })

  it('contagem de vértices e triângulos na faixa esperada', () => {
    expect(skull.positions.length / 3).toBeGreaterThan(34000)
    expect(skull.positions.length / 3).toBeLessThan(42000)
    expect(mandible.positions.length / 3).toBeGreaterThan(9500)
    expect(mandible.positions.length / 3).toBeLessThan(11800)
    expect(skull.indices.length / 3).toBeGreaterThan(68000)
    expect(mandible.indices.length / 3).toBeGreaterThan(19000)
  })

  it('volume positivo e de ordem plausível (crânio ≈ 2,2 L, mandíbula ≈ 73 mL)', () => {
    const vs = signedVolume(skull.positions, skull.indices) / 1000
    const vm = signedVolume(mandible.positions, mandible.indices) / 1000
    expect(vs).toBeGreaterThan(1800)
    expect(vs).toBeLessThan(2700)
    expect(vm).toBeGreaterThan(55)
    expect(vm).toBeLessThan(95)
  })

  it('ficam dentro das caixas de amostragem', () => {
    for (const [m, box] of [[skull, SKULL_BOX], [mandible, MANDIBLE_BOX]] as const) {
      let maxX = 0
      let minY = Infinity
      let maxY = -Infinity
      let minZ = Infinity
      let maxZ = -Infinity
      for (let k = 0; k < m.positions.length; k += 3) {
        maxX = Math.max(maxX, Math.abs(m.positions[k]!))
        minY = Math.min(minY, m.positions[k + 1]!)
        maxY = Math.max(maxY, m.positions[k + 1]!)
        minZ = Math.min(minZ, m.positions[k + 2]!)
        maxZ = Math.max(maxZ, m.positions[k + 2]!)
      }
      expect(maxX).toBeLessThan(box.x1 + 1)
      expect(minY).toBeGreaterThan(box.y0 - 1)
      expect(maxY).toBeLessThan(box.y1 + 1)
      expect(minZ).toBeGreaterThan(box.z0 - 1)
      expect(maxZ).toBeLessThan(box.z1 + 1)
    }
  })

  it('as normais são unitárias', () => {
    for (const m of [skull, mandible]) {
      for (let k = 0; k < m.normals.length; k += 3) {
        expect(Math.hypot(m.normals[k]!, m.normals[k + 1]!, m.normals[k + 2]!)).toBeCloseTo(1, 3)
      }
    }
  })

  it('uma grade mais grossa gera menos vértices', () => {
    const coarse = buildMandibleMesh(layout, 3.2)
    expect(coarse.positions.length).toBeLessThan(mandible.positions.length / 2)
    expect(isMirrorSymmetricInX(coarse)).toBe(true)
  })

  it('os 48 ápices de raiz ficam dentro do osso', () => {
    const skullSdf = makeSkullSdf(layout)
    const mandibleSdf = makeMandibleSdf(layout)
    let count = 0
    for (const t of layout) {
      for (const r of t.spec.roots) {
        const apex = rootAxis(r, 1, r.start ? -r.start : 0.25)
        const inArch = M4.point(t.local, apex)
        if (t.upper) {
          // O crânio está no referencial do plano de Frankfurt: a arcada gira 8°.
          const p = M4.point(ARCH_TO_SKULL, inArch)
          expect(skullSdf(p[0]!, p[1]!, p[2]!)).toBeLessThan(0)
        } else {
          expect(mandibleSdf(inArch[0]!, inArch[1]!, inArch[2]!)).toBeLessThan(0)
        }
        count++
      }
    }
    expect(count).toBe(48)
  })

  it('o campo do crânio é negativo na calota e positivo longe; o da mandíbula no corpo', () => {
    const skullSdf = makeSkullSdf(layout)
    expect(skullSdf(0, 100, -98)).toBeLessThan(0)
    expect(skullSdf(0, 300, -98)).toBeGreaterThan(100)
    expect(skullSdf(33, 70, -22)).toBeGreaterThan(0)
    expect(skullSdf(-33, 70, -22)).toBeCloseTo(skullSdf(33, 70, -22), 10)
    const mandibleSdf = makeMandibleSdf(layout)
    expect(mandibleSdf(0, -35.5, -7)).toBeLessThan(0)
    expect(mandibleSdf(50, 35.5, -88)).toBeLessThan(0)
    expect(mandibleSdf(0, 20, -40)).toBeGreaterThan(0)
    expect(mandibleSdf(-50, 35.5, -88)).toBeCloseTo(mandibleSdf(50, 35.5, -88), 10)
  })
})

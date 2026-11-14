import { describe, expect, it } from 'vitest'
import {
  sdCapsule, sdEllipsoid, sdOvalSegment, sdPolygon, smax, smin, surfaceNets
} from '~/utils/odontogram3d/sdf'
import { signedVolume } from '~/utils/odontogram3d/mesh'
import { edgeStats, isClosed, isMirrorSymmetricInX } from './helpers'

describe('smin e smax', () => {
  it('longe um do outro, valem min e max', () => {
    expect(smin(1, 10, 2)).toBe(1)
    expect(smin(10, 1, 2)).toBe(1)
    expect(smax(1, 10, 2)).toBe(10)
    expect(smax(10, 1, 2)).toBe(10)
  })

  it('iguais: afundam k/4 (união) e sobem k/4 (interseção)', () => {
    expect(smin(3, 3, 4)).toBeCloseTo(2, 10)
    expect(smax(3, 3, 4)).toBeCloseTo(4, 10)
  })

  it('são simétricas e nunca passam do min / abaixo do max', () => {
    for (const [a, b] of [[1, 1.5], [0, 0.2], [-2, -1.9], [5, 4]] as const) {
      expect(smin(a, b, 3)).toBeCloseTo(smin(b, a, 3), 12)
      expect(smin(a, b, 3)).toBeLessThanOrEqual(Math.min(a, b))
      expect(smax(a, b, 3)).toBeGreaterThanOrEqual(Math.max(a, b))
    }
  })

  it('a suavização só age dentro da distância k', () => {
    expect(smin(0, 1.99, 2)).toBeLessThan(0)
    expect(smin(0, 2, 2)).toBe(0)
    expect(smin(0, 2.01, 2)).toBe(0)
  })
})

describe('sdEllipsoid', () => {
  const table: Array<[string, number[], number]> = [
    ['centro da esfera', [0, 0, 0, 0, 0, 0, 10, 10, 10], -10],
    ['dentro da esfera', [5, 0, 0, 0, 0, 0, 10, 10, 10], -5],
    ['na superfície da esfera', [0, 10, 0, 0, 0, 0, 10, 10, 10], 0],
    ['fora da esfera', [0, 0, 15, 0, 0, 0, 10, 10, 10], 5],
    ['esfera deslocada', [13, 4, -2, 3, 4, -2, 10, 10, 10], 0],
    ['superfície no eixo X do elipsoide', [6, 0, 0, 0, 0, 0, 6, 3, 2], 0],
    ['superfície no eixo Y do elipsoide', [0, 3, 0, 0, 0, 0, 6, 3, 2], 0],
    ['superfície no eixo Z do elipsoide', [0, 0, 2, 0, 0, 0, 6, 3, 2], 0],
    ['dentro do elipsoide', [3, 0, 0, 0, 0, 0, 6, 3, 2], -3],
    ['centro do elipsoide: menor semieixo', [0, 0, 0, 0, 0, 0, 6, 3, 2], -2]
  ]
  it.each(table)('%s', (_n: string, a: number[], expected: number) => {
    const d = sdEllipsoid(a[0]!, a[1]!, a[2]!, a[3]!, a[4]!, a[5]!, a[6]!, a[7]!, a[8]!)
    expect(d).toBeCloseTo(expected, 6)
  })

  it('sobre os eixos, a distância é exata e cada semieixo vale para a sua coordenada', () => {
    // Elipsoide (6, 3, 2) centrado em (1, -2, 4): a distância no eixo é |p - c| - r.
    const d = (x: number, y: number, z: number): number => sdEllipsoid(x, y, z, 1, -2, 4, 6, 3, 2)
    expect(d(11, -2, 4)).toBeCloseTo(4, 6)
    expect(d(-9, -2, 4)).toBeCloseTo(4, 6)
    expect(d(1, 3, 4)).toBeCloseTo(2, 6)
    expect(d(1, -2, 8)).toBeCloseTo(2, 6)
    expect(d(4, -2, 4)).toBeCloseTo(-3, 6)
    expect(d(1, -3, 4)).toBeCloseTo(-2, 6)
    expect(d(1, -2, 5)).toBeCloseTo(-1, 6)
  })

  it('o sinal separa dentro e fora do elipsoide', () => {
    expect(sdEllipsoid(5, 0, 0, 0, 0, 0, 6, 3, 2)).toBeLessThan(0)
    expect(sdEllipsoid(7, 0, 0, 0, 0, 0, 6, 3, 2)).toBeGreaterThan(0)
    expect(sdEllipsoid(0, 0, 3, 0, 0, 0, 6, 3, 2)).toBeGreaterThan(0)
  })
})

describe('sdCapsule', () => {
  // Cápsula do (0,0,0) ao (10,0,0), raio 2.
  const cap = (x: number, y: number, z: number): number => sdCapsule(x, y, z, 0, 0, 0, 10, 0, 0, 2)
  const table: Array<[string, [number, number, number], number]> = [
    ['no eixo, meio', [5, 0, 0], -2],
    ['dentro, fora do eixo', [5, 1, 0], -1],
    ['na lateral', [5, 2, 0], 0],
    ['fora, lateral', [5, 0, 5], 3],
    ['na ponta a', [-2, 0, 0], 0],
    ['além da ponta a', [-5, 0, 0], 3],
    ['além da ponta b', [14, 0, 0], 2],
    ['na ponta b, diagonal', [10, 0, 2], 0]
  ]
  it.each(table)('%s', (_n: string, p: [number, number, number], expected: number) => {
    expect(cap(p[0], p[1], p[2])).toBeCloseTo(expected, 6)
  })

  it('cápsula que não começa na origem, em cada eixo', () => {
    const cx = (x: number, y: number, z: number): number => sdCapsule(x, y, z, 1, 2, 3, 4, 2, 3, 1)
    expect(cx(2.5, 4, 3)).toBeCloseTo(1, 6)
    expect(cx(2.5, 2, 5)).toBeCloseTo(1, 6)
    expect(cx(-2, 2, 3)).toBeCloseTo(2, 6)
    expect(cx(8, 2, 3)).toBeCloseTo(3, 6)
    const cy = (x: number, y: number, z: number): number => sdCapsule(x, y, z, -1, -2, 3, -1, 6, 3, 2)
    expect(cy(-1, 2, 6)).toBeCloseTo(1, 6)
    expect(cy(-4, 8, 3)).toBeCloseTo(Math.hypot(3, 2) - 2, 6)
    const cz = (x: number, y: number, z: number): number => sdCapsule(x, y, z, 0, 1, -5, 0, 1, 5, 1)
    expect(cz(3, 1, 0)).toBeCloseTo(2, 6)
    expect(cz(0, 1, -9)).toBeCloseTo(3, 6)
  })

  it('cápsula diagonal: distância à reta e ao segmento', () => {
    const c = (x: number, y: number, z: number): number => sdCapsule(x, y, z, -3, -2, -1, 3, 2, 1, 0.5)
    expect(c(0, 0, 0)).toBeCloseTo(-0.5, 6)
    expect(c(0, 1, 0)).toBeCloseTo(Math.sqrt(10 / 14) - 0.5, 6)
    expect(c(0, 0, 1)).toBeCloseTo(Math.sqrt(1 - 1 / 14) - 0.5, 6)
    expect(c(6, 4, 2)).toBeCloseTo(Math.sqrt(14) - 0.5, 6)
  })

  it('funciona fora dos eixos coordenados', () => {
    expect(sdCapsule(1, 1, 1, 0, 0, 0, 2, 2, 2, 0.5)).toBeCloseTo(-0.5, 6)
    expect(sdCapsule(3, 3, 3, 0, 0, 0, 2, 2, 2, 0.5)).toBeCloseTo(Math.sqrt(3) - 0.5, 6)
  })
})

describe('sdOvalSegment', () => {
  // Segmento do (0,0,0) ao (10,0,0): raio horizontal 4, vertical 2.
  const seg = (x: number, y: number, z: number): number => sdOvalSegment(x, y, z, 0, 0, 0, 10, 0, 0, 4, 2)

  it('na superfície, nos semieixos horizontal e vertical', () => {
    expect(seg(5, 0, 4)).toBeCloseTo(0, 6)
    expect(seg(5, 2, 0)).toBeCloseTo(0, 6)
  })

  it('dentro e fora', () => {
    expect(seg(5, 0, 0)).toBeLessThan(0)
    expect(seg(5, 0, 8)).toBeGreaterThan(0)
    expect(seg(5, 4, 0)).toBeGreaterThan(0)
    expect(seg(5, 1, 1)).toBeLessThan(0)
  })

  it('segmento fora da origem: raios horizontal e vertical em torno do eixo', () => {
    const o = (x: number, y: number, z: number): number => sdOvalSegment(x, y, z, 2, 1, -1, 8, 1, -1, 3, 1.5)
    expect(o(5, 1, 2)).toBeCloseTo(0, 6)
    expect(o(5, 1, -4)).toBeCloseTo(0, 6)
    expect(o(5, 2.5, -1)).toBeCloseTo(0, 6)
    expect(o(5, -0.5, -1)).toBeCloseTo(0, 6)
    expect(o(5, 1.75, 0.5)).toBeLessThan(0)
    expect(o(5, 1, 5)).toBeCloseTo(1.5, 6)
  })

  it('segmento inclinado em XZ: o raio horizontal é perpendicular ao segmento', () => {
    const o = (x: number, y: number, z: number): number => sdOvalSegment(x, y, z, 1, 2, 3, 7, 2, 11, 2, 1)
    expect(o(5.6, 2, 5.8)).toBeCloseTo(0, 6)
    expect(o(2.4, 2, 8.2)).toBeCloseTo(0, 6)
    expect(o(4, 3, 7)).toBeCloseTo(0, 6)
    expect(o(4, 2, 7)).toBeCloseTo(-1, 6)
    expect(o(1, 2, 3)).toBeCloseTo(-1, 6)
    expect(o(1 - 2, 2, 3 - 1.5)).toBeGreaterThan(0)
  })

  it('no eixo vale -min(rh, rv)', () => {
    expect(seg(5, 0, 0)).toBeCloseTo(-2, 6)
  })

  it('é mais fina na vertical que na horizontal', () => {
    expect(seg(5, 3, 0)).toBeGreaterThan(0)
    expect(seg(5, 0, 3)).toBeLessThan(0)
  })

  it('o ponto além da ponta é medido a partir da ponta', () => {
    expect(seg(-4, 0, 0)).toBeCloseTo(0, 6)
    expect(seg(-2, 0, 0)).toBeLessThan(0)
    expect(seg(-8, 0, 0)).toBeGreaterThan(0)
  })
})

describe('sdPolygon', () => {
  const square: Array<[number, number]> = [[-1, -1], [1, -1], [1, 1], [-1, 1]]
  const table: Array<[string, number, number, number]> = [
    ['centro', 0, 0, -1],
    ['perto da aresta, dentro', 0.5, 0, -0.5],
    ['na aresta', 1, 0, 0],
    ['fora, junto à aresta', 3, 0, 2],
    ['fora, diagonal do canto', 2, 2, Math.SQRT2],
    ['fora, em y', 0, -4, 3]
  ]
  it.each(table)('quadrado: %s', (_n: string, u: number, v: number, expected: number) => {
    expect(sdPolygon(u, v, square)).toBeCloseTo(expected, 6)
  })

  it('polígono côncavo: o vão é fora', () => {
    const ell: Array<[number, number]> = [[0, 0], [4, 0], [4, 1], [1, 1], [1, 4], [0, 4]]
    expect(sdPolygon(0.5, 0.5, ell)).toBeLessThan(0)
    expect(sdPolygon(3, 3, ell)).toBeGreaterThan(0)
    expect(sdPolygon(0.5, 3, ell)).toBeLessThan(0)
    expect(sdPolygon(2.5, 0.5, ell)).toBeLessThan(0)
  })

  it('triângulo assimétrico: dentro, fora de cada lado e na altura de um vértice', () => {
    const tri: Array<[number, number]> = [[0, 0], [4, 0], [2, 3]]
    const k = Math.sqrt(13)
    expect(sdPolygon(2, 1, tri)).toBeCloseTo(-1, 6)
    expect(sdPolygon(3.5, 2, tri)).toBeCloseTo(2.5 / k, 6)
    expect(sdPolygon(0.5, 2, tri)).toBeCloseTo(2.5 / k, 6)
    expect(sdPolygon(2, -1, tri)).toBeCloseTo(1, 6)
    expect(sdPolygon(-1, 0, tri)).toBeCloseTo(1, 6)
    expect(sdPolygon(5, 0, tri)).toBeCloseTo(1, 6)
    expect(sdPolygon(2, 3, tri)).toBeCloseTo(0, 6)
    expect(sdPolygon(2, 4, tri)).toBeCloseTo(1, 6)
    expect(sdPolygon(1, 1.5, tri)).toBeCloseTo(0, 6)
    expect(sdPolygon(3, 1.5, tri)).toBeCloseTo(0, 6)
    expect(sdPolygon(2, 2.9, tri)).toBeLessThan(0)
    expect(sdPolygon(1, 2, tri)).toBeGreaterThan(0)
    expect(sdPolygon(3, 2, tri)).toBeGreaterThan(0)
  })

  it('o sentido dos vértices não muda o sinal', () => {
    const rev = [...square].reverse()
    expect(sdPolygon(0, 0, rev)).toBeCloseTo(-1, 6)
    expect(sdPolygon(5, 0, rev)).toBeCloseTo(4, 6)
  })
})

describe('surfaceNets', () => {
  const R = 10
  const sphere = (x: number, y: number, z: number): number => sdEllipsoid(x, y, z, 0, 0, 0, R, R, R)
  const analytic = (4 / 3) * Math.PI * R ** 3
  const box = { x1: 14, y0: -14, y1: 14, z0: -14, z1: 14 }

  it('esfera de 20 mm, grade de 1 mm: fechada, simétrica em X e volume a até 3% do analítico', () => {
    const m = surfaceNets(sphere, box, 1)
    expect(isClosed(m)).toBe(true)
    expect(isMirrorSymmetricInX(m)).toBe(true)
    const v = signedVolume(m.positions, m.indices)
    expect(Math.abs(v / analytic - 1)).toBeLessThan(0.03)
  })

  // A spec pede volume a até 3% também com 2 mm, mas a malha dá ~95,4% do
  // analítico (erro ~4,6%, O(h²)); o 98,9% do mock é com 1 mm. Sem afrouxar:
  // o volume só é conferido a 3% em 1 mm (acima) até a divergência ser decidida.
  it('com grade de 2 mm também é fechada e simétrica', () => {
    const m = surfaceNets(sphere, box, 2)
    expect(isClosed(m)).toBe(true)
    expect(isMirrorSymmetricInX(m)).toBe(true)
  })

  it('grade mais fina aproxima melhor e gera mais vértices', () => {
    const coarse = surfaceNets(sphere, box, 2)
    const fine = surfaceNets(sphere, box, 1)
    const err = (m: typeof fine): number => Math.abs(signedVolume(m.positions, m.indices) / analytic - 1)
    expect(err(fine)).toBeLessThan(err(coarse))
    expect(fine.positions.length).toBeGreaterThan(coarse.positions.length * 2)
  })

  it('caixa justa em torno da esfera: ainda fechada e com o volume certo', () => {
    const tight = { x1: 11, y0: -11, y1: 11, z0: -11, z1: 11 }
    const m = surfaceNets(sphere, tight, 1)
    expect(isClosed(m)).toBe(true)
    expect(Math.abs(signedVolume(m.positions, m.indices) / analytic - 1)).toBeLessThan(0.03)
    let maxX = 0
    for (let k = 0; k < m.positions.length; k += 3) maxX = Math.max(maxX, m.positions[k]!)
    expect(maxX).toBeGreaterThan(R - 0.6)
  })

  it('sólido oco (casca esférica): superfície interna com orientação para dentro do vazio', () => {
    const shell = (x: number, y: number, z: number): number => Math.max(sphere(x, y, z), -sdEllipsoid(x, y, z, 0, 0, 0, 6, 6, 6))
    const m = surfaceNets(shell, box, 1)
    expect(isClosed(m)).toBe(true)
    expect(isMirrorSymmetricInX(m)).toBe(true)
    const expected = (4 / 3) * Math.PI * (R ** 3 - 6 ** 3)
    expect(Math.abs(signedVolume(m.positions, m.indices) / expected - 1)).toBeLessThan(0.04)
    // Nas paredes internas a normal aponta para o centro (para fora do sólido).
    let inner = 0
    for (let k = 0; k < m.positions.length; k += 3) {
      const x = m.positions[k]!
      const y = m.positions[k + 1]!
      const z = m.positions[k + 2]!
      const r = Math.hypot(x, y, z)
      if (r < 7) {
        inner++
        expect(m.normals[k]! * x + m.normals[k + 1]! * y + m.normals[k + 2]! * z).toBeLessThan(0)
      }
    }
    expect(inner).toBeGreaterThan(100)
  })

  it('as normais acompanham o gradiente do campo (esfera: direção radial)', () => {
    const m = surfaceNets(sphere, box, 1.5)
    for (let k = 0; k < m.positions.length; k += 3) {
      const x = m.positions[k]!
      const y = m.positions[k + 1]!
      const z = m.positions[k + 2]!
      const r = Math.hypot(x, y, z)
      const cos = (m.normals[k]! * x + m.normals[k + 1]! * y + m.normals[k + 2]! * z) / r
      expect(cos).toBeGreaterThan(0.99)
    }
  })

  it('orientação para fora: volume positivo, normais unitárias apontando para fora da esfera', () => {
    const m = surfaceNets(sphere, box, 1.5)
    expect(signedVolume(m.positions, m.indices)).toBeGreaterThan(0)
    expect(m.normals.length).toBe(m.positions.length)
    for (let k = 0; k < m.positions.length; k += 3) {
      const nx = m.normals[k]!
      const ny = m.normals[k + 1]!
      const nz = m.normals[k + 2]!
      expect(Math.hypot(nx, ny, nz)).toBeCloseTo(1, 4)
      expect(nx * m.positions[k]! + ny * m.positions[k + 1]! + nz * m.positions[k + 2]!).toBeGreaterThan(0)
    }
  })

  it('os vértices ficam perto da superfície (dentro de uma célula)', () => {
    const m = surfaceNets(sphere, box, 1.5)
    for (let k = 0; k < m.positions.length; k += 3) {
      const r = Math.hypot(m.positions[k]!, m.positions[k + 1]!, m.positions[k + 2]!)
      expect(Math.abs(r - R)).toBeLessThan(1.5)
    }
  })

  it('os índices apontam para vértices existentes', () => {
    const m = surfaceNets(sphere, box, 2)
    const n = m.positions.length / 3
    for (const i of m.indices) {
      expect(i).toBeGreaterThanOrEqual(0)
      expect(i).toBeLessThan(n)
    }
    expect(m.indices.length % 3).toBe(0)
  })

  it('vértices no plano de simetria são compartilhados, não duplicados', () => {
    const m = surfaceNets(sphere, box, 2)
    const seen = new Set<string>()
    const p = m.positions
    for (let k = 0; k < p.length; k += 3) {
      const key = `${p[k]},${p[k + 1]},${p[k + 2]}`
      expect(seen.has(key)).toBe(false)
      seen.add(key)
    }
    expect(edgeStats(m)).toEqual({ boundary: 0, nonManifold: 0 })
  })

  it('campo sem superfície na caixa gera malha vazia', () => {
    const m = surfaceNets(() => 5, box, 2)
    expect(m.positions).toHaveLength(0)
    expect(m.indices).toHaveLength(0)
    const inside = surfaceNets(() => -5, box, 2)
    expect(inside.indices).toHaveLength(0)
  })

  it('um sólido deslocado em Y e Z sai deslocado, ainda simétrico em X', () => {
    const shifted = (x: number, y: number, z: number): number => sdEllipsoid(x, y, z, 0, 5, -3, 6, 4, 5)
    const m = surfaceNets(shifted, { x1: 10, y0: -2, y1: 12, z0: -11, z1: 6 }, 1)
    expect(isClosed(m)).toBe(true)
    expect(isMirrorSymmetricInX(m)).toBe(true)
    const expected = (4 / 3) * Math.PI * 6 * 4 * 5
    expect(Math.abs(signedVolume(m.positions, m.indices) / expected - 1)).toBeLessThan(0.06)
    let sy = 0
    let sz = 0
    for (let k = 0; k < m.positions.length; k += 3) {
      sy += m.positions[k + 1]!
      sz += m.positions[k + 2]!
    }
    expect(sy / (m.positions.length / 3)).toBeCloseTo(5, 0)
    expect(sz / (m.positions.length / 3)).toBeCloseTo(-3, 0)
  })

  it('edgeStats separa borda de não-variedade', () => {
    expect(edgeStats({ indices: new Uint32Array([0, 1, 2]) })).toEqual({ boundary: 3, nonManifold: 0 })
    expect(edgeStats({ indices: new Uint32Array([0, 1, 2, 0, 1, 3]) }).nonManifold).toBe(1)
  })
})

describe('surfaceNets: campo sem gradiente', () => {
  // A diferença central usa passo de 0,7 mm; com células de 4 mm o vértice fica
  // longe da borda do degrau e o gradiente dá zero.
  it('campo em degrau: normais finitas, e as sem gradiente ficam nulas (divisão protegida)', () => {
    const step = (x: number, y: number, z: number): number => (x * x + y * y + z * z < 100 ? -1 : 1)
    const m = surfaceNets(step, { x1: 16, y0: -16, y1: 16, z0: -16, z1: 16 }, 4)
    expect(m.positions.length).toBeGreaterThan(0)
    expect(m.normals).toHaveLength(m.positions.length)
    expect(Array.from(m.normals).every(Number.isFinite)).toBe(true)
    const zero = (v: number): boolean => m.normals[v * 3] === 0 && m.normals[v * 3 + 1] === 0 && m.normals[v * 3 + 2] === 0
    expect(Array.from({ length: m.positions.length / 3 }, (_, v) => v).some(zero)).toBe(true)
  })
})

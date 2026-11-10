import { describe, expect, it } from 'vitest'
import {
  MeshBuilder, computeNormals, finishMesh, mapMesh, mergeMeshes, signedVolume
} from '~/utils/odontogram3d/mesh'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import type { Vec3 } from '~/utils/odontogram3d/math'
import { CUBE_FACES, cubeIndices, cubePositions, isClosed } from './helpers'

const cube = (h = 1, inward = false): Mesh => finishMesh(cubePositions(h), cubeIndices(inward))

/** Anel quadrado de lado 2 no plano y. */
const square = (y: number): Vec3[] => [[1, y, 1], [1, y, -1], [-1, y, -1], [-1, y, 1]]

describe('isClosed (apoio dos testes)', () => {
  it('aceita um cubo e rejeita malha aberta, repetida ou mal orientada', () => {
    expect(isClosed({ indices: cubeIndices() })).toBe(true)
    expect(isClosed({ indices: cubeIndices(true) })).toBe(true)
    expect(isClosed({ indices: new Uint32Array() })).toBe(false)
    // sem uma das faces
    expect(isClosed({ indices: cubeIndices().slice(0, 30) })).toBe(false)
    // um triângulo com o sentido trocado
    const bad = cubeIndices()
    const t = bad[1]!
    bad[1] = bad[2]!
    bad[2] = t
    expect(isClosed({ indices: bad })).toBe(false)
    // um triângulo a mais, repetido
    expect(isClosed({ indices: new Uint32Array([...cubeIndices(), 1, 3, 7]) })).toBe(false)
  })
})

describe('signedVolume', () => {
  it('cubo para fora: volume = lado³', () => {
    expect(signedVolume(cubePositions(1), cubeIndices())).toBe(8)
    expect(signedVolume(cubePositions(1.5), cubeIndices())).toBeCloseTo(27, 6)
  })

  it('cubo ao contrário: volume negativo', () => {
    expect(signedVolume(cubePositions(1), cubeIndices(true))).toBe(-8)
  })

  it('não depende da posição do cubo em relação à origem', () => {
    const p = cubePositions(1)
    for (let k = 0; k < p.length; k += 3) {
      p[k] = p[k]! + 10
      p[k + 1] = p[k + 1]! - 7
      p[k + 2] = p[k + 2]! + 3
    }
    expect(signedVolume(p, cubeIndices())).toBeCloseTo(8, 4)
  })

  it('sem triângulos, volume zero', () => {
    expect(signedVolume(new Float32Array(), new Uint32Array())).toBe(0)
  })
})

describe('computeNormals', () => {
  it('um triângulo tem a normal da face em cada vértice', () => {
    const n = computeNormals([0, 0, 0, 1, 0, 0, 0, 1, 0], [0, 1, 2])
    expect(Array.from(n)).toEqual([0, 0, 1, 0, 0, 1, 0, 0, 1])
  })

  it('o sentido dos índices decide o lado da normal', () => {
    const n = computeNormals([0, 0, 0, 1, 0, 0, 0, 1, 0], [0, 2, 1])
    expect(Array.from(n)).toEqual([0, 0, -1, 0, 0, -1, 0, 0, -1])
  })

  it('as normais são unitárias, mesmo em triângulos grandes ou pequenos', () => {
    const n = computeNormals([0, 0, 0, 100, 0, 0, 0, 100, 0, 0, 0, 0.01, 0.01, 0, 0.01, 0, 0.01, 0.01], [0, 1, 2, 3, 4, 5])
    for (let k = 0; k < n.length; k += 3) expect(Math.hypot(n[k]!, n[k + 1]!, n[k + 2]!)).toBeCloseTo(1, 6)
  })

  it('no cubo com vértices compartilhados, as normais apontam para fora e são unitárias', () => {
    const m = cube()
    for (let v = 0; v < 8; v++) {
      const sign = [v & 1 ? 1 : -1, v & 2 ? 1 : -1, v & 4 ? 1 : -1]
      const n = [m.normals[v * 3]!, m.normals[v * 3 + 1]!, m.normals[v * 3 + 2]!]
      sign.forEach((s, c) => expect(n[c]! * s).toBeGreaterThan(0.4))
      expect(Math.hypot(...n)).toBeCloseTo(1, 6)
    }
  })

  it('nos cantos sobre a diagonal da triangulação, a normal é a do canto', () => {
    const m = cube()
    const s = 1 / Math.sqrt(3)
    for (const v of [0, 7]) {
      const sign = v === 0 ? -1 : 1
      for (let c = 0; c < 3; c++) expect(m.normals[v * 3 + c]).toBeCloseTo(sign * s, 5)
    }
  })

  it('vértice sem triângulo fica com normal nula, sem NaN', () => {
    const n = computeNormals([0, 0, 0, 1, 0, 0, 0, 1, 0, 5, 5, 5], [0, 1, 2])
    expect(Array.from(n.slice(9))).toEqual([0, 0, 0])
  })

  it('triângulo degenerado não gera NaN', () => {
    const n = computeNormals([0, 0, 0, 1, 0, 0, 2, 0, 0], [0, 1, 2])
    expect(Array.from(n).every(Number.isFinite)).toBe(true)
  })

  it('triângulos maiores pesam mais na normal do vértice compartilhado', () => {
    // No vértice 0: um triângulo grande (normal +z, peso 100) e um pequeno (normal +y, peso 1).
    const p = [0, 0, 0, 10, 0, 0, 0, 10, 0, 0, 0, 1, 1, 0, 0]
    const n = computeNormals(p, [0, 1, 2, 0, 3, 4])
    expect(n[0]).toBeCloseTo(0, 6)
    expect(n[1]).toBeCloseTo(0.01, 3)
    expect(n[2]).toBeCloseTo(1, 3)
  })
})

describe('finishMesh', () => {
  it('mantém um cubo que já aponta para fora', () => {
    const indices = cubeIndices()
    const before = Array.from(indices)
    const m = finishMesh(cubePositions(1), indices)
    expect(Array.from(m.indices)).toEqual(before)
    expect(signedVolume(m.positions, m.indices)).toBe(8)
  })

  it('vira o cubo dado ao contrário: o volume fica positivo', () => {
    const m = cube(1, true)
    expect(signedVolume(m.positions, m.indices)).toBe(8)
    expect(isClosed(m)).toBe(true)
  })

  it('não vira uma malha de volume zero', () => {
    const indices = new Uint32Array([0, 1, 2])
    finishMesh(new Float32Array([0, 0, 0, 1, 0, 0, 0, 1, 0]), indices)
    expect(Array.from(indices)).toEqual([0, 1, 2])
  })

  it('troca os índices no próprio array recebido', () => {
    const indices = cubeIndices(true)
    const m = finishMesh(cubePositions(1), indices)
    expect(m.indices).toBe(indices)
    expect(Array.from(indices)).toEqual(Array.from(cubeIndices()).map((_, k) => {
      const t = k % 3
      const base = k - t
      const a = cubeIndices(true)
      return t === 0 ? a[base]! : t === 1 ? a[base + 2]! : a[base + 1]!
    }))
  })

  it('as normais saem para fora em qualquer posição do sólido', () => {
    const p = cubePositions(1)
    for (let k = 0; k < p.length; k += 3) p[k] = p[k]! + 3
    const m = finishMesh(p, cubeIndices(true))
    for (let v = 0; v < 8; v++) {
      const out = [p[v * 3]! - 3, p[v * 3 + 1]!, p[v * 3 + 2]!]
      const dot = out[0]! * m.normals[v * 3]! + out[1]! * m.normals[v * 3 + 1]! + out[2]! * m.normals[v * 3 + 2]!
      expect(dot).toBeGreaterThan(0)
    }
  })
})

describe('MeshBuilder', () => {
  it('vertex devolve índices em sequência', () => {
    const b = new MeshBuilder()
    expect(b.vertex(1, 2, 3)).toBe(0)
    expect(b.vertex(4, 5, 6)).toBe(1)
    expect(b.vertex(7, 8, 9)).toBe(2)
    expect(b.p).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9])
  })

  it('tri e quad guardam os índices na ordem', () => {
    const b = new MeshBuilder()
    b.tri(0, 1, 2)
    b.quad(3, 4, 5, 6)
    expect(b.i).toEqual([0, 1, 2, 3, 4, 5, 3, 5, 6])
  })

  it('rings monta um sólido fechado e bem orientado', () => {
    const m = new MeshBuilder().rings([square(0), square(1)], [0, -1, 0], [0, 2, 0]).build()
    expect(m.positions).toHaveLength((8 + 2) * 3)
    expect(m.indices).toHaveLength((4 * 2 + 4 + 4) * 3)
    expect(isClosed(m)).toBe(true)
    // prisma 2×1×2 (4) + duas pirâmides de altura 1 sobre base 2×2 (4/3 cada)
    expect(signedVolume(m.positions, m.indices)).toBeCloseTo(4 + 8 / 3, 5)
  })

  it('rings com três anéis e o ápice no sentido contrário também fecha', () => {
    const m = new MeshBuilder().rings([square(0), square(1), square(2)], [0, -1, 0], [0, 3, 0]).build()
    expect(isClosed(m)).toBe(true)
    expect(signedVolume(m.positions, m.indices)).toBeCloseTo(8 + 8 / 3, 5)
  })

  it('rings aceita anéis com mais pontos', () => {
    const ring = (y: number, r: number): Vec3[] => Array.from({ length: 12 }, (_, j) => {
      const a = (j / 12) * Math.PI * 2
      return [Math.cos(a) * r, y, Math.sin(a) * r] as Vec3
    })
    const m = new MeshBuilder().rings([ring(0, 1), ring(2, 1)], [0, 0, 0], [0, 2, 0]).build()
    expect(isClosed(m)).toBe(true)
    // cilindro de raio 1 (polígono de 12 lados, área 3) e altura 2
    expect(signedVolume(m.positions, m.indices)).toBeCloseTo(3 * 2, 5)
  })

  it('append soma os vértices e desloca os índices', () => {
    const b = new MeshBuilder()
    b.append(cube(1))
    b.append(cube(2))
    expect(b.p).toHaveLength(16 * 3)
    expect(b.i).toHaveLength(72)
    expect(Math.min(...b.i.slice(36))).toBe(8)
    expect(Math.max(...b.i.slice(36))).toBe(15)
    expect(Math.max(...b.i.slice(0, 36))).toBe(7)
  })

  it('build vira para fora uma malha montada ao contrário', () => {
    const b = new MeshBuilder()
    const p = cubePositions(1)
    for (let i = 0; i < 8; i++) b.vertex(p[i * 3]!, p[i * 3 + 1]!, p[i * 3 + 2]!)
    for (const [x, y, z, w] of CUBE_FACES) b.quad(x, w, z, y)
    const m = b.build()
    expect(signedVolume(m.positions, m.indices)).toBe(8)
    expect(isClosed(m)).toBe(true)
  })
})

describe('mapMesh', () => {
  it('escalar por 2 multiplica o volume por 8', () => {
    const m = mapMesh(cube(1), (x, y, z) => [x * 2, y * 2, z * 2])
    expect(signedVolume(m.positions, m.indices)).toBeCloseTo(64, 4)
    expect(isClosed(m)).toBe(true)
  })

  it('espelhar em X inverte os triângulos e o resultado é reorientado', () => {
    const original = cube(1)
    const m = mapMesh(original, (x, y, z) => [-x + 5, y, z])
    expect(signedVolume(m.positions, m.indices)).toBe(8)
    expect(isClosed(m)).toBe(true)
    expect(m.positions[0]).toBe(6) // vértice 0: x = -1 → 1 + 5
    // a malha original não é alterada
    expect(original.positions[0]).toBe(-1)
  })

  it('a função recebe posição e normal do vértice, nesta ordem', () => {
    const calls: number[][] = []
    mapMesh(cube(1), (x, y, z, nx, ny, nz) => {
      calls.push([x, y, z, nx, ny, nz])
      return [x, y, z]
    })
    expect(calls).toHaveLength(8)
    const s = 1 / Math.sqrt(3)
    expectCall(calls[0]!, [-1, -1, -1, -s, -s, -s])
    expectCall(calls[7]!, [1, 1, 1, s, s, s])
  })

  it('deslocar pela normal engrossa o sólido', () => {
    const m = mapMesh(cube(1), (x, y, z, nx, ny, nz) => [x + nx * 0.5, y + ny * 0.5, z + nz * 0.5])
    expect(signedVolume(m.positions, m.indices)).toBeGreaterThan(8)
  })
})

function expectCall(actual: number[], expected: number[]) {
  expected.forEach((v, i) => expect(actual[i]).toBeCloseTo(v, 5))
}

describe('mergeMeshes', () => {
  it('junta vértices e triângulos de duas malhas', () => {
    const a = cube(1)
    const b = mapMesh(cube(1), (x, y, z) => [x + 10, y, z])
    const m = mergeMeshes([a, b])
    expect(m.positions).toHaveLength(48)
    expect(m.indices).toHaveLength(72)
    expect(m.normals).toHaveLength(48)
    expect(signedVolume(m.positions, m.indices)).toBe(16)
    expect(isClosed(m)).toBe(true)
  })

  it('desloca os índices da segunda malha', () => {
    const m = mergeMeshes([cube(1), cube(1)])
    expect(Array.from(m.indices.slice(36))).toEqual(Array.from(cube(1).indices).map(i => i + 8))
  })

  it('não mexe nas malhas de origem', () => {
    const a = cube(1)
    const before = Array.from(a.indices)
    mergeMeshes([a, cube(2)])
    expect(Array.from(a.indices)).toEqual(before)
  })

  it('recalcula as normais da malha junta', () => {
    const m = mergeMeshes([cube(1), mapMesh(cube(1), (x, y, z) => [x + 10, y, z])])
    const s = 1 / Math.sqrt(3)
    expect(m.normals[0]).toBeCloseTo(-s, 5)
    expect(m.normals[8 * 3]).toBeCloseTo(-s, 5)
  })

  it('não vira sólidos que já estavam orientados (nem refaz o teste de volume)', () => {
    // Duas cascas, uma dentro da outra, como as camadas do dente: a de dentro fica ao contrário
    // de propósito e o merge a conserva assim.
    const inner = { ...cube(1), indices: cubeIndices(true) }
    const outer = cube(2)
    const m = mergeMeshes([outer, inner])
    expect(signedVolume(m.positions, m.indices)).toBeCloseTo(64 - 8, 4)
  })

  it('lista vazia dá malha vazia', () => {
    const m = mergeMeshes([])
    expect(m.positions).toHaveLength(0)
    expect(m.indices).toHaveLength(0)
  })
})

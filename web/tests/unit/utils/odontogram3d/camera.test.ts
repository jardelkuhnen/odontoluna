import { describe, expect, it } from 'vitest'
import {
  FOV, MAX_PITCH, PRESETS, TWEEN_MS, ZOOM_LIMITS, blendCamera, cameraEye, cameraMatrices, fitDistance,
  cameraAxes, halfAngle, lightDirection, orbit, pan, presetView, pxPerMm, rescaleDistance, tweenProgress, zoom
} from '~/utils/odontogram3d/camera'
import type { CameraState, PresetName } from '~/utils/odontogram3d/camera'
import { OCCLUSAL_TILT } from '~/utils/odontogram3d/layout'
import { DEG, M4, V3 } from '~/utils/odontogram3d/math'

const cam = (over: Partial<CameraState> = {}): CameraState => ({ target: [0, 0, 0], yaw: 0, pitch: 0, dist: 10, ...over })
const TALL = { w: 390, h: 844 }
const WIDE = { w: 1440, h: 900 }

describe('cameraEye', () => {
  it.each([
    ['de frente', cam(), [0, 0, 10]],
    ['yaw 90° olha pelo lado +X', cam({ yaw: 90 * DEG }), [10, 0, 0]],
    ['yaw -90° pelo lado -X', cam({ yaw: -90 * DEG }), [-10, 0, 0]],
    ['pitch 90° por cima', cam({ pitch: 90 * DEG }), [0, 10, 0]],
    ['pitch -90° por baixo', cam({ pitch: -90 * DEG }), [0, -10, 0]],
    ['yaw 180° por trás', cam({ yaw: Math.PI }), [0, 0, -10]]
  ])('%s', (_n: string, c: CameraState, expected: number[]) => {
    const e = cameraEye(c)
    for (let i = 0; i < 3; i++) expect(e[i]!).toBeCloseTo(expected[i]!, 6)
  })

  it('soma o alvo e combina yaw, pitch e distância', () => {
    const c = cam({ target: [1, 2, 3], yaw: 30 * DEG, pitch: 20 * DEG, dist: 40 })
    const e = cameraEye(c)
    expect(e[0]).toBeCloseTo(1 + 40 * Math.sin(30 * DEG) * Math.cos(20 * DEG), 6)
    expect(e[1]).toBeCloseTo(2 + 40 * Math.sin(20 * DEG), 6)
    expect(e[2]).toBeCloseTo(3 + 40 * Math.cos(30 * DEG) * Math.cos(20 * DEG), 6)
    expect(V3.len(V3.sub(e, c.target))).toBeCloseTo(40, 5)
  })
})

describe('cameraMatrices', () => {
  const c = cam({ target: [3, -2, 5], yaw: 40 * DEG, pitch: 15 * DEG, dist: 100 })
  const m = cameraMatrices(c, 1.5)

  it('o olho é o de cameraEye', () => {
    expect(m.eye).toEqual(cameraEye(c))
  })

  it('o alvo cai no centro da tela, à distância do alvo à frente', () => {
    const clip = M4.project(m.viewProj, c.target)
    expect(clip[0] / clip[3]).toBeCloseTo(0, 5)
    expect(clip[1] / clip[3]).toBeCloseTo(0, 5)
    expect(clip[3]).toBeCloseTo(100, 4)
  })

  it('o olho vai para a origem da vista', () => {
    const p = M4.point(m.view, m.eye)
    for (let i = 0; i < 3; i++) expect(p[i]!).toBeCloseTo(0, 4)
  })

  it('viewProj é proj × view e a proporção entra na projeção', () => {
    expect(Array.from(m.viewProj)).toEqual(Array.from(M4.mul(m.proj, m.view)))
    expect(m.proj[5]! / m.proj[0]!).toBeCloseTo(1.5, 6)
  })

  it('o plano próximo é 8% da distância (mínimo 2 mm) e o distante, a distância + 700', () => {
    const near = (cc: CameraState): number => {
      const mm = cameraMatrices(cc, 1).proj
      return mm[14]! / (mm[10]! - 1)
    }
    const far = (cc: CameraState): number => {
      const mm = cameraMatrices(cc, 1).proj
      return mm[14]! / (mm[10]! + 1)
    }
    expect(near(cam({ dist: 100 }))).toBeCloseTo(8, 3)
    expect(near(cam({ dist: 10 }))).toBeCloseTo(2, 3)
    expect(far(cam({ dist: 100 }))).toBeCloseTo(800, 1)
  })
})

describe('enquadramento', () => {
  it('halfAngle: tela larga usa o campo vertical; tela alta, o horizontal', () => {
    expect(halfAngle(WIDE)).toBeCloseTo(FOV / 2, 10)
    expect(halfAngle({ w: 500, h: 500 })).toBeCloseTo(FOV / 2, 10)
    expect(halfAngle(TALL)).toBeCloseTo(Math.atan(Math.tan(FOV / 2) * (390 / 844)), 10)
    expect(halfAngle(TALL)).toBeLessThan(FOV / 2)
    expect(halfAngle(TALL, 40 * DEG)).toBeCloseTo(Math.atan(Math.tan(20 * DEG) * (390 / 844)), 10)
  })

  it('fitDistance: o raio fica tangente ao lado mais apertado', () => {
    expect(fitDistance(52, WIDE)).toBeCloseTo(52 / Math.sin(FOV / 2), 8)
    expect(fitDistance(52, TALL)).toBeGreaterThan(fitDistance(52, WIDE))
    expect(Math.sin(halfAngle(TALL)) * fitDistance(40, TALL)).toBeCloseTo(40, 8)
  })

  it('pxPerMm: metade da altura sobre a meia-extensão visível', () => {
    expect(pxPerMm({ w: 100, h: 200 }, 100)).toBeCloseTo(100 / (Math.tan(FOV / 2) * 100), 8)
    expect(pxPerMm(WIDE, 200)).toBeCloseTo(pxPerMm(WIDE, 100) / 2, 8)
  })

  it('rescaleDistance: ida e volta devolve a distância e girar o celular a muda', () => {
    expect(rescaleDistance(100, TALL, TALL)).toBeCloseTo(100, 8)
    const there = rescaleDistance(100, TALL, WIDE)
    expect(there).toBeLessThan(100)
    expect(rescaleDistance(there, WIDE, TALL)).toBeCloseTo(100, 8)
    expect(there).toBeCloseTo(100 * Math.sin(halfAngle(TALL)) / Math.sin(halfAngle(WIDE)), 8)
  })
})

describe('presetView', () => {
  const names = Object.keys(PRESETS) as PresetName[]

  it('a vista padrão: ângulos em radianos, arcadas inteiras', () => {
    const v = presetView('default', WIDE, 5)
    expect(v.only).toBeNull()
    expect(v.camera.yaw).toBeCloseTo(24 * DEG, 10)
    expect(v.camera.pitch).toBeCloseTo(5 * DEG, 10)
    expect(v.camera.dist).toBeCloseTo(fitDistance(52, WIDE), 8)
    expect(v.camera.target).toEqual([0, 3, -24])
  })

  it('só as vistas oclusais escondem a outra arcada', () => {
    for (const n of names) expect(presetView(n, WIDE, 5).only).toBe(n === 'upper' ? 'upper' : n === 'lower' ? 'lower' : null)
  })

  it('em tela alta o alvo sobe; em tela larga e nas vistas oclusais, não', () => {
    const wide = presetView('front', WIDE, 5).camera.target
    const tall = presetView('front', TALL, 5).camera.target
    expect(wide).toEqual([0, 3, -20])
    expect(tall[1]!).toBeCloseTo(3 + 0.5 * (46 * (844 / 390) - 46), 8)
    expect(tall[0]).toBe(0)
    expect(tall[2]).toBe(-20)
    expect(presetView('upper', TALL, 5).camera.target).toEqual([0, 6, -26])
    expect(presetView('lower', TALL, 5).camera.target).toEqual([0, -8, -29])
  })

  it('a vista inferior acompanha a abertura da boca e o plano oclusal', () => {
    const closed = presetView('lower', WIDE, 0).camera.pitch
    const open = presetView('lower', WIDE, 20).camera.pitch
    expect(closed).toBeCloseTo((90 - OCCLUSAL_TILT / DEG - 1) * DEG, 10)
    expect(open).toBeCloseTo(closed - 20 * DEG, 10)
  })

  it.each([['tela alta', TALL], ['tela larga', WIDE]])('todas as vistas cabem em %s', (_n: string, size: { w: number, h: number }) => {
    for (const n of names) {
      const { camera } = presetView(n, size, 5)
      const radius = PRESETS[n].radius
      const m = cameraMatrices(camera, size.w / size.h)
      const right: [number, number, number] = [m.view[0]!, m.view[4]!, m.view[8]!]
      const up: [number, number, number] = [m.view[1]!, m.view[5]!, m.view[9]!]
      // A esfera de `radius` em torno do alvo original da vista (sem o ajuste de tela alta).
      const centre = PRESETS[n].target
      for (const dir of [right, up, V3.scale(right, -1), V3.scale(up, -1)]) {
        const p = V3.add(centre, V3.scale(dir, radius))
        const c = M4.project(m.viewProj, p)
        expect(Math.abs(c[0] / c[3])).toBeLessThanOrEqual(1)
        expect(Math.abs(c[1] / c[3])).toBeLessThanOrEqual(1)
      }
    }
  })

  it('em tela alta a câmera fica mais longe que em tela larga', () => {
    for (const n of names) expect(presetView(n, TALL, 5).camera.dist).toBeGreaterThan(presetView(n, WIDE, 5).camera.dist)
  })
})

describe('blendCamera e tweenProgress', () => {
  const a = cam({ target: [0, 0, 0], yaw: 0, pitch: 0, dist: 100 })
  const b = cam({ target: [10, 20, 30], yaw: 1, pitch: 0.5, dist: 200 })

  it('k=0 devolve o início e k=1 o destino', () => {
    expect(blendCamera(a, b, 0)).toEqual(a)
    const end = blendCamera(a, b, 1)
    expect(end.yaw).toBeCloseTo(1, 10)
    expect(end.pitch).toBeCloseTo(0.5, 10)
    expect(end.dist).toBeCloseTo(200, 10)
    expect(Array.from(end.target)).toEqual([10, 20, 30])
  })

  it('o meio é o ponto médio e a suavização começa e termina devagar', () => {
    const mid = blendCamera(a, b, 0.5)
    expect(mid.dist).toBeCloseTo(150, 10)
    expect(mid.pitch).toBeCloseTo(0.25, 10)
    expect(mid.yaw).toBeCloseTo(0.5, 10)
    expect(Array.from(mid.target)).toEqual([5, 10, 15])
    expect(blendCamera(a, b, 0.25).dist).toBeCloseTo(100 + 100 * 0.15625, 10)
  })

  it('o yaw gira pelo caminho mais curto', () => {
    const from = cam({ yaw: 170 * DEG })
    const to = cam({ yaw: -170 * DEG })
    const mid = blendCamera(from, to, 0.5)
    expect(Math.abs(Math.cos(mid.yaw) + 1)).toBeLessThan(1e-9)
    const back = blendCamera(to, from, 0.5)
    expect(Math.abs(Math.cos(back.yaw) + 1)).toBeLessThan(1e-9)
    const wrapped = blendCamera(cam({ yaw: 350 * DEG }), cam({ yaw: 10 * DEG }), 0.5)
    expect(Math.abs(Math.sin(wrapped.yaw))).toBeLessThan(1e-9)
  })

  it('tweenProgress: fração limitada entre 0 e 1', () => {
    expect(TWEEN_MS).toBe(150)
    expect(tweenProgress(1000, 1000)).toBe(0)
    expect(tweenProgress(1000, 1075)).toBeCloseTo(0.5, 10)
    expect(tweenProgress(1000, 1150)).toBe(1)
    expect(tweenProgress(1000, 5000)).toBe(1)
    expect(tweenProgress(1000, 900)).toBe(0)
    expect(tweenProgress(0, 50, 100)).toBeCloseTo(0.5, 10)
  })
})

describe('cameraAxes', () => {
  it('olhando de frente, direita é +x e cima é +y', () => {
    const { view } = cameraMatrices(cam({ dist: 10 }), 1)
    const { right, up } = cameraAxes(view)
    right.forEach((v, i) => expect(v).toBeCloseTo([1, 0, 0][i]!, 10))
    up.forEach((v, i) => expect(v).toBeCloseTo([0, 1, 0][i]!, 10))
  })

  it('com yaw de 90° a direita da tela aponta para -z', () => {
    const { view } = cameraMatrices(cam({ yaw: Math.PI / 2 }), 1)
    const { right } = cameraAxes(view)
    right.forEach((v, i) => expect(v).toBeCloseTo([0, 0, -1][i]!, 10))
  })
})

describe('gestos', () => {
  it('orbit: arrastar à direita reduz o yaw e para baixo aumenta o pitch', () => {
    const o = orbit(cam({ yaw: 1, pitch: 0.2 }), 100, 50)
    expect(o.yaw).toBeCloseTo(1 - 0.85, 10)
    expect(o.pitch).toBeCloseTo(0.2 + 0.425, 10)
    expect(o.dist).toBe(10)
  })

  it('orbit: o pitch fica entre -88° e 88° e o estado original não muda', () => {
    const start = cam({ pitch: 1.5 })
    expect(orbit(start, 0, 1000).pitch).toBe(MAX_PITCH)
    expect(orbit(cam({ pitch: -1.5 }), 0, -1000).pitch).toBe(-MAX_PITCH)
    expect(start.pitch).toBe(1.5)
    expect(MAX_PITCH).toBeCloseTo(88 * DEG, 12)
  })

  it('zoom: multiplica a distância e respeita a faixa de cada modo', () => {
    expect(zoom(cam({ dist: 200 }), 0.5, 'arch').dist).toBe(100)
    expect(zoom(cam({ dist: 100 }), 0.5, 'arch').dist).toBe(ZOOM_LIMITS.arch[0])
    expect(zoom(cam({ dist: 1000 }), 5, 'arch').dist).toBe(ZOOM_LIMITS.arch[1])
    expect(zoom(cam({ dist: 100 }), 0.1, 'structure').dist).toBe(ZOOM_LIMITS.structure[0])
    expect(zoom(cam({ dist: 100 }), 10, 'structure').dist).toBe(ZOOM_LIMITS.structure[1])
    expect(zoom(cam({ dist: 100 }), 1.5, 'structure').dist).toBe(150)
    expect(ZOOM_LIMITS.arch).toEqual([90, 1400])
    expect(ZOOM_LIMITS.structure).toEqual([30, 320])
  })

  it('pan: arrastar à direita leva o alvo para a esquerda da tela e para baixo, para cima', () => {
    const c = cam({ target: [1, 2, 3], yaw: 35 * DEG, pitch: 10 * DEG, dist: 120 })
    const m = cameraMatrices(c, 1)
    const right: [number, number, number] = [m.view[0]!, m.view[4]!, m.view[8]!]
    const up: [number, number, number] = [m.view[1]!, m.view[5]!, m.view[9]!]
    const p = pan(c, m.view, 4, 20, 8)
    const d = V3.sub(p.target, c.target)
    expect(V3.dot(d, right)).toBeCloseTo(-20 / 4, 5)
    expect(V3.dot(d, up)).toBeCloseTo(8 / 4, 5)
    expect(p.yaw).toBe(c.yaw)
    expect(p.dist).toBe(c.dist)
  })

  it('lightDirection: unitária, vinda de cima, da esquerda e de trás da câmera', () => {
    const c = cam({ target: [0, 5, -20], yaw: 24 * DEG, pitch: 5 * DEG, dist: 120 })
    const m = cameraMatrices(c, 1)
    const l = lightDirection(m.view, m.eye, c.target)
    const right: [number, number, number] = [m.view[0]!, m.view[4]!, m.view[8]!]
    const up: [number, number, number] = [m.view[1]!, m.view[5]!, m.view[9]!]
    const back = V3.norm(V3.sub(m.eye, c.target))
    expect(V3.len(l)).toBeCloseTo(1, 6)
    expect(V3.dot(l, right)).toBeLessThan(0)
    expect(V3.dot(l, up)).toBeGreaterThan(0)
    expect(V3.dot(l, back)).toBeGreaterThan(0.5)
    const raw = V3.norm(V3.add(V3.add(V3.scale(right, -0.4), V3.scale(up, 0.6)), V3.scale(back, 0.75)))
    for (let i = 0; i < 3; i++) expect(l[i]!).toBeCloseTo(raw[i]!, 6)
  })
})

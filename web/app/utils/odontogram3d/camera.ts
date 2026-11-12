/**
 * Câmera orbital e vistas prontas da vista 3D. Ângulos em radianos (as vistas
 * prontas em graus), distâncias em mm. Funções puras sobre um estado de
 * câmera: nada de DOM nem WebGL, para testar o enquadramento sem tela.
 */
import { DEG, M4, V3, clamp, mix } from '~/utils/odontogram3d/math'
import type { Mat4, Vec3 } from '~/utils/odontogram3d/math'
import { OCCLUSAL_TILT } from '~/utils/odontogram3d/layout'

export interface CameraState {
  target: Vec3
  yaw: number
  pitch: number
  dist: number
}

export interface Size {
  w: number
  h: number
}

export type ArchOnly = 'upper' | 'lower' | null

/** Campo de visão vertical padrão. */
export const FOV = 26 * DEG

/** Limite de inclinação, para a câmera não virar de cabeça para baixo. */
export const MAX_PITCH = 88 * DEG
/** Duração, em ms, da animação entre vistas. */
export const TWEEN_MS = 150
/** Faixa de aproximação (mm), na arcada e no corte do dente. */
export const ZOOM_LIMITS = { arch: [90, 1400], structure: [30, 320] } as const

export type PresetName = 'default' | 'front' | 'right' | 'left' | 'upper' | 'lower' | 'skull'

interface Preset {
  yaw: number
  pitch: number
  target: Vec3
  /** Raio (mm) que precisa caber na tela. */
  radius: number
  only?: 'upper' | 'lower'
}

/** Vistas prontas. Ângulos em graus. */
export const PRESETS: Record<PresetName, Preset> = {
  default: { yaw: 24, pitch: 5, target: [0, 3, -24], radius: 52 },
  front: { yaw: 0, pitch: 3, target: [0, 3, -20], radius: 46 },
  right: { yaw: -76, pitch: 3, target: [0, 4, -30], radius: 46 },
  left: { yaw: 76, pitch: 3, target: [0, 4, -30], radius: 46 },
  upper: { yaw: 0, pitch: -86, target: [0, 6, -26], radius: 38, only: 'upper' },
  lower: { yaw: 0, pitch: 77, target: [0, -8, -29], radius: 38, only: 'lower' },
  skull: { yaw: 28, pitch: 6, target: [0, 62, -78], radius: 132 }
}

/** Posição do olho a partir do alvo, da distância e dos ângulos. */
export function cameraEye(cam: CameraState): Vec3 {
  const cp = Math.cos(cam.pitch)
  return [
    cam.target[0] + cam.dist * Math.sin(cam.yaw) * cp,
    cam.target[1] + cam.dist * Math.sin(cam.pitch),
    cam.target[2] + cam.dist * Math.cos(cam.yaw) * cp
  ]
}

export interface CameraMatrices {
  eye: Vec3
  view: Mat4
  proj: Mat4
  viewProj: Mat4
}

export function cameraMatrices(cam: CameraState, aspect: number, fov = FOV): CameraMatrices {
  const eye = cameraEye(cam)
  const view = M4.lookAt(eye, cam.target, [0, 1, 0])
  const proj = M4.perspective(fov, aspect, Math.max(2, cam.dist * 0.08), cam.dist + 700)
  return { eye, view, proj, viewProj: M4.mul(proj, view) }
}

/** Meio-ângulo útil para um tamanho de tela: o lado mais apertado manda. */
export function halfAngle(size: Size, fov = FOV): number {
  return Math.min(fov / 2, Math.atan(Math.tan(fov / 2) * (size.w / size.h)))
}

/** Distância para um raio caber na tela, respeitando o lado mais apertado. */
export function fitDistance(radius: number, size: Size, fov = FOV): number {
  return radius / Math.sin(halfAngle(size, fov))
}

/** Pixels por mm no plano do alvo. */
export function pxPerMm(size: Size, dist: number, fov = FOV): number {
  return (size.h / 2) / (Math.tan(fov / 2) * dist)
}

export interface PresetView {
  camera: CameraState
  only: ArchOnly
}

/**
 * Câmera de uma vista pronta para um tamanho de tela. A vista inferior olha de
 * frente para o plano oclusal, que gira com a abertura da boca; em tela alta
 * sobe o alvo para caber mais crânio em vez de fundo vazio.
 */
export function presetView(name: PresetName, size: Size, jawDegrees: number, fov = FOV): PresetView {
  const p = PRESETS[name]
  let pitch = p.pitch
  const target: [number, number, number] = [p.target[0], p.target[1], p.target[2]]
  if (name === 'lower') pitch = 90 - (jawDegrees + OCCLUSAL_TILT / DEG) - 1
  else if (name !== 'upper') target[1] += 0.5 * Math.max(0, p.radius * (size.h / size.w) - p.radius)
  return {
    camera: { target, yaw: p.yaw * DEG, pitch: pitch * DEG, dist: fitDistance(p.radius, size, fov) },
    only: p.only ?? null
  }
}

/** Mantém o tamanho aparente quando a proporção da tela muda (girar o celular). */
export function rescaleDistance(dist: number, before: Size, after: Size, fov = FOV): number {
  return dist * Math.sin(halfAngle(before, fov)) / Math.sin(halfAngle(after, fov))
}

/** Estado intermediário da animação, `k` de 0 a 1, com yaw pelo caminho mais curto. */
export function blendCamera(from: CameraState, to: CameraState, k: number): CameraState {
  const e = k * k * (3 - 2 * k)
  let dy = to.yaw - from.yaw
  dy = ((dy + Math.PI) % (2 * Math.PI) + 2 * Math.PI) % (2 * Math.PI) - Math.PI
  return {
    target: V3.lerp(from.target, to.target, e),
    yaw: from.yaw + dy * e,
    pitch: mix(from.pitch, to.pitch, e),
    dist: mix(from.dist, to.dist, e)
  }
}

/** Fração da animação concluída no instante `now`. */
export function tweenProgress(start: number, now: number, duration = TWEEN_MS): number {
  return clamp((now - start) / duration, 0, 1)
}

/** Arrastar com um dedo gira a câmera em torno do alvo. */
export function orbit(cam: CameraState, dx: number, dy: number): CameraState {
  return { ...cam, yaw: cam.yaw - dx * 0.0085, pitch: clamp(cam.pitch + dy * 0.0085, -MAX_PITCH, MAX_PITCH) }
}

/** Aproxima ou afasta, limitado à faixa do modo. */
export function zoom(cam: CameraState, factor: number, mode: 'arch' | 'structure'): CameraState {
  const [lo, hi] = ZOOM_LIMITS[mode]
  return { ...cam, dist: clamp(cam.dist * factor, lo, hi) }
}

/** Eixos da tela (direita e cima) no mundo, lidos da matriz de vista. */
export function cameraAxes(view: Mat4): { right: Vec3, up: Vec3 } {
  return { right: [view[0]!, view[4]!, view[8]!], up: [view[1]!, view[5]!, view[9]!] }
}

/** Desloca o alvo no plano da tela, `dx` e `dy` em pixels. */
export function pan(cam: CameraState, view: Mat4, pxMm: number, dx: number, dy: number): CameraState {
  const mmPerPx = 1 / pxMm
  const { right, up } = cameraAxes(view)
  return { ...cam, target: V3.add(cam.target, V3.add(V3.scale(right, -dx * mmPerPx), V3.scale(up, dy * mmPerPx))) }
}

/** Luz presa à câmera, vinda de cima e da esquerda. */
export function lightDirection(view: Mat4, eye: Vec3, target: Vec3): Vec3 {
  const { right, up } = cameraAxes(view)
  const back = V3.norm(V3.sub(eye, target))
  return V3.norm(V3.add(V3.add(V3.scale(right, -0.4), V3.scale(up, 0.6)), V3.scale(back, 0.75)))
}

/**
 * Visualizador 3D: junta câmera, gestos, laço de desenho e rótulos sobre um
 * `canvas`. É a parte imperativa (DOM e WebGL) da vista; as decisões vêm de
 * `camera.ts` e `scene.ts` (funções puras testadas). Fica em `gl/`, fora do
 * teste de mutação, e é coberto pelo E2E (docs/adr: exceção da §11).
 */
import type { OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface } from '~/types/api'
import {
  buildStructureFrame, cutDepth, cutExtent, cutOffset, defaultCut, structureCenterY, structureView
} from '~/utils/odontogram3d/anatomy'
import type { Anatomy, AnatomyPalette, Cut, CutAxis, LayerKey } from '~/utils/odontogram3d/anatomy'
import { buildMandibleMesh, buildSkullMesh } from '~/utils/odontogram3d/bone'
import {
  blendCamera, cameraMatrices, lightDirection, orbit, pan, presetView, pxPerMm, rescaleDistance, tweenProgress, zoom
} from '~/utils/odontogram3d/camera'
import type { ArchOnly, CameraState, PresetName, Size } from '~/utils/odontogram3d/camera'
import { M4 } from '~/utils/odontogram3d/math'
import type { Mat4, Vec3 } from '~/utils/odontogram3d/math'
import {
  LAYOUT, badgeSizePx, buildArchFrame, nextTooth, numberFacesCamera, placeLabels
} from '~/utils/odontogram3d/scene'
import type { ArchFrame, ArrowKey, BoneMode, Palette, Rgb } from '~/utils/odontogram3d/scene'
import { MeshStore, drawArchFrame, drawStructureFrame, pickArch } from '~/utils/odontogram3d/gl/draw'
import { Renderer } from '~/utils/odontogram3d/gl/renderer'
import type { RecoveryResult, ViewerTiming } from '~/utils/odontogram3d/perf'

/** Número e glifo de um dente, em pixels CSS do palco. */
export interface LabelPosition {
  tooth: number
  selected: boolean
  number: { x: number, y: number } | null
  badge: { kind: OdontogramKind, status: OdontogramStatus, x: number, y: number, size: number } | null
}

/** Corte do dente aberto: o eixo e a profundidade do controle (0 a 90 %). */
export interface CutState {
  axis: CutAxis
  depth: number
}

export interface ViewerHandlers {
  /** Toque ou clique: dente e face sob o ponto; dente `null` limpa a seleção. */
  onSelect: (tooth: number | null, surface: OdontogramSurface | null) => void
  /** Escape dentro da estrutura. */
  onExitStructure: () => void
  onLabels: (labels: LabelPosition[]) => void
  /** Girar, mover ou aproximar à mão: a vista pronta deixa de valer. */
  onManualView: () => void
  /** Osso gerado. */
  onReady: () => void
  /** Contexto perdido e não restaurado. */
  onError: () => void
}

/**
 * Lê cores CSS (tokens) em RGB 0–1 por um elemento de prova, que só fica no
 * `host` enquanto `read` roda.
 */
function readColors<T>(host: HTMLElement, read: (color: (value: string) => Rgb) => T): T {
  const probe = document.createElement('span')
  probe.style.display = 'none'
  host.appendChild(probe)
  try {
    return read((value) => {
      probe.style.color = ''
      probe.style.color = value
      const text = getComputedStyle(probe).color
      const nums = (text.match(/-?\d*\.?\d+(e-?\d+)?/g) || []).map(Number)
      const [r = 0, g = 0, b = 0] = nums
      return text.startsWith('color(') ? [r, g, b] : [r / 255, g / 255, b / 255]
    })
  } finally {
    probe.remove()
  }
}

interface Gesture {
  start: { x: number, y: number }
  last: { x: number, y: number }
  moved: number
  time: number
  multi: boolean
  pinch?: { dist: number, cx: number, cy: number }
}

const TAP_SLOP = 6
const TAP_MS = 600
/** Quanto esperar o navegador devolver o contexto perdido antes de desistir da vista. */
const CONTEXT_RESTORE_MS = 3000
/** Teto da densidade de pixels do canvas: acima disso o custo de preencher cresce sem ganho visível no celular. */
const MAX_DPR = 2
/** Giro de medida: pixels de arrasto por ms (cerca de 300 px/s, uma volta em ~2,5 s). */
const SPIN_PX_PER_MS = 0.3
/** Intervalo entre perder e restaurar o contexto no teste (o evento de perda precisa ter sido entregue). */
const RESTORE_DELAY_MS = 300

/** Aparelho e navegador, para a tabela de medidas. */
export interface DeviceInfo {
  userAgent: string
  gpu: string
  webgl: 1 | 2
  dpr: number
  canvas: string
  cores: number | null
}

/** Dente aberto em corte; `cut.offset` é a posição real do plano, em mm. */
interface Structure {
  tooth: number
  anatomy: Anatomy
  cut: Cut
  support: boolean
  focus: LayerKey | null
  /** Câmera e vista pronta da arcada, para voltar. */
  saved: { cam: CameraState, preset: PresetName | null }
}

export class Viewer {
  private renderer: Renderer
  private readonly store: MeshStore
  private palette!: Palette
  private anatomyColors!: AnatomyPalette
  private structure: Structure | null = null
  private cam: CameraState
  private tween: { from: CameraState, to: CameraState, start: number } | null = null
  private size: Size = { w: 2, h: 2 }
  private frame: ArchFrame | null = null
  private viewProj: Mat4 | null = null
  private eye: Vec3 = [0, 0, 0]
  private marks: OdontogramMark[] = []
  private tooth: number | null = null
  private surface: OdontogramSurface | null = null
  private hover: number | null = null
  private bone: BoneMode = 'xray'
  private jaw = 5
  private only: ArchOnly = null
  private numbers = true
  private readOnly = false
  private dirty = true
  private requested = false
  private pointers = new Map<number, { x: number, y: number }>()
  private gesture: Gesture | null = null
  private preset: PresetName | null = 'default'
  private hoverPending = false
  private badgeSeen = new Map<number, boolean>()
  /** Chave do que decide quem está à frente (câmera, malhas) na última vez que `badgeSeen` foi lida da GPU. */
  private badgeKey = ''
  private marksVersion = 0
  private disposed = false
  private readonly observer = new ResizeObserver(() => this.resize())
  private timers: number[] = []
  private restoreTimer: number | null = null
  /** Marcas de tempo para a medição (O3D-10); lidas pelo painel `?perf=1`. */
  readonly timing: ViewerTiming = { firstFrame: null, skullMs: null, mandibleMs: null, ready: null }
  private firstFramePending = false
  private spinning: { ms: number, start: number | null, last: number | null, deltas: number[], done: (d: number[]) => void } | null = null
  private recovering: { start: number | null, done: (r: RecoveryResult) => void } | null = null
  private readonly reducedMotion: boolean
  private readonly listeners: Array<[string, (e: never) => void]> = []

  constructor(private canvas: HTMLCanvasElement, private stage: HTMLElement, private handlers: ViewerHandlers) {
    this.renderer = new Renderer(canvas)
    this.store = new MeshStore(this.renderer)
    try {
      this.reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
      this.cam = presetView('default', this.size, this.jaw).camera
      this.readPalette()
      this.bind()
      this.observer.observe(stage)
      this.resize()
      this.applyPreset('default', false)
      // O osso é a parte cara: gera depois da primeira imagem, em duas fatias.
      this.timers.push(window.setTimeout(() => {
        const t = performance.now()
        this.store.setBone('skull', buildSkullMesh(LAYOUT))
        this.timing.skullMs = performance.now() - t
        this.invalidate()
        this.timers.push(window.setTimeout(() => {
          const t2 = performance.now()
          this.store.setBone('mandible', buildMandibleMesh(LAYOUT))
          this.timing.mandibleMs = performance.now() - t2
          this.invalidate()
          // O osso conta como pronto no quadro que o mostra.
          this.afterNextFrame(() => {
            this.timing.ready = performance.now()
            this.handlers.onReady()
          })
        }, 30))
      }, 60))
    } catch (err) {
      // Quem recebe a exceção não tem o Viewer para chamar `dispose()`: o contexto WebGL sairia sem `release()`.
      this.dispose()
      throw err
    }
  }

  /* --- Estado vindo de fora ------------------------------------------------- */

  setMarks(marks: OdontogramMark[]) {
    this.marks = marks
    this.marksVersion++
    this.invalidate()
  }

  setSelection(tooth: number | null, surface: OdontogramSurface | null) {
    this.tooth = tooth
    this.surface = surface
    this.invalidate()
  }

  setBone(mode: BoneMode) {
    this.bone = mode
    this.invalidate()
  }

  setNumbers(on: boolean) {
    this.numbers = on
    this.invalidate()
  }

  setJaw(degrees: number) {
    this.jaw = degrees
    // A vista inferior acompanha o plano oclusal, que gira com a abertura.
    if (this.preset === 'lower') this.applyPreset('lower', false)
    else this.invalidate()
  }

  /** Apresentação: gira e aproxima, mas não seleciona, não destaca o dente sob o ponteiro nem trata as setas. */
  setReadonly(on: boolean) {
    this.readOnly = on
    if (on) this.setHover(null)
  }

  themeChanged() {
    this.readPalette()
    this.invalidate()
  }

  private readPalette() {
    readColors(this.stage, (read) => {
      const c = (name: string) => read(`var(${name})`)
      this.palette = {
        canvas: c('--color-odo-canvas'), tooth: c('--color-odo-tooth'), root: c('--color-odo-root'),
        outline: c('--color-odo-outline'), gold: c('--color-odo-gold'), bone: c('--color-odo-bone'),
        existing: c('--color-odo-existing'), planned: c('--color-odo-planned')
      }
      this.anatomyColors = {
        enamel: c('--color-anat-enamel'), dentin: c('--color-anat-dentin'), pulp: c('--color-anat-pulp'),
        cementum: c('--color-anat-cementum'), ligament: c('--color-anat-ligament'), bone: c('--color-anat-bone'),
        bonePore: c('--color-anat-bone-pore'), gum: c('--color-anat-gum')
      }
    })
  }

  /* --- Câmera --------------------------------------------------------------- */

  applyPreset(name: PresetName, animate = true) {
    const view = presetView(name, this.size, this.jaw)
    this.only = view.only
    this.preset = name
    this.flyTo(view.camera, animate)
  }

  private flyTo(to: CameraState, animate: boolean) {
    if (!animate || this.reducedMotion) {
      this.cam = to
      this.tween = null
    } else {
      this.tween = { from: this.cam, to, start: performance.now() }
    }
    this.invalidate()
  }

  zoomBy(factor: number) {
    this.cam = zoom(this.cam, factor, this.structure ? 'structure' : 'arch')
    this.manual()
    this.invalidate()
  }

  /* --- Estrutura do dente (corte) --------------------------------------------- */

  /** Abre o dente em corte, no corte que melhor o mostra. `null` se o dente não existe na vista. */
  enterStructure(tooth: number): CutState | null {
    if (this.structure || !LAYOUT.some(t => t.tooth === tooth)) return null
    const cut = defaultCut(tooth)
    this.structure = {
      tooth, anatomy: this.store.anatomy(tooth), cut, support: true, focus: null,
      saved: { cam: this.cam, preset: this.preset }
    }
    this.preset = null
    this.setHover(null)
    this.handlers.onLabels([])
    this.frameStructure(false)
    return this.cutState()
  }

  exitStructure() {
    const s = this.structure
    if (!s) return
    this.structure = null
    this.preset = s.saved.preset
    this.tween = null
    this.cam = s.saved.cam
    this.invalidate()
  }

  /** Enquadra o dente de frente para a face cortada. */
  frameStructure(animate = true) {
    const s = this.structure
    if (!s) return
    this.flyTo(structureView(s.cut.axis, structureCenterY(s.tooth, s.anatomy), s.anatomy.radius, this.size), animate)
  }

  /** Eixo e profundidade do corte aberto. */
  cutState(): CutState | null {
    const s = this.structure
    return s && { axis: s.cut.axis, depth: cutDepth(s.cut.offset, cutExtent(s.anatomy, s.cut.axis)) }
  }

  /** Troca o plano: o novo corte começa pelo meio do dente e a câmera vai para o lado dele. */
  setCutAxis(axis: CutAxis): CutState | null {
    const s = this.structure
    if (s && s.cut.axis !== axis) {
      s.cut = { axis, offset: 0 }
      this.frameStructure(true)
    }
    this.invalidate()
    return this.cutState()
  }

  /** Profundidade em %: 0 não corta, 50 passa pelo meio. */
  setCutDepth(depth: number) {
    const s = this.structure
    if (!s) return
    s.cut = { axis: s.cut.axis, offset: cutOffset(depth, cutExtent(s.anatomy, s.cut.axis)) }
    this.invalidate()
  }

  setSupport(on: boolean) {
    if (!this.structure) return
    this.structure.support = on
    this.invalidate()
  }

  setLayerFocus(layer: LayerKey | null) {
    if (!this.structure) return
    this.structure.focus = layer
    this.invalidate()
  }

  private manual() {
    if (this.preset) this.handlers.onManualView()
    this.preset = null
  }

  resize() {
    if (this.disposed) return
    const rect = this.stage.getBoundingClientRect()
    if (rect.width < 2 || rect.height < 2) return
    const before = this.size
    this.size = { w: rect.width, h: rect.height }
    this.renderer.resize(rect.width, rect.height, Math.min(window.devicePixelRatio || 1, MAX_DPR))
    // Girar o celular ou abrir a apresentação muda a proporção: preserva o tamanho aparente.
    if (before.w > 2) this.cam = { ...this.cam, dist: rescaleDistance(this.cam.dist, before, this.size) }
    else if (this.preset) this.applyPreset(this.preset, false)
    this.invalidate()
  }

  /* --- Desenho ---------------------------------------------------------------- */

  private invalidate() {
    this.dirty = true
    if (this.requested || this.disposed) return
    this.requested = true
    requestAnimationFrame((now) => {
      this.requested = false
      if (!this.dirty || this.disposed) return
      this.dirty = false
      this.step(now)
      this.render()
      if (this.dirty) this.invalidate()
    })
  }

  private step(now: number) {
    this.stepSpin(now)
    const tw = this.tween
    if (!tw) return
    const k = tweenProgress(tw.start, now)
    this.cam = blendCamera(tw.from, tw.to, k)
    if (k >= 1) this.tween = null
    else this.dirty = true
  }

  private render() {
    if (this.renderer.lost) return
    const m = cameraMatrices(this.cam, this.size.w / this.size.h)
    this.viewProj = m.viewProj
    this.eye = m.eye
    this.renderer.begin({
      viewProj: m.viewProj, eye: m.eye, light: lightDirection(m.view, m.eye, this.cam.target),
      background: this.palette.canvas, pxPerMm: pxPerMm(this.size, this.cam.dist)
    })
    const s = this.structure
    if (s) {
      drawStructureFrame(this.renderer, buildStructureFrame({
        tooth: s.tooth, anatomy: s.anatomy, cut: s.cut, support: s.support, focus: s.focus,
        marks: this.marks, palette: this.palette, colors: this.anatomyColors
      }), this.store, s.tooth)
      return
    }
    this.frame = buildArchFrame({
      marks: this.marks, selectedTooth: this.tooth, selectedSurface: this.surface, hoverTooth: this.hover,
      bone: this.bone, jawDegrees: this.jaw, only: this.only, palette: this.palette
    })
    drawArchFrame(this.renderer, this.frame, this.store)
    this.handlers.onLabels(this.placeLabels())
    this.markFrame()
  }

  /* --- Medição (O3D-10) ------------------------------------------------------------ */

  /** Roda `fn` no quadro seguinte ao desenhado: o que já foi para a tela. */
  private afterNextFrame(fn: () => void) {
    requestAnimationFrame(() => {
      if (!this.disposed) fn()
    })
  }

  /** Marcas que dependem de um quadro desenhado: o primeiro com dentes e o primeiro depois do contexto restaurado. */
  private markFrame() {
    if (this.timing.firstFrame === null && !this.firstFramePending) {
      this.firstFramePending = true
      this.afterNextFrame(() => {
        this.timing.firstFrame = performance.now()
      })
    }
    const rec = this.recovering
    if (rec && rec.start !== null) {
      const start = rec.start
      this.recovering = null
      this.afterNextFrame(() => rec.done({ ms: performance.now() - start }))
    }
  }

  /** Gira o modelo a velocidade fixa por `ms` e devolve os intervalos entre quadros (ms). */
  spin(ms = 3000): Promise<number[]> {
    if (this.spinning) return Promise.resolve([])
    this.tween = null
    this.manual()
    return new Promise((done) => {
      this.spinning = { ms, start: null, last: null, deltas: [], done: d => done(d) }
      this.invalidate()
    })
  }

  private stepSpin(now: number) {
    const sp = this.spinning
    if (!sp) return
    sp.start ??= now
    if (sp.last !== null) {
      const dt = now - sp.last
      sp.deltas.push(dt)
      this.cam = orbit(this.cam, dt * SPIN_PX_PER_MS, 0)
    }
    sp.last = now
    if (now - sp.start >= sp.ms) {
      this.spinning = null
      sp.done(sp.deltas)
    } else this.dirty = true
  }

  /**
   * Perde o contexto WebGL de propósito, restaura e mede até o primeiro quadro
   * depois disso. `ms: null` = não voltou (ou o navegador não oferece o teste).
   */
  simulateContextLoss(): Promise<RecoveryResult> {
    const ext = this.renderer.gl.getExtension('WEBGL_lose_context')
    if (!ext || this.recovering) return Promise.resolve({ ms: null })
    return new Promise((resolve) => {
      const timer = window.setTimeout(() => {
        if (!this.recovering) return
        this.recovering = null
        resolve({ ms: null })
      }, RESTORE_DELAY_MS + CONTEXT_RESTORE_MS + 1000)
      this.timers.push(timer)
      this.recovering = {
        start: null,
        done: (r) => {
          clearTimeout(timer)
          resolve(r)
        }
      }
      ext.loseContext()
      this.timers.push(window.setTimeout(() => ext.restoreContext(), RESTORE_DELAY_MS))
    })
  }

  /** Aparelho, navegador e GPU, para a tabela de medidas. */
  device(): DeviceInfo {
    const gl = this.renderer.gl
    const info = gl.getExtension('WEBGL_debug_renderer_info')
    const gpu = info ? String(gl.getParameter(info.UNMASKED_RENDERER_WEBGL)) : String(gl.getParameter(gl.RENDERER))
    return {
      userAgent: navigator.userAgent,
      gpu,
      webgl: typeof WebGL2RenderingContext !== 'undefined' && gl instanceof WebGL2RenderingContext ? 2 : 1,
      dpr: window.devicePixelRatio || 1,
      canvas: `${this.canvas.width}×${this.canvas.height}`,
      cores: navigator.hardwareConcurrency || null
    }
  }

  /** Ponto do mundo na tela (pixels CSS do palco), ou null se estiver atrás da câmera. */
  private project(p: Vec3): { x: number, y: number, w: number } | null {
    if (!this.viewProj) return null
    const c = M4.project(this.viewProj, p)
    if (c[3] <= 0.01) return null
    return { x: (c[0] / c[3] * 0.5 + 0.5) * this.size.w, y: (0.5 - c[1] / c[3] * 0.5) * this.size.h, w: c[3] }
  }

  /** Centro do dente na tela, para testes e para ancorar outros elementos. */
  screenOf(tooth: number): { x: number, y: number } | null {
    const item = this.frame?.labels.find(l => l.tooth === tooth)
    const p = item && this.project(item.centre)
    return p ? { x: p.x, y: p.y } : null
  }

  private placeLabels(): LabelPosition[] {
    const frame = this.frame
    if (!frame) return []
    // O glifo só vale se o dente for mesmo o da frente naquele ponto. A leitura da GPU é cara: só
    // com a câmera parada e só quando algo que muda quem está à frente mudou desde a última leitura.
    // Selecionar, passar o ponteiro e ligar os números redesenham o quadro sem mudar a resposta.
    const key = this.pickKey()
    const refresh = !this.gesture && !this.tween && key !== this.badgeKey
    const found = frame.labels.map((l) => {
      const p = this.numbers && numberFacesCamera(l, this.eye) ? this.project(l.numberAnchor) : null
      return { l, p }
    })
    const shown = placeLabels(
      found.flatMap(({ l, p }) => p ? [{ tooth: l.tooth, x: p.x, y: p.y, selected: l.selected }] : []),
      this.size
    )
    const out = found.map(({ l, p }) => {
      let badge: LabelPosition['badge'] = null
      if (l.badge) {
        const c = this.project(l.centre)
        if (c && refresh) {
          const hit = this.pickAt(c.x, c.y)
          this.badgeSeen.set(l.tooth, !!hit && hit.tooth === l.tooth)
        }
        if (c && this.badgeSeen.get(l.tooth) !== false) {
          badge = { kind: l.badge.kind, status: l.badge.status, x: c.x, y: c.y, size: badgeSizePx(l.badge.sizeMm, this.size, c.w) }
        }
      }
      return { tooth: l.tooth, selected: l.selected, number: p && shown.has(l.tooth) ? { x: p.x, y: p.y } : null, badge }
    })
    if (refresh) this.badgeKey = key
    return out
  }

  /** O que decide quem está à frente em cada ponto: câmera, tamanho, abertura, vista, osso e marcações. */
  private pickKey(): string {
    return [
      this.viewProj?.join(','), this.size.w, this.size.h, this.jaw, this.only, this.bone,
      this.marksVersion, this.store.hasBone('skull'), this.store.hasBone('mandible')
    ].join('|')
  }

  /* --- Entrada: toque, mouse e teclado ----------------------------------------- */

  private on<K extends keyof HTMLElementEventMap>(type: K, fn: (e: HTMLElementEventMap[K]) => void, options?: AddEventListenerOptions) {
    this.canvas.addEventListener(type, fn, options)
    this.listeners.push([type, fn as (e: never) => void])
  }

  private local(e: PointerEvent) {
    const rect = this.canvas.getBoundingClientRect()
    return { x: e.clientX - rect.left, y: e.clientY - rect.top }
  }

  private pickAt(x: number, y: number) {
    const { frame, viewProj } = this
    if (!frame || !viewProj || this.renderer.lost) return null
    return pickArch(this.renderer, frame, this.store, x, y, this.size, viewProj)
  }

  private pinchState() {
    const [a, b] = [...this.pointers.values()]
    if (!a || !b) return { dist: 1, cx: 0, cy: 0 }
    return { dist: Math.hypot(a.x - b.x, a.y - b.y) || 1, cx: (a.x + b.x) / 2, cy: (a.y + b.y) / 2 }
  }

  private panBy(dx: number, dy: number) {
    if (!this.viewProj) return
    const m = cameraMatrices(this.cam, this.size.w / this.size.h)
    this.cam = pan(this.cam, m.view, pxPerMm(this.size, this.cam.dist), dx, dy)
    this.manual()
    this.invalidate()
  }

  private bind() {
    const c = this.canvas
    this.on('pointerdown', (e) => {
      c.setPointerCapture(e.pointerId)
      const p = this.local(e)
      this.pointers.set(e.pointerId, p)
      this.tween = null
      if (this.pointers.size === 1) this.gesture = { start: p, last: p, moved: 0, time: performance.now(), multi: false }
      else if (this.gesture) {
        this.gesture.multi = true
        this.gesture.pinch = this.pinchState()
      }
    })
    this.on('pointermove', (e) => {
      const p = this.local(e)
      if (!this.pointers.has(e.pointerId)) {
        if (e.pointerType === 'mouse') this.hoverAt(p)
        return
      }
      this.pointers.set(e.pointerId, p)
      const g = this.gesture
      if (!g) return
      if (this.pointers.size >= 2 && g.pinch) {
        // Dois dedos: aproximar pela distância e arrastar pelo ponto médio.
        const now = this.pinchState()
        this.zoomBy(g.pinch.dist / now.dist)
        this.panBy(now.cx - g.pinch.cx, now.cy - g.pinch.cy)
        g.pinch = now
        return
      }
      const dx = p.x - g.last.x
      const dy = p.y - g.last.y
      g.moved += Math.abs(dx) + Math.abs(dy)
      g.last = p
      if (g.moved < TAP_SLOP) return
      if (e.shiftKey || e.buttons === 2) this.panBy(dx, dy)
      else {
        this.cam = orbit(this.cam, dx, dy)
        this.manual()
        this.invalidate()
      }
    })
    this.on('pointerup', (e) => {
      const g = this.gesture
      this.pointers.delete(e.pointerId)
      if (this.pointers.size > 0) return
      this.gesture = null
      this.invalidate()
      // Só o botão principal (ou o toque) seleciona: o direito panorâmica e o do meio não fazem nada.
      if (e.button !== 0 || this.readOnly || !g || g.multi || g.moved >= TAP_SLOP || performance.now() - g.time > TAP_MS || this.structure) return
      const hit = this.pickAt(g.start.x, g.start.y)
      this.handlers.onSelect(hit ? hit.tooth : null, hit ? hit.surface : null)
    })
    this.on('pointercancel', (e) => {
      this.pointers.delete(e.pointerId)
      this.gesture = null
    })
    this.on('pointerleave', () => this.setHover(null))
    this.on('wheel', (e) => {
      // A roda só aproxima depois que a pessoa tocou no modelo (ou com Ctrl, gesto de pinça do
      // trackpad). Antes disso ela continua rolando a página.
      if (document.activeElement !== c && !e.ctrlKey && !e.metaKey) return
      e.preventDefault()
      this.zoomBy(Math.exp(e.deltaY * (e.ctrlKey ? 0.01 : 0.0012)))
    }, { passive: false })
    this.on('contextmenu', e => e.preventDefault())
    this.on('keydown', (e) => {
      if (e.key === '+' || e.key === '=') {
        this.zoomBy(0.88)
        e.preventDefault()
        return
      }
      if (e.key === '-') {
        this.zoomBy(1.14)
        e.preventDefault()
        return
      }
      if (this.structure) {
        if (e.key === 'Escape') this.handlers.onExitStructure()
        return
      }
      if (this.readOnly) return
      if (e.key === 'Escape') {
        this.handlers.onSelect(null, null)
        return
      }
      if (['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(e.key)) {
        e.preventDefault()
        this.handlers.onSelect(nextTooth(this.tooth, e.key as ArrowKey), null)
      }
    })
    this.on('webglcontextlost' as keyof HTMLElementEventMap, (e: Event) => {
      // Sem preventDefault o navegador nunca restaura o contexto.
      e.preventDefault()
      this.store.dropGpu()
      this.restoreTimer = window.setTimeout(() => this.handlers.onError(), CONTEXT_RESTORE_MS)
    })
    this.on('webglcontextrestored' as keyof HTMLElementEventMap, () => {
      this.clearRestoreTimer()
      if (this.recovering) this.recovering.start = performance.now()
      try {
        this.renderer = new Renderer(this.canvas)
        this.store.attach(this.renderer)
        this.badgeKey = ''
        this.resize()
        this.invalidate()
      } catch {
        this.recovering?.done({ ms: null })
        this.recovering = null
        this.handlers.onError()
      }
    })
  }

  private hoverAt(p: { x: number, y: number }) {
    if (this.readOnly || this.hoverPending || this.structure) return
    this.hoverPending = true
    requestAnimationFrame(() => {
      this.hoverPending = false
      if (this.disposed || this.readOnly || this.pointers.size || this.structure) return
      const hit = this.pickAt(p.x, p.y)
      this.setHover(hit ? hit.tooth : null)
    })
  }

  private setHover(tooth: number | null) {
    if (this.hover === tooth) return
    this.hover = tooth
    this.canvas.style.cursor = tooth ? 'pointer' : ''
    this.invalidate()
  }

  private clearRestoreTimer() {
    if (this.restoreTimer !== null) clearTimeout(this.restoreTimer)
    this.restoreTimer = null
  }

  dispose() {
    this.disposed = true
    this.observer.disconnect()
    for (const t of this.timers) clearTimeout(t)
    this.clearRestoreTimer()
    for (const [type, fn] of this.listeners) this.canvas.removeEventListener(type, fn as EventListener)
    this.store.dispose()
    this.renderer.release()
  }
}

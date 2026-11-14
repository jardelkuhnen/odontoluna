/**
 * Renderizador WebGL enxuto (sem biblioteca): malhas indexadas, um shader de
 * superfície com as marcações do odontograma, um shader "raio-X" para o osso,
 * seleção por cor (picking) e tampas de corte por stencil. WebGL 1 e 2.
 * Fica em `gl/`, fora do teste de mutação (ADR 0011, D3); a decisão do que
 * desenhar vem de `scene.ts`.
 */
import { M4 } from '~/utils/odontogram3d/math'
import type { Mat4, Vec3 } from '~/utils/odontogram3d/math'
import type { GhostMaterial, Rgb, SolidMaterial } from '~/utils/odontogram3d/scene'
import type { Mesh } from '~/utils/odontogram3d/mesh'
import { FRAG_CAP, FRAG_GHOST, FRAG_PICK, FRAG_SOLID, VERT, VERT_CAP } from '~/utils/odontogram3d/gl/shaders'

/** Malha na GPU: posição e normal intercaladas (24 bytes por vértice). */
export type GpuMesh = { vbo: WebGLBuffer, count: number } & (
  | { indexed: false }
  | { indexed: true, ibo: WebGLBuffer, type: number }
)

/** Dados que valem para o quadro inteiro. */
export interface FrameUniforms {
  viewProj: Mat4
  eye: Vec3
  light: Vec3
  background: Rgb
  pxPerMm: number
}

/** Material da superfície: o de `scene.ts` mais o corte e o modo plano. */
export interface GlMaterial extends SolidMaterial {
  /** Plano de corte (a, b, c, d): descarta o que está do lado positivo. */
  clip?: readonly [number, number, number, number]
  flat?: boolean
  dim?: number
}

export interface CapQuad {
  /** Seis vértices (dois triângulos) no mundo. */
  vertices: Float32Array
  u: Vec3
  v: Vec3
}

export interface CapMaterial {
  color: Rgb
  colorB?: Rgb
  texture?: boolean
  shade?: number
}

/** Resultado da seleção por cor: `id` do dente (0: nenhum), `face` (−1: sem face) e se algo foi atingido. */
export interface PickHit {
  id: number
  face: number
  hit: boolean
}

export type PickDraw = (mesh: GpuMesh, model: Mat4, id: number, tooth: boolean, crown?: Vec3, table?: readonly [number, number]) => void

interface Program {
  p: WebGLProgram
  /** Local do uniform; `null` se o shader o descartou. O WebGL ignora `null` em `gl.uniform*`. */
  u: (name: string) => WebGLUniformLocation | null
}

const NO_FACES = new Float32Array(20)

const CONTEXT_ATTRS: WebGLContextAttributes = { antialias: true, alpha: false, stencil: true, depth: true, premultipliedAlpha: false }

/** Abre o contexto: WebGL 2 se houver, senão WebGL 1. `getContext` pode lançar (contexto negado). */
function createContext(canvas: HTMLCanvasElement): { gl: WebGLRenderingContext | WebGL2RenderingContext, isGl2: boolean } {
  const open = (type: string) => {
    try {
      return canvas.getContext(type, CONTEXT_ATTRS) as WebGLRenderingContext | WebGL2RenderingContext | null
    } catch {
      return null
    }
  }
  const gl2 = open('webgl2')
  if (gl2) return { gl: gl2, isGl2: true }
  const gl = open('webgl') ?? open('experimental-webgl')
  if (!gl) throw new Error('webgl-unavailable')
  return { gl, isGl2: false }
}

export class Renderer {
  readonly gl: WebGLRenderingContext | WebGL2RenderingContext
  readonly canvas: HTMLCanvasElement
  readonly stencil: boolean
  private readonly uint32: boolean
  private readonly solid: Program
  private readonly ghost: Program
  private readonly pickProg: Program
  private readonly cap: Program
  private readonly capBuffer: WebGLBuffer
  private pickTarget: WebGLFramebuffer | null = null
  private current: Program | null = null
  private frame!: FrameUniforms
  private width = 2
  private height = 2

  constructor(canvas: HTMLCanvasElement) {
    const { gl, isGl2 } = createContext(canvas)
    this.gl = gl
    this.canvas = canvas
    try {
      this.uint32 = isGl2 || !!gl.getExtension('OES_element_index_uint')
      this.stencil = !!gl.getContextAttributes()?.stencil
      this.solid = this.program(VERT, FRAG_SOLID)
      this.ghost = this.program(VERT, FRAG_GHOST)
      this.pickProg = this.program(VERT, FRAG_PICK)
      this.cap = this.program(VERT_CAP, FRAG_CAP)
      this.capBuffer = gl.createBuffer()
      gl.enable(gl.DEPTH_TEST)
      gl.depthFunc(gl.LEQUAL)
    } catch (err) {
      // Shader que não compila: o contexto já foi aberto e ninguém mais o devolve.
      this.release()
      throw err
    }
  }

  private program(vsSrc: string, fsSrc: string): Program {
    const gl = this.gl
    const compile = (type: number, src: string): WebGLShader => {
      const s = gl.createShader(type)
      if (!s) throw new Error('shader: o contexto não criou o shader')
      gl.shaderSource(s, src)
      gl.compileShader(s)
      if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(`shader: ${gl.getShaderInfoLog(s)}`)
      return s
    }
    const p = gl.createProgram()
    gl.attachShader(p, compile(gl.VERTEX_SHADER, vsSrc))
    gl.attachShader(p, compile(gl.FRAGMENT_SHADER, fsSrc))
    gl.bindAttribLocation(p, 0, 'aPos')
    gl.bindAttribLocation(p, 1, 'aNor')
    gl.linkProgram(p)
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error(`link: ${gl.getProgramInfoLog(p)}`)
    const locations = new Map<string, WebGLUniformLocation | null>()
    const count = gl.getProgramParameter(p, gl.ACTIVE_UNIFORMS) as number
    for (let i = 0; i < count; i++) {
      const info = gl.getActiveUniform(p, i)
      if (info) locations.set(info.name.replace(/\[0\]$/, ''), gl.getUniformLocation(p, info.name))
    }
    return { p, u: name => locations.get(name) ?? null }
  }

  /** Sobe a malha para a GPU (posição + normal intercaladas). */
  mesh(geom: Mesh): GpuMesh {
    const gl = this.gl
    let { positions, normals } = geom
    const { indices } = geom
    const count = positions.length / 3
    let indexed = true
    if (count > 65535 && !this.uint32) {
      // Sem índices de 32 bits: desfaz a indexação.
      const p = new Float32Array(indices.length * 3)
      const n = new Float32Array(indices.length * 3)
      for (let k = 0; k < indices.length; k++) {
        const s = indices[k]! * 3
        p.set(positions.subarray(s, s + 3), k * 3)
        n.set(normals.subarray(s, s + 3), k * 3)
      }
      positions = p
      normals = n
      indexed = false
    }
    const total = positions.length / 3
    const data = new Float32Array(total * 6)
    for (let k = 0; k < total; k++) {
      data.set(positions.subarray(k * 3, k * 3 + 3), k * 6)
      data.set(normals.subarray(k * 3, k * 3 + 3), k * 6 + 3)
    }
    const vbo = gl.createBuffer()
    gl.bindBuffer(gl.ARRAY_BUFFER, vbo)
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW)
    if (!indexed) return { vbo, indexed, count: total }
    const small = count <= 65535
    const ibo = gl.createBuffer()
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, ibo)
    gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, small ? new Uint16Array(indices) : indices, gl.STATIC_DRAW)
    return { vbo, indexed, ibo, count: indices.length, type: small ? gl.UNSIGNED_SHORT : gl.UNSIGNED_INT }
  }

  /** O navegador tirou o contexto (aba em segundo plano, GPU reiniciada): nada pode ser desenhado. */
  get lost(): boolean {
    return this.gl.isContextLost()
  }

  /** Devolve o contexto ao navegador, que limita quantos ficam abertos ao mesmo tempo. */
  release(): void {
    if (!this.lost) this.gl.getExtension('WEBGL_lose_context')?.loseContext()
  }

  dispose(mesh: GpuMesh | null | undefined): void {
    if (!mesh) return
    this.gl.deleteBuffer(mesh.vbo)
    if (mesh.indexed) this.gl.deleteBuffer(mesh.ibo)
  }

  /** Ajusta o buffer do canvas ao tamanho em pixels CSS vezes a densidade de pixels. */
  resize(cssWidth: number, cssHeight: number, dpr: number): void {
    const w = Math.max(2, Math.round(cssWidth * dpr))
    const h = Math.max(2, Math.round(cssHeight * dpr))
    if (this.canvas.width !== w || this.canvas.height !== h) {
      this.canvas.width = w
      this.canvas.height = h
    }
    this.width = w
    this.height = h
  }

  /** Começa um quadro na tela. */
  begin(frame: FrameUniforms): void {
    const gl = this.gl
    this.frame = frame
    gl.bindFramebuffer(gl.FRAMEBUFFER, null)
    gl.viewport(0, 0, this.width, this.height)
    const bg = frame.background
    gl.clearColor(bg[0], bg[1], bg[2], 1)
    gl.depthMask(true)
    gl.stencilMask(0xff)
    gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT | gl.STENCIL_BUFFER_BIT)
    gl.disable(gl.BLEND)
    gl.enable(gl.CULL_FACE)
    gl.cullFace(gl.BACK)
    this.current = null
  }

  private use(prog: Program): void {
    const gl = this.gl
    if (this.current === prog) return
    gl.useProgram(prog.p)
    this.current = prog
    gl.uniformMatrix4fv(prog.u('uViewProj'), false, this.frame.viewProj)
    gl.uniform3fv(prog.u('uEye'), this.frame.eye)
    gl.uniform3fv(prog.u('uLight'), this.frame.light)
    gl.uniform1f(prog.u('uPxPerMm'), this.frame.pxPerMm || 4)
  }

  private bind(prog: Program, mesh: GpuMesh, model: Mat4): void {
    const gl = this.gl
    const u = prog.u
    gl.bindBuffer(gl.ARRAY_BUFFER, mesh.vbo)
    gl.enableVertexAttribArray(0)
    gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 24, 0)
    gl.enableVertexAttribArray(1)
    gl.vertexAttribPointer(1, 3, gl.FLOAT, false, 24, 12)
    if (mesh.indexed) gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, mesh.ibo)
    gl.uniformMatrix4fv(u('uModel'), false, model)
    gl.uniformMatrix3fv(u('uNormalMat'), false, M4.normal3(model))
    // Matriz espelhada (dentes do lado oposto) inverte o sentido dos triângulos.
    gl.frontFace(M4.det3(model) < 0 ? gl.CW : gl.CCW)
  }

  private draw(mesh: GpuMesh): void {
    const gl = this.gl
    if (mesh.indexed) gl.drawElements(gl.TRIANGLES, mesh.count, mesh.type, 0)
    else gl.drawArrays(gl.TRIANGLES, 0, mesh.count)
  }

  /** Superfície opaca (ou translúcida, com `alpha`). */
  drawSolid(mesh: GpuMesh, model: Mat4, mat: GlMaterial): void {
    const gl = this.gl
    this.use(this.solid)
    const u = this.solid.u
    this.bind(this.solid, mesh, model)
    gl.uniform3fv(u('uColor'), mat.color)
    gl.uniform3fv(u('uColor2'), mat.color2 ?? mat.color)
    gl.uniform1f(u('uTooth'), mat.tooth ? 1 : 0)
    gl.uniform3fv(u('uCrown'), mat.crown ?? [1, 0, 0])
    gl.uniform2fv(u('uTable'), mat.table ?? [0, 0])
    gl.uniform4fv(u('uFace'), mat.faces ?? NO_FACES)
    gl.uniform4fv(u('uTint'), mat.tint ?? [0, 0, 0, 0])
    gl.uniform3fv(u('uRim'), mat.rim)
    gl.uniform1f(u('uRimK'), mat.rimK ?? 0.5)
    gl.uniform3fv(u('uSel'), mat.sel ?? [0, -1, 0])
    gl.uniform3fv(u('uGold'), mat.gold ?? [1, 0.8, 0.3])
    gl.uniform1f(u('uSpec'), mat.spec ?? 0)
    gl.uniform1f(u('uAlpha'), mat.alpha ?? 1)
    gl.uniform1f(u('uFlat'), mat.flat ? 1 : 0)
    gl.uniform1f(u('uDim'), mat.dim ?? 0)
    if (mat.clip) {
      gl.uniform1f(u('uClipOn'), 1)
      gl.uniform4fv(u('uClip'), mat.clip)
    } else {
      gl.uniform1f(u('uClipOn'), 0)
    }
    this.draw(mesh)
  }

  /** Osso em "raio-X": só a silhueta ganha opacidade. Chamar depois dos opacos, com `blend(true)`. */
  drawGhost(mesh: GpuMesh, model: Mat4, mat: GhostMaterial): void {
    const gl = this.gl
    this.use(this.ghost)
    this.bind(this.ghost, mesh, model)
    gl.uniform3fv(this.ghost.u('uColor'), mat.color)
    gl.uniform3fv(this.ghost.u('uGhost'), mat.ghost)
    this.draw(mesh)
  }

  blend(on: boolean): void {
    const gl = this.gl
    if (on) {
      gl.enable(gl.BLEND)
      gl.blendFuncSeparate(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA)
      gl.depthMask(false)
    } else {
      gl.disable(gl.BLEND)
      gl.depthMask(true)
    }
  }

  cull(mode: 'back' | 'front' | 'none'): void {
    const gl = this.gl
    if (mode === 'none') {
      gl.disable(gl.CULL_FACE)
    } else {
      gl.enable(gl.CULL_FACE)
      gl.cullFace(mode === 'front' ? gl.FRONT : gl.BACK)
    }
  }

  /**
   * Tampa do corte: conta faces de trás e da frente da malha fechada no stencil
   * e pinta o plano onde a contagem não zera (interior do sólido).
   */
  drawCap(meshes: Array<{ mesh: GpuMesh, model: Mat4 }>, plane: readonly [number, number, number, number], quad: CapQuad, mat: CapMaterial): void {
    const gl = this.gl
    if (!this.stencil) return
    gl.clear(gl.STENCIL_BUFFER_BIT)
    gl.enable(gl.STENCIL_TEST)
    gl.colorMask(false, false, false, false)
    gl.depthMask(false)
    gl.disable(gl.DEPTH_TEST)
    gl.disable(gl.CULL_FACE)
    gl.stencilFunc(gl.ALWAYS, 0, 0xff)
    gl.stencilOpSeparate(gl.BACK, gl.KEEP, gl.KEEP, gl.INCR_WRAP)
    gl.stencilOpSeparate(gl.FRONT, gl.KEEP, gl.KEEP, gl.DECR_WRAP)
    this.use(this.solid)
    for (const m of meshes) {
      this.bind(this.solid, m.mesh, m.model)
      const u = this.solid.u
      gl.uniform1f(u('uTooth'), 0)
      gl.uniform1f(u('uClipOn'), 1)
      gl.uniform4fv(u('uClip'), plane)
      gl.uniform1f(u('uFlat'), 1)
      gl.uniform1f(u('uAlpha'), 1)
      gl.uniform3fv(u('uColor'), mat.color)
      this.draw(m.mesh)
    }
    gl.colorMask(true, true, true, true)
    gl.depthMask(true)
    gl.enable(gl.DEPTH_TEST)
    gl.stencilFunc(gl.NOTEQUAL, 0, 0xff)
    gl.stencilOp(gl.KEEP, gl.KEEP, gl.KEEP)
    // A tampa ganha das arestas internas que terminam no mesmo plano (mesma profundidade).
    gl.enable(gl.POLYGON_OFFSET_FILL)
    gl.polygonOffset(-1, -4)
    this.use(this.cap)
    const u = this.cap.u
    gl.bindBuffer(gl.ARRAY_BUFFER, this.capBuffer)
    gl.bufferData(gl.ARRAY_BUFFER, quad.vertices, gl.DYNAMIC_DRAW)
    gl.enableVertexAttribArray(0)
    gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 12, 0)
    gl.disableVertexAttribArray(1)
    gl.uniform3fv(u('uColor'), mat.color)
    gl.uniform3fv(u('uColorB'), mat.colorB ?? mat.color)
    gl.uniform1f(u('uTexture'), mat.texture ? 1 : 0)
    gl.uniform3fv(u('uAxisU'), quad.u)
    gl.uniform3fv(u('uAxisV'), quad.v)
    gl.uniform1f(u('uShade'), mat.shade ?? 1)
    gl.drawArrays(gl.TRIANGLES, 0, 6)
    gl.disable(gl.POLYGON_OFFSET_FILL)
    gl.disable(gl.STENCIL_TEST)
    gl.enable(gl.CULL_FACE)
  }

  /**
   * Descobre o que está sob o ponto (x, y em pixels CSS): desenha a cena num
   * alvo de 1×1 com a projeção ampliada nesse pixel e lê a cor.
   * `drawFn(draw)` recebe a função que desenha cada malha com o seu id.
   */
  pick(x: number, y: number, cssWidth: number, cssHeight: number, viewProj: Mat4, drawFn: (draw: PickDraw) => void): PickHit {
    const gl = this.gl
    if (!this.pickTarget) {
      const fb = gl.createFramebuffer()
      const tex = gl.createTexture()
      const rb = gl.createRenderbuffer()
      gl.bindTexture(gl.TEXTURE_2D, tex)
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, null)
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
      gl.bindRenderbuffer(gl.RENDERBUFFER, rb)
      gl.renderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT16, 1, 1)
      gl.bindFramebuffer(gl.FRAMEBUFFER, fb)
      gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, tex, 0)
      gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, rb)
      this.pickTarget = fb
    }
    // Leva o pixel (nx, ny em NDC) para o centro e amplia até ele cobrir o alvo.
    const nx = (x / cssWidth) * 2 - 1
    const ny = 1 - (y / cssHeight) * 2
    const zoom = M4.mul(M4.scale(cssWidth, cssHeight, 1), M4.translate(-nx, -ny, 0))
    const saved = this.frame
    this.frame = { ...saved, viewProj: M4.mul(zoom, viewProj) }
    gl.bindFramebuffer(gl.FRAMEBUFFER, this.pickTarget)
    gl.viewport(0, 0, 1, 1)
    gl.disable(gl.BLEND)
    gl.depthMask(true)
    gl.enable(gl.DEPTH_TEST)
    gl.enable(gl.CULL_FACE)
    gl.cullFace(gl.BACK)
    gl.clearColor(0, 0, 0, 0)
    gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
    this.current = null
    this.use(this.pickProg)
    drawFn((mesh, model, id, tooth, crown, table) => {
      this.bind(this.pickProg, mesh, model)
      gl.uniform1f(this.pickProg.u('uId'), id)
      gl.uniform1f(this.pickProg.u('uTooth'), tooth ? 1 : 0)
      gl.uniform3fv(this.pickProg.u('uCrown'), crown ?? [1, 0, 0])
      gl.uniform2fv(this.pickProg.u('uTable'), table ?? [0, 0])
      this.draw(mesh)
    })
    const px = new Uint8Array(4)
    gl.readPixels(0, 0, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, px)
    gl.bindFramebuffer(gl.FRAMEBUFFER, null)
    this.frame = saved
    this.current = null
    const [id = 0, face = 0, , alpha = 0] = px
    return { id, face: face - 1, hit: alpha > 0 }
  }
}

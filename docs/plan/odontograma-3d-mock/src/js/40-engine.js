/* ---------------------------------------------------------------------------
 * Renderizador WebGL enxuto (sem biblioteca): malhas indexadas, um shader de
 * superfície com as marcações do odontograma, um shader "raio-X" para o osso,
 * seleção por cor (picking) e tampas de corte por stencil.
 * Funciona em WebGL 1 e 2.
 * ------------------------------------------------------------------------- */

const VERT = `
attribute vec3 aPos;
attribute vec3 aNor;
uniform mat4 uViewProj;
uniform mat4 uModel;
uniform mat3 uNormalMat;
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;
void main() {
  vec4 w = uModel * vec4(aPos, 1.0);
  vWorld = w.xyz;
  vNor = uNormalMat * aNor;
  vLocal = aPos;
  vLocalNor = aNor;
  gl_Position = uViewProj * w;
}`

const PRECISION = `
#ifdef GL_FRAGMENT_PRECISION_HIGH
precision highp float;
#else
precision mediump float;
#endif
`

/* Face do dente, no referencial local:
   0 oclusal/incisal, 1 vestibular (+Z), 2 lingual/palatina, 3 mesial (−X), 4 distal (+X).
   Paredes: pela direção da superfície. Mesa oclusal dos posteriores: pelas cinco zonas
   do diagrama 2D (quadrado central e quatro trapézios), assim uma marcação mesial ou
   distal continua visível de cima, mesmo com o dente vizinho encostado.
   A mesma regra está em JS (`faceAt`) para os testes de unidade. */
const FACE_GLSL = `
uniform vec3 uCrown; /* x: altura da coroa; y: fração a partir da qual é incisal (anteriores) */
uniform vec2 uTable; /* meia-largura da mesa oclusal em X e Z (posteriores); 0 nos anteriores */
float faceOf(vec3 n, vec3 l) {
  if (uTable.x > 0.0) {
    if (n.y > 0.52) {
      vec2 q = l.xz / uTable;
      if (max(abs(q.x), abs(q.y)) < 0.5) return 0.0;
      if (abs(q.y) >= abs(q.x)) return q.y > 0.0 ? 1.0 : 2.0;
      return q.x < 0.0 ? 3.0 : 4.0;
    }
  } else if (n.y > 0.52 || l.y > uCrown.x * uCrown.y) {
    return 0.0;
  }
  if (abs(n.z) >= abs(n.x)) return n.z > 0.0 ? 1.0 : 2.0;
  return n.x < 0.0 ? 3.0 : 4.0;
}
/* Distância (aprox.) até a divisa entre faces, para desenhar o contorno da seleção. */
float faceEdge(vec3 n, vec3 l) {
  if (uTable.x > 0.0 && n.y > 0.52) {
    vec2 q = abs(l.xz / uTable);
    float m = max(q.x, q.y);
    return m < 0.5 ? (0.5 - m) * 0.9 : min((m - 0.5) * 0.9, abs(q.y - q.x) * 0.6);
  }
  float e = abs(abs(n.z) - abs(n.x)) * 0.7;
  if (uTable.x <= 0.0) {
    e = n.y > 0.52 ? abs(n.y - 0.52) : min(e, abs(n.y - 0.52));
    e = min(e, abs(l.y - uCrown.x * uCrown.y) * 0.25);
  }
  return e;
}`

const FRAG_SOLID = PRECISION + FACE_GLSL + `
uniform vec3 uEye;
uniform vec3 uLight;
uniform vec3 uColor;
uniform vec3 uColor2;
uniform float uTooth;
uniform vec4 uFace[5];
uniform vec4 uTint;
uniform vec3 uRim;
uniform float uRimK;
uniform vec3 uSel;      /* x: 1 selecionado, 0.5 sob o cursor; y: face selecionada (−1: nenhuma) */
uniform vec3 uGold;
uniform vec4 uClip;
uniform float uClipOn;
uniform float uAlpha;
uniform float uSpec;
uniform float uFlat;
uniform float uPxPerMm;
uniform float uDim;
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;

float pattern(float kind, float face, vec3 l, float top) {
  if (kind < 1.5) return 1.0;                               /* restauração: sólido */
  vec2 uv = (top > 0.5 || face < 0.5) ? l.xz : (face < 2.5 ? l.xy : l.zy);
  float m;
  if (kind < 2.5) {                                         /* cárie: listras a 45° */
    float s = fract((uv.x + uv.y) * 0.5);
    m = smoothstep(0.42, 0.5, s) - smoothstep(0.92, 1.0, s);
    m = 1.0 - m;
  } else {                                                  /* selante: pontos */
    vec2 g = fract(uv * 0.62) - 0.5;
    m = 1.0 - smoothstep(0.26, 0.34, length(g));
  }
  /* De longe o padrão vira ruído: cai para um meio-tom. */
  return mix(0.55, m, smoothstep(1.6, 4.0, uPxPerMm));
}

void main() {
  if (uClipOn > 0.5 && dot(vWorld, uClip.xyz) + uClip.w > 0.0) discard;
  vec3 base = uColor;
  float crown = 0.0;
  float face = -1.0;
  vec3 ln = normalize(vLocalNor);
  if (uTooth > 0.5) {
    crown = smoothstep(-0.2, 0.12, vLocal.y);
    base = mix(uColor2, uColor, crown);
    if (vLocal.y > 0.0) {
      face = faceOf(ln, vLocal);
      if (uTint.a > 0.0) {
        float margin = 1.0 - smoothstep(0.55, 0.8, vLocal.y);
        base = mix(base, uTint.rgb, max(uTint.a, margin));
      }
      for (int i = 0; i < 5; i++) {
        if (abs(face - float(i)) < 0.5 && uFace[i].a > 0.5) {
          base = mix(base, uFace[i].rgb, pattern(uFace[i].a, face, vLocal, step(0.52, ln.y)));
        }
      }
    }
  }
  if (uFlat > 0.5 || !gl_FrontFacing && uClipOn > 0.5) {
    gl_FragColor = vec4(base * (uFlat > 0.5 ? 1.0 : 0.82), uAlpha);
    return;
  }
  vec3 N = normalize(vNor);
  if (!gl_FrontFacing) N = -N;
  vec3 V = normalize(uEye - vWorld);
  float diff = clamp(dot(N, uLight) * 0.5 + 0.5, 0.0, 1.0);
  diff *= diff;
  float hemi = N.y * 0.5 + 0.5;
  vec3 col = base * (0.50 + 0.16 * hemi + 0.44 * diff);
  float fres = 1.0 - max(dot(N, V), 0.0);
  float rim = fres * fres * fres;
  col = mix(col, uRim, rim * uRimK);
  col += uSpec * pow(max(dot(N, normalize(uLight + V)), 0.0), 56.0);
  if (uSel.x > 0.25) {
    col = mix(col, uGold, clamp(fres * fres * 1.5, 0.0, 1.0) * (uSel.x > 0.75 ? 0.95 : 0.5));
    if (uSel.x > 0.75 && face > -0.5) {
      float edge = faceEdge(ln, vLocal);
      float onFace = abs(face - uSel.y) < 0.5 ? 1.0 : 0.0;
      col = mix(col, uGold, (1.0 - smoothstep(0.03, 0.075, edge)) * 0.75);
      col = mix(col, uGold, onFace * 0.22);
    }
  }
  col = mix(col, vec3(dot(col, vec3(0.33))) * 0.9 + uRim * 0.1, uDim);
  gl_FragColor = vec4(col, uAlpha);
}`

const FRAG_GHOST = PRECISION + `
uniform vec3 uEye;
uniform vec3 uColor;
uniform vec3 uGhost; /* x: opacidade de frente, y: na silhueta, z: expoente */
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;
void main() {
  vec3 N = normalize(vNor);
  vec3 V = normalize(uEye - vWorld);
  float f = pow(1.0 - abs(dot(N, V)), uGhost.z);
  gl_FragColor = vec4(uColor, mix(uGhost.x, uGhost.y, f));
}`

const FRAG_PICK = PRECISION + FACE_GLSL + `
uniform float uId;
uniform float uTooth;
varying vec3 vWorld;
varying vec3 vNor;
varying vec3 vLocal;
varying vec3 vLocalNor;
void main() {
  float face = 0.0;
  if (uTooth > 0.5 && vLocal.y > 0.0) face = faceOf(normalize(vLocalNor), vLocal) + 1.0;
  gl_FragColor = vec4(uId / 255.0, face / 255.0, 0.0, 1.0);
}`

const VERT_CAP = `
attribute vec3 aPos;
uniform mat4 uViewProj;
varying vec3 vWorld;
void main() { vWorld = aPos; gl_Position = uViewProj * vec4(aPos, 1.0); }`

const FRAG_CAP = PRECISION + `
uniform vec3 uColor;
uniform vec3 uColorB;
uniform float uTexture;  /* 1: osso esponjoso (trabéculas) */
uniform vec3 uAxisU;
uniform vec3 uAxisV;
uniform float uShade;
varying vec3 vWorld;
void main() {
  vec3 col = uColor;
  if (uTexture > 0.5) {
    vec2 uv = vec2(dot(vWorld, uAxisU), dot(vWorld, uAxisV)) * 0.9;
    vec2 cell = floor(uv);
    vec2 f = fract(uv) - 0.5;
    float h = fract(sin(dot(cell, vec2(127.1, 311.7))) * 43758.5453);
    vec2 o = (vec2(h, fract(h * 57.3)) - 0.5) * 0.5;
    float r = 0.18 + 0.16 * fract(h * 13.7);
    col = mix(uColorB, col, smoothstep(r - 0.06, r + 0.06, length(f - o)));
  }
  gl_FragColor = vec4(col * uShade, 1.0);
}`

class Renderer {
  constructor(canvas) {
    const attrs = { antialias: true, alpha: false, stencil: true, depth: true, premultipliedAlpha: false }
    let gl = null
    try { gl = canvas.getContext('webgl2', attrs) } catch (e) { gl = null }
    this.gl2 = !!gl
    if (!gl) {
      try { gl = canvas.getContext('webgl', attrs) || canvas.getContext('experimental-webgl', attrs) } catch (e) { gl = null }
    }
    if (!gl) throw new Error('webgl-unavailable')
    this.gl = gl
    this.canvas = canvas
    this.uint32 = this.gl2 || !!gl.getExtension('OES_element_index_uint')
    this.stencil = !!(gl.getContextAttributes() || {}).stencil
    this.solid = this.program(VERT, FRAG_SOLID)
    this.ghost = this.program(VERT, FRAG_GHOST)
    this.pickProg = this.program(VERT, FRAG_PICK)
    this.cap = this.program(VERT_CAP, FRAG_CAP)
    this.capBuffer = gl.createBuffer()
    this.pickTarget = null
    gl.enable(gl.DEPTH_TEST)
    gl.depthFunc(gl.LEQUAL)
  }

  program(vsSrc, fsSrc) {
    const gl = this.gl
    const compile = (type, src) => {
      const s = gl.createShader(type)
      gl.shaderSource(s, src)
      gl.compileShader(s)
      if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error('shader: ' + gl.getShaderInfoLog(s))
      return s
    }
    const p = gl.createProgram()
    gl.attachShader(p, compile(gl.VERTEX_SHADER, vsSrc))
    gl.attachShader(p, compile(gl.FRAGMENT_SHADER, fsSrc))
    gl.bindAttribLocation(p, 0, 'aPos')
    gl.bindAttribLocation(p, 1, 'aNor')
    gl.linkProgram(p)
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error('link: ' + gl.getProgramInfoLog(p))
    const u = {}
    const count = gl.getProgramParameter(p, gl.ACTIVE_UNIFORMS)
    for (let i = 0; i < count; i++) {
      const info = gl.getActiveUniform(p, i)
      const name = info.name.replace(/\[0\]$/, '')
      u[name] = gl.getUniformLocation(p, info.name)
    }
    return { p, u }
  }

  /** Sobe a malha para a GPU (posição + normal intercaladas). */
  mesh(geom) {
    const gl = this.gl
    let { positions, normals, indices } = geom
    const count = positions.length / 3
    let indexed = true
    if (count > 65535 && !this.uint32) {
      // Sem índices de 32 bits: desfaz a indexação.
      const p = new Float32Array(indices.length * 3), n = new Float32Array(indices.length * 3)
      for (let k = 0; k < indices.length; k++) {
        const s = indices[k] * 3
        p[k * 3] = positions[s]; p[k * 3 + 1] = positions[s + 1]; p[k * 3 + 2] = positions[s + 2]
        n[k * 3] = normals[s]; n[k * 3 + 1] = normals[s + 1]; n[k * 3 + 2] = normals[s + 2]
      }
      positions = p; normals = n; indexed = false
    }
    const total = positions.length / 3
    const data = new Float32Array(total * 6)
    for (let k = 0; k < total; k++) {
      data[k * 6] = positions[k * 3]; data[k * 6 + 1] = positions[k * 3 + 1]; data[k * 6 + 2] = positions[k * 3 + 2]
      data[k * 6 + 3] = normals[k * 3]; data[k * 6 + 4] = normals[k * 3 + 1]; data[k * 6 + 5] = normals[k * 3 + 2]
    }
    const vbo = gl.createBuffer()
    gl.bindBuffer(gl.ARRAY_BUFFER, vbo)
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW)
    const out = { vbo, indexed, count: indexed ? indices.length : total }
    if (indexed) {
      const small = count <= 65535
      out.ibo = gl.createBuffer()
      gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, out.ibo)
      gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, small ? new Uint16Array(indices) : indices, gl.STATIC_DRAW)
      out.type = small ? gl.UNSIGNED_SHORT : gl.UNSIGNED_INT
    }
    return out
  }

  dispose(mesh) {
    if (!mesh) return
    this.gl.deleteBuffer(mesh.vbo)
    if (mesh.ibo) this.gl.deleteBuffer(mesh.ibo)
  }

  resize(cssWidth, cssHeight, dpr) {
    const w = Math.max(2, Math.round(cssWidth * dpr)), h = Math.max(2, Math.round(cssHeight * dpr))
    if (this.canvas.width !== w || this.canvas.height !== h) { this.canvas.width = w; this.canvas.height = h }
    this.width = w; this.height = h
  }

  /** Começa um quadro na tela. `frame`: { viewProj, eye, light, background, pxPerMm }. */
  begin(frame) {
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

  use(prog) {
    const gl = this.gl
    if (this.current !== prog) {
      gl.useProgram(prog.p)
      this.current = prog
      if (prog.u.uViewProj) gl.uniformMatrix4fv(prog.u.uViewProj, false, this.frame.viewProj)
      if (prog.u.uEye) gl.uniform3fv(prog.u.uEye, this.frame.eye)
      if (prog.u.uLight) gl.uniform3fv(prog.u.uLight, this.frame.light)
      if (prog.u.uPxPerMm) gl.uniform1f(prog.u.uPxPerMm, this.frame.pxPerMm || 4)
    }
  }

  bind(mesh, model) {
    const gl = this.gl, u = this.current.u
    gl.bindBuffer(gl.ARRAY_BUFFER, mesh.vbo)
    gl.enableVertexAttribArray(0)
    gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 24, 0)
    gl.enableVertexAttribArray(1)
    gl.vertexAttribPointer(1, 3, gl.FLOAT, false, 24, 12)
    if (mesh.indexed) gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, mesh.ibo)
    gl.uniformMatrix4fv(u.uModel, false, model)
    if (u.uNormalMat) gl.uniformMatrix3fv(u.uNormalMat, false, M4.normal3(model))
    // Matriz espelhada (dentes do lado oposto) inverte o sentido dos triângulos.
    gl.frontFace(M4.det3(model) < 0 ? gl.CW : gl.CCW)
  }

  draw(mesh) {
    const gl = this.gl
    if (mesh.indexed) gl.drawElements(gl.TRIANGLES, mesh.count, mesh.type, 0)
    else gl.drawArrays(gl.TRIANGLES, 0, mesh.count)
  }

  /**
   * Superfície opaca (ou translúcida, com `alpha`). `mat`:
   * color, color2 (raiz), tooth, crown [altura, fração incisal], faces [5×vec4],
   * tint, rim, rimK, sel [nível, face], gold, spec, alpha, clip, flat, dim.
   */
  drawSolid(mesh, model, mat) {
    const gl = this.gl
    this.use(this.solid)
    const u = this.solid.u
    this.bind(mesh, model)
    gl.uniform3fv(u.uColor, mat.color)
    gl.uniform3fv(u.uColor2, mat.color2 || mat.color)
    gl.uniform1f(u.uTooth, mat.tooth ? 1 : 0)
    gl.uniform3fv(u.uCrown, mat.crown || [1, 0, 0])
    gl.uniform2fv(u.uTable, mat.table || [0, 0])
    gl.uniform4fv(u.uFace, mat.faces || NO_FACES)
    gl.uniform4fv(u.uTint, mat.tint || [0, 0, 0, 0])
    gl.uniform3fv(u.uRim, mat.rim)
    gl.uniform1f(u.uRimK, mat.rimK ?? 0.5)
    gl.uniform3fv(u.uSel, mat.sel || [0, -1, 0])
    gl.uniform3fv(u.uGold, mat.gold || [1, 0.8, 0.3])
    gl.uniform1f(u.uSpec, mat.spec ?? 0)
    gl.uniform1f(u.uAlpha, mat.alpha ?? 1)
    gl.uniform1f(u.uFlat, mat.flat ? 1 : 0)
    gl.uniform1f(u.uDim, mat.dim ?? 0)
    if (mat.clip) { gl.uniform1f(u.uClipOn, 1); gl.uniform4fv(u.uClip, mat.clip) } else gl.uniform1f(u.uClipOn, 0)
    this.draw(mesh)
  }

  /** Osso em "raio-X": só a silhueta ganha opacidade. Chamar depois dos opacos. */
  drawGhost(mesh, model, mat) {
    const gl = this.gl
    this.use(this.ghost)
    this.bind(mesh, model)
    gl.uniform3fv(this.ghost.u.uColor, mat.color)
    gl.uniform3fv(this.ghost.u.uGhost, mat.ghost)
    this.draw(mesh)
  }

  blend(on) {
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

  cull(mode) {
    const gl = this.gl
    if (mode === 'none') gl.disable(gl.CULL_FACE)
    else { gl.enable(gl.CULL_FACE); gl.cullFace(mode === 'front' ? gl.FRONT : gl.BACK) }
  }

  /**
   * Tampa do corte: conta faces de trás e da frente da malha fechada no stencil
   * e pinta o plano onde a contagem não zera (interior do sólido).
   */
  drawCap(meshes, plane, quad, mat) {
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
      this.bind(m.mesh, m.model)
      const u = this.solid.u
      gl.uniform1f(u.uTooth, 0)
      gl.uniform1f(u.uClipOn, 1)
      gl.uniform4fv(u.uClip, plane)
      gl.uniform1f(u.uFlat, 1)
      gl.uniform1f(u.uAlpha, 1)
      gl.uniform3fv(u.uColor, mat.color)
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
    gl.uniform3fv(u.uColor, mat.color)
    gl.uniform3fv(u.uColorB, mat.colorB || mat.color)
    gl.uniform1f(u.uTexture, mat.texture ? 1 : 0)
    gl.uniform3fv(u.uAxisU, quad.u)
    gl.uniform3fv(u.uAxisV, quad.v)
    gl.uniform1f(u.uShade, mat.shade ?? 1)
    gl.drawArrays(gl.TRIANGLES, 0, 6)
    gl.disable(gl.POLYGON_OFFSET_FILL)
    gl.disable(gl.STENCIL_TEST)
    gl.enable(gl.CULL_FACE)
  }

  /**
   * Descobre o que está sob o ponto (x, y em pixels CSS): desenha a cena num
   * alvo de 1×1 com a projeção ampliada nesse pixel e lê a cor.
   * `drawFn(drawPick)` recebe a função que desenha cada malha com seu id.
   */
  pick(x, y, cssWidth, cssHeight, viewProj, drawFn) {
    const gl = this.gl
    if (!this.pickTarget) {
      const fb = gl.createFramebuffer(), tex = gl.createTexture(), rb = gl.createRenderbuffer()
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
    const nx = (x / cssWidth) * 2 - 1, ny = 1 - (y / cssHeight) * 2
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
      this.bind(mesh, model)
      gl.uniform1f(this.pickProg.u.uId, id)
      gl.uniform1f(this.pickProg.u.uTooth, tooth ? 1 : 0)
      gl.uniform3fv(this.pickProg.u.uCrown, crown || [1, 0, 0])
      gl.uniform2fv(this.pickProg.u.uTable, table || [0, 0])
      this.draw(mesh)
    })
    const px = new Uint8Array(4)
    gl.readPixels(0, 0, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, px)
    gl.bindFramebuffer(gl.FRAMEBUFFER, null)
    this.frame = saved
    this.current = null
    return { id: px[0], face: px[1] - 1, hit: px[3] > 0 }
  }
}

const NO_FACES = new Float32Array(20)

/**
 * Mesma regra de `faceOf` do shader, para teste de unidade e uso fora da GPU.
 * `n`: normal local; `p`: ponto local; `crown`: { height, incisalFrom, table }.
 */
function faceAt(n, p, crown) {
  if (crown.table) {
    if (n[1] > 0.52) {
      const qx = p[0] / crown.table[0], qz = p[2] / crown.table[1]
      if (Math.max(Math.abs(qx), Math.abs(qz)) < 0.5) return 'occlusal'
      if (Math.abs(qz) >= Math.abs(qx)) return qz > 0 ? 'buccal' : 'lingual'
      return qx < 0 ? 'mesial' : 'distal'
    }
  } else if (n[1] > 0.52 || p[1] > crown.height * crown.incisalFrom) return 'occlusal'
  if (Math.abs(n[2]) >= Math.abs(n[0])) return n[2] > 0 ? 'buccal' : 'lingual'
  return n[0] < 0 ? 'mesial' : 'distal'
}
const FACE_ORDER = ['occlusal', 'buccal', 'lingual', 'mesial', 'distal']

/** Câmera orbital: gira em torno de `target`. Ângulos em radianos, distância em mm. */
class OrbitCamera {
  constructor() { this.target = [0, 0, 0]; this.yaw = 0; this.pitch = 0; this.dist = 300; this.fov = 26 * DEG }
  eye() {
    const cp = Math.cos(this.pitch)
    return [this.target[0] + this.dist * Math.sin(this.yaw) * cp, this.target[1] + this.dist * Math.sin(this.pitch), this.target[2] + this.dist * Math.cos(this.yaw) * cp]
  }
  matrices(aspect) {
    const eye = this.eye()
    const view = M4.lookAt(eye, this.target, [0, 1, 0])
    const proj = M4.perspective(this.fov, aspect, Math.max(2, this.dist * 0.08), this.dist + 700)
    return { eye, view, proj, viewProj: M4.mul(proj, view) }
  }
  state() { return { target: [...this.target], yaw: this.yaw, pitch: this.pitch, dist: this.dist } }
  set(s) { this.target = [...s.target]; this.yaw = s.yaw; this.pitch = s.pitch; this.dist = s.dist }
}

/* ---------------------------------------------------------------------------
 * Vista 3D do odontograma. Equivale ao componente `Odontogram3D.vue`:
 * recebe as marcações e a seleção, desenha, e avisa quando um dente ou uma
 * face é escolhido (`onSelect(tooth, surface)`), como `OdontogramArch`.
 * Dois modos: a arcada no crânio e a estrutura de um dente em corte.
 * ------------------------------------------------------------------------- */

const PATTERN = { restoration: 1, cavity: 2, sealant: 3 }

/** Vistas prontas. Ângulos em graus; `radius` é o raio (mm) que precisa caber na tela. */
const PRESETS = {
  default: { yaw: 24, pitch: 5, target: [0, 3, -24], radius: 52 },
  front: { yaw: 0, pitch: 3, target: [0, 3, -20], radius: 46 },
  right: { yaw: -76, pitch: 3, target: [0, 4, -30], radius: 46 },
  left: { yaw: 76, pitch: 3, target: [0, 4, -30], radius: 46 },
  upper: { yaw: 0, pitch: -86, target: [0, 6, -26], radius: 38, only: 'upper' },
  lower: { yaw: 0, pitch: 77, target: [0, -8, -29], radius: 38, only: 'lower' },
  skull: { yaw: 28, pitch: 6, target: [0, 62, -78], radius: 132 }
}

/** Resolve qualquer cor CSS (inclusive `var(--token)`) para [r, g, b] em 0..1. */
function makeColorReader(host) {
  const probe = document.createElement('span')
  probe.style.display = 'none'
  host.appendChild(probe)
  return (value) => {
    probe.style.color = ''
    probe.style.color = value
    const text = getComputedStyle(probe).color
    const nums = (text.match(/-?\d*\.?\d+(e-?\d+)?/g) || []).map(Number)
    if (text.startsWith('color(')) return [nums[0], nums[1], nums[2]]
    return [nums[0] / 255, nums[1] / 255, nums[2] / 255]
  }
}

const mixColor = (a, b, t) => [mix(a[0], b[0], t), mix(a[1], b[1], t), mix(a[2], b[2], t)]

class Odontogram3D {
  constructor(stage, handlers = {}) {
    this.stage = stage
    this.canvas = stage.querySelector('canvas')
    this.overlay = stage.querySelector('[data-overlay]')
    this.handlers = handlers
    this.state = {
      marks: [], tooth: null, surface: null, hover: null,
      bone: 'xray', jaw: 5, only: null, numbers: true,
      mode: 'arch', structure: null
    }
    this.cam = new OrbitCamera()
    this.reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    this.geo = {}       // geometria em memória (para reenviar se o contexto WebGL cair)
    this.gpu = {}       // buffers na GPU
    this.info = {}      // por dente: o que desenhar a partir das marcações
    this.labels = new Map()
    this.badges = new Map()
    this.pointers = new Map()
    this.dirty = true
    this.frameRequested = false
    this.boneReady = false
    this.size = { w: 2, h: 2 }
  }

  /** Cria o contexto, os dentes e a primeira imagem; o osso vem em seguida. */
  start() {
    try { this.renderer = new Renderer(this.canvas) } catch (e) { return false }
    this.readColor = makeColorReader(this.stage)
    this.readPalette()
    this.layout = layoutTeeth()
    this.byTooth = new Map(this.layout.map((t, i) => [t.tooth, { ...t, index: i }]))
    this.layout = [...this.byTooth.values()]
    this.buildOverlay()
    this.bindEvents()
    this.refreshInfo()
    this.resize()
    this.applyPreset('default', false)
    this.invalidate()
    // O osso é a parte cara: gera depois da primeira imagem, em duas fatias.
    setTimeout(() => {
      this.geo.skull = buildSkullMesh(this.layout)
      this.invalidate()
      setTimeout(() => {
        this.geo.mandible = buildMandibleMesh(this.layout)
        this.boneReady = true
        this.invalidate()
        if (this.handlers.onReady) this.handlers.onReady()
      }, 30)
    }, 60)
    return true
  }

  /* --- Paleta: lida dos tokens CSS, relida quando o tema muda --------------- */

  readPalette() {
    const c = name => this.readColor(`var(${name})`)
    this.pal = {
      canvas: c('--color-odo-canvas'), tooth: c('--color-odo-tooth'), root: c('--color-odo-root'),
      outline: c('--color-odo-outline'), gold: c('--color-odo-gold'), bone: c('--color-odo-bone'),
      existing: c('--color-info-accent'), planned: c('--color-danger-accent'),
      enamel: c('--color-anat-enamel'), dentin: c('--color-anat-dentin'), pulp: c('--color-anat-pulp'),
      cementum: c('--color-anat-cementum'), ligament: c('--color-anat-ligament'),
      anatBone: c('--color-anat-bone'), anatPore: c('--color-anat-bone-pore'), gum: c('--color-anat-gum')
    }
  }

  themeChanged() { this.readPalette(); this.refreshInfo(); this.invalidate() }

  /* --- Malhas --------------------------------------------------------------- */

  mesh(key, build) {
    if (!this.gpu[key]) {
      if (!this.geo[key]) this.geo[key] = build()
      this.gpu[key] = this.renderer.mesh(this.geo[key])
    }
    return this.gpu[key]
  }

  toothMesh(t) { return this.mesh(`tooth-${t.arch}${t.pos}`, () => buildToothMesh(t.spec)) }
  crownMesh(t) { return this.mesh(`crown-${t.arch}${t.pos}`, () => buildCrown(t.spec, DETAIL.arch)) }
  implantMesh(t) { return this.mesh(`implant-${t.arch}${t.pos}`, () => buildImplantMesh(t.spec)) }
  bracketMesh(t) { return this.mesh(`bracket-${t.arch}${t.pos}`, () => buildBracketMesh(t.spec)) }
  bandMesh(t) { return this.mesh(`band-${t.arch}${t.pos}`, () => buildBandMesh(t.spec)) }

  /* --- Estado vindo de fora (props do componente) --------------------------- */

  setMarks(marks) { this.state.marks = marks; this.refreshInfo(); this.invalidate() }

  setSelection(tooth, surface) {
    this.state.tooth = tooth; this.state.surface = surface
    this.invalidate()
  }

  setBone(mode) { this.state.bone = mode; this.invalidate() }
  setJaw(deg) { this.state.jaw = deg; this.invalidate() }
  setNumbers(on) { this.state.numbers = on; this.invalidate() }

  /** Traduz as marcações de cada dente em cores e padrões para o shader. */
  refreshInfo() {
    const { marks } = this.state
    for (const t of this.layout) {
      const state = toothState(marks, t.tooth), ortho = toothOrtho(marks, t.tooth)
      const faces = new Float32Array(20)
      FACE_ORDER.forEach((surface, i) => {
        const top = surfaceMarks(marks, t.tooth, surface)[0]
        if (!top) return
        faces.set([...this.pal[top.status], PATTERN[top.kind]], i * 4)
      })
      this.info[t.tooth] = {
        state, ortho, faces,
        stateColor: state ? this.pal[state.status] : null,
        orthoColor: ortho ? this.pal[ortho.status] : null,
        marked: marksOfTooth(marks, t.tooth).length > 0
      }
    }
    this.syncBadges()
  }

  /* --- Câmera --------------------------------------------------------------- */

  /** Distância para um raio caber, respeitando o lado mais apertado da tela. */
  fitDistance(radius) { return radius / Math.sin(this.halfAngle(this.size)) }

  applyPreset(name, animate = true) {
    const p = PRESETS[name]
    this.state.only = p.only || null
    let pitch = p.pitch
    const target = [...p.target]
    // A vista inferior olha de frente para o plano oclusal, que gira com a abertura.
    if (name === 'lower') pitch = 90 - (this.state.jaw + OCCLUSAL_TILT / DEG) - 1
    // Em tela alta sobra espaço vertical: sobe o alvo para caber mais crânio em vez de fundo vazio.
    else if (name !== 'upper') target[1] += 0.5 * Math.max(0, p.radius * (this.size.h / this.size.w) - p.radius)
    this.flyTo({ target, yaw: p.yaw * DEG, pitch: pitch * DEG, dist: this.fitDistance(p.radius) }, animate)
    this.preset = name
  }

  flyTo(to, animate = true) {
    if (!animate || this.reducedMotion) { this.cam.set(to); this.tween = null; this.invalidate(); return }
    this.tween = { from: this.cam.state(), to, start: performance.now(), dur: 150 }
    this.invalidate()
  }

  stepTween(now) {
    const tw = this.tween
    if (!tw) return
    const k = clamp((now - tw.start) / tw.dur, 0, 1), e = k * k * (3 - 2 * k)
    let dy = tw.to.yaw - tw.from.yaw
    dy = ((dy + Math.PI) % (2 * Math.PI) + 2 * Math.PI) % (2 * Math.PI) - Math.PI
    this.cam.set({
      target: V3.lerp(tw.from.target, tw.to.target, e), yaw: tw.from.yaw + dy * e,
      pitch: mix(tw.from.pitch, tw.to.pitch, e), dist: mix(tw.from.dist, tw.to.dist, e)
    })
    if (k >= 1) this.tween = null
    this.dirty = this.dirty || k < 1
  }

  zoomBy(factor) {
    const lo = this.state.mode === 'structure' ? 30 : 90, hi = this.state.mode === 'structure' ? 320 : 1400
    this.cam.dist = clamp(this.cam.dist * factor, lo, hi)
    this.invalidate()
  }

  /* --- Laço de desenho ------------------------------------------------------- */

  invalidate() {
    this.dirty = true
    if (this.frameRequested) return
    this.frameRequested = true
    requestAnimationFrame((now) => {
      this.frameRequested = false
      if (!this.dirty || !this.renderer) return
      this.dirty = false
      this.stepTween(now)
      this.render()
      if (this.dirty) this.invalidate()
    })
  }

  /** Meio-ângulo útil da câmera para um tamanho de tela (o lado mais apertado manda). */
  halfAngle(size) {
    return Math.min(this.cam.fov / 2, Math.atan(Math.tan(this.cam.fov / 2) * (size.w / size.h)))
  }

  resize() {
    const rect = this.stage.getBoundingClientRect()
    if (rect.width < 2 || rect.height < 2) return
    const before = this.size
    this.size = { w: rect.width, h: rect.height }
    this.renderer.resize(rect.width, rect.height, Math.min(window.devicePixelRatio || 1, 2))
    // Girar o celular ou abrir a apresentação muda a proporção: preserva o tamanho aparente.
    if (before.w > 2) this.cam.dist *= Math.sin(this.halfAngle(before)) / Math.sin(this.halfAngle(this.size))
    this.invalidate()
  }

  frame() {
    const m = this.cam.matrices(this.size.w / this.size.h)
    const right = [m.view[0], m.view[4], m.view[8]], up = [m.view[1], m.view[5], m.view[9]]
    const back = V3.norm(V3.sub(m.eye, this.cam.target))
    // Luz presa à câmera, vindo de cima e da esquerda.
    const light = V3.norm(V3.add(V3.add(V3.scale(right, -0.4), V3.scale(up, 0.6)), V3.scale(back, 0.75)))
    const pxPerMm = (this.size.h / 2) / (Math.tan(this.cam.fov / 2) * this.cam.dist)
    return { ...m, light, background: this.pal.canvas, pxPerMm }
  }

  render() {
    this.view = this.frame()
    this.renderer.begin(this.view)
    if (this.state.mode === 'structure') this.renderStructure()
    else this.renderArch()
    this.updateOverlay()
  }

  /* --- Arcada ---------------------------------------------------------------- */

  jawModels() {
    return { upper: ARCH_TO_SKULL, lower: M4.mul(ARCH_TO_SKULL, jawMatrix(this.state.jaw * DEG)) }
  }

  visible(t) { return !this.state.only || this.state.only === t.arch }

  toothMaterial(t, info) {
    const { pal, state } = this
    const selected = state.tooth === t.tooth, hover = state.hover === t.tooth
    const mat = {
      color: pal.tooth, color2: pal.root, tooth: true, faces: info.faces, ...crownParams(t.spec),
      rim: pal.outline, rimK: 0.5, spec: 0.2, gold: pal.gold,
      sel: [selected ? 1 : hover ? 0.5 : 0, selected && state.surface ? FACE_ORDER.indexOf(state.surface) : -1, 0]
    }
    if (info.state?.kind === 'crown') mat.tint = [...info.stateColor, 0.42]
    if (info.state?.kind === 'extraction_indicated') {
      mat.color = mixColor(pal.tooth, info.stateColor, 0.2); mat.color2 = mixColor(pal.root, info.stateColor, 0.2)
      mat.rim = info.stateColor; mat.rimK = 0.85
    }
    return mat
  }

  renderArch() {
    const r = this.renderer, { pal, state } = this
    const models = this.jawModels()
    const translucent = []
    for (const t of this.layout) {
      t.model = M4.mul(t.upper ? models.upper : models.lower, t.local)
      if (!this.visible(t)) continue
      const info = this.info[t.tooth]
      const mat = this.toothMaterial(t, info)
      const kind = info.state?.kind
      if (kind === 'absent') { translucent.push([this.toothMesh(t), t.model, { ...mat, alpha: 0.16, spec: 0 }]); continue }
      if (kind === 'implant') {
        // Implante: parafuso e pilar na cor da situação; a coroa fica translúcida enquanto é plano.
        r.drawSolid(this.implantMesh(t), t.model, { color: mixColor(info.stateColor, [0.62, 0.62, 0.64], 0.3), rim: pal.outline, rimK: 0.35, spec: 0.4 })
        if (info.state.status === 'planned') translucent.push([this.crownMesh(t), t.model, { ...mat, alpha: 0.34 }])
        else r.drawSolid(this.crownMesh(t), t.model, mat)
      } else r.drawSolid(this.toothMesh(t), t.model, mat)
      if (info.ortho) {
        const mesh = info.ortho.kind === 'bracket' ? this.bracketMesh(t) : this.bandMesh(t)
        r.drawSolid(mesh, t.model, { color: info.orthoColor, rim: pal.outline, rimK: 0.3, spec: 0.35 })
      }
    }
    const showUpper = state.only !== 'lower', showLower = state.only !== 'upper'
    const boneMat = { color: pal.bone, rim: pal.outline, rimK: 0.45, spec: 0.04 }
    if (state.bone === 'solid') {
      if (showUpper && this.geo.skull) r.drawSolid(this.mesh('skull'), M4.ident(), boneMat)
      if (showLower && this.geo.mandible) r.drawSolid(this.mesh('mandible'), models.lower, boneMat)
    }
    r.blend(true)
    for (const [mesh, model, mat] of translucent) r.drawSolid(mesh, model, mat)
    if (state.bone === 'xray') {
      const ghost = { color: pal.outline, ghost: [0.05, 0.6, 1.7] }
      if (showUpper && this.geo.skull) r.drawGhost(this.mesh('skull'), M4.ident(), ghost)
      if (showLower && this.geo.mandible) r.drawGhost(this.mesh('mandible'), models.lower, ghost)
    }
    r.blend(false)
  }

  /** Dente (e face) sob o ponto, ou null. O osso sólido esconde o que está atrás. */
  pickArch(x, y) {
    const { state } = this
    const models = this.jawModels()
    const hit = this.renderer.pick(x, y, this.size.w, this.size.h, this.view.viewProj, (draw) => {
      for (const t of this.layout) {
        if (!this.visible(t)) continue
        const cp = crownParams(t.spec)
        draw(this.toothMesh(t), t.model, t.index + 1, true, cp.crown, cp.table)
      }
      if (state.bone === 'solid') {
        if (state.only !== 'lower' && this.geo.skull) draw(this.mesh('skull'), M4.ident(), 0, false)
        if (state.only !== 'upper' && this.geo.mandible) draw(this.mesh('mandible'), models.lower, 0, false)
      }
    })
    if (!hit.hit || hit.id === 0) return null
    const t = this.layout[hit.id - 1]
    return { tooth: t.tooth, surface: hit.face >= 0 ? FACE_ORDER[hit.face] : null }
  }

  /* --- Estrutura do dente (corte) ---------------------------------------------- */

  enterStructure(tooth) {
    const t = this.byTooth.get(tooth)
    const key = `${t.arch}${t.pos}`
    if (!this.geo[`anat-${key}`]) this.geo[`anat-${key}`] = buildAnatomy(t.spec)
    const anatomy = this.geo[`anat-${key}`]
    const cut = defaultCut(tooth)
    this.saved = { cam: this.cam.state(), only: this.state.only }
    this.state.mode = 'structure'
    this.state.structure = {
      tooth, key, anatomy, axis: cut.axis, offset: cut.offset, support: true, focus: null,
      // Coroa para baixo nos superiores; mesial sempre do lado da linha média.
      model: M4.scale(isRightSide(tooth) ? -1 : 1, isUpper(tooth) ? -1 : 1, 1),
      centerY: (isUpper(tooth) ? -1 : 1) * anatomy.centerY
    }
    this.frameStructure(false)
    this.invalidate()
    return this.state.structure
  }

  exitStructure() {
    if (this.state.mode !== 'structure') return
    this.state.mode = 'arch'
    this.state.structure = null
    this.state.only = this.saved.only
    this.cam.set(this.saved.cam)
    this.tween = null
    this.invalidate()
  }

  /** Enquadra o dente de frente para a face cortada, um pouco de lado para dar volume. */
  frameStructure(animate = true) {
    const s = this.state.structure
    this.flyTo({
      target: [0, s.centerY, 0], yaw: (s.axis === 'md' ? 18 : 72) * DEG, pitch: 5 * DEG,
      dist: this.fitDistance(s.anatomy.radius * 0.8)
    }, animate)
  }

  /** Meia-extensão do dente ao longo da normal do corte, para a escala do controle. */
  cutExtent() {
    const s = this.state.structure
    return (s.axis === 'md' ? s.anatomy.extent.z : s.anatomy.extent.x) + 0.6
  }

  setCut(patch) {
    const s = this.state.structure
    if (!s) return
    const turned = patch.axis && patch.axis !== s.axis
    Object.assign(s, patch)
    if (turned) { s.offset = 0; this.frameStructure(true) }
    this.invalidate()
  }

  setSupport(on) { if (this.state.structure) { this.state.structure.support = on; this.invalidate() } }
  setLayerFocus(key) { if (this.state.structure) { this.state.structure.focus = key; this.invalidate() } }

  structureMesh(layer) {
    const s = this.state.structure
    return this.mesh(`anat-${s.key}-${layer}`, () => s.anatomy.meshes[layer])
  }

  renderStructure() {
    const r = this.renderer, { pal } = this, s = this.state.structure
    const t = this.byTooth.get(s.tooth), info = this.info[s.tooth]
    const E = this.cutExtent()
    const cutting = s.offset < E - 0.05
    const quad = cutQuad(s.axis, s.offset, s.centerY, s.anatomy.radius * 1.6)
    const clip = cutting ? quad.plane : null
    const colors = {
      enamel: pal.enamel, dentin: pal.dentin, pulp: pal.pulp, cementum: pal.cementum,
      ligament: pal.ligament, bone: pal.anatBone, gum: pal.gum
    }
    const shown = k => s.support || !SUPPORT_LAYERS.includes(k)
    const material = (k) => {
      // Por fora, esmalte e cemento têm a cor do dente da arcada; o tom anatômico fica para a face cortada.
      const surface = k === 'enamel' ? pal.tooth : k === 'cementum' ? pal.root : colors[k]
      const mat = { color: surface, rim: pal.outline, rimK: k === 'enamel' ? 0.4 : 0.3, spec: k === 'enamel' ? 0.22 : 0.03 }
      if (k === 'enamel') {
        Object.assign(mat, { tooth: true, color2: surface, faces: info.faces, ...crownParams(t.spec), gold: pal.gold })
        if (info.state?.kind === 'crown') mat.tint = [...info.stateColor, 0.42]
      }
      return mat
    }
    if (s.focus) {
      // Camada em destaque: ela aparece inteira e sólida, e o resto vira silhueta translúcida.
      r.drawSolid(this.structureMesh(s.focus), s.model, { ...material(s.focus), color: s.focus === 'enamel' ? pal.tooth : colors[s.focus], rimK: 0.45 })
      r.blend(true)
      for (const k of CAP_ORDER) {
        if (k !== s.focus && shown(k)) r.drawGhost(this.structureMesh(k), s.model, { color: pal.outline, ghost: [0.02, 0.4, 1.9] })
      }
      r.blend(false)
      return
    }
    // Sem stencil (raro), as faces internas pintadas de cor chapada fazem as vezes da tampa.
    if (!r.stencil) r.cull('none')
    for (const k of CAP_ORDER) {
      if (shown(k)) r.drawSolid(this.structureMesh(k), s.model, { ...material(k), clip })
    }
    r.cull('back')
    if (!cutting) return
    for (const k of CAP_ORDER) {
      if (!shown(k)) continue
      r.drawCap([{ mesh: this.structureMesh(k), model: s.model }], quad.plane, quad, {
        color: colors[k], colorB: pal.anatPore, texture: k === 'bone', shade: 0.97
      })
    }
  }

  /* --- Rótulos e glifos por cima da cena ---------------------------------------- */

  buildOverlay() {
    for (const t of this.layout) {
      const el = document.createElement('span')
      el.className = 'odo3d-num'
      el.textContent = t.tooth
      el.hidden = true
      this.overlay.appendChild(el)
      this.labels.set(t.tooth, el)
    }
  }

  /** Um glifo por dente com estado (ausente, implante, coroa, extração), como nas vistas 2D. */
  syncBadges() {
    if (!this.overlay) return
    for (const el of this.badges.values()) el.remove()
    this.badges.clear()
    for (const t of this.layout) {
      const st = this.info[t.tooth]?.state
      if (!st) continue
      const el = document.createElement('span')
      el.className = 'odo3d-badge'
      el.dataset.status = st.status
      el.innerHTML = glyphSvg(st.kind)
      el.hidden = true
      this.overlay.appendChild(el)
      this.badges.set(t.tooth, el)
    }
  }

  project(p) {
    const c = M4.project(this.view.viewProj, p)
    if (c[3] <= 0.01) return null
    return { x: (c[0] / c[3] * 0.5 + 0.5) * this.size.w, y: (0.5 - c[1] / c[3] * 0.5) * this.size.h, w: c[3] }
  }

  updateOverlay() {
    const { state } = this
    const arch = state.mode === 'arch'
    const placed = []
    const settled = !this.gesture && !this.tween
    const order = [...this.layout].sort((a, b) => this.labelRank(a) - this.labelRank(b))
    for (const t of order) {
      const label = this.labels.get(t.tooth), badge = this.badges.get(t.tooth)
      let showLabel = false, showBadge = false
      if (arch && this.visible(t)) {
        const centre = M4.point(t.model, [0, t.spec.CH * 0.5, 0])
        const toEye = V3.norm(V3.sub(this.view.eye, centre))
        if (badge) {
          // O glifo só aparece se o dente for mesmo o que está à frente naquele ponto. A leitura
          // da GPU é cara: com a câmera em movimento vale a última resposta.
          const p = this.project(centre)
          if (p && settled) { const hit = this.pickArch(p.x, p.y); t.badgeSeen = !!hit && hit.tooth === t.tooth }
          if (p && t.badgeSeen !== false) {
            const size = clamp((this.size.h / 2) / (Math.tan(this.cam.fov / 2) * p.w) * Math.max(t.spec.MD, t.spec.BL) * 1.05, 16, 46)
            badge.style.transform = `translate(${p.x - size / 2}px, ${p.y - size / 2}px)`
            badge.style.width = badge.style.height = `${size}px`
            showBadge = true
          }
        }
        // Número: some nos dentes de costas para a câmera, menos nas vistas oclusais.
        const facing = V3.dot(V3.norm(M4.dir(t.model, [0, 0, 1])), toEye)
        const axial = Math.abs(V3.dot(V3.norm(M4.dir(t.model, [0, 1, 0])), toEye))
        if (state.numbers && (facing > -0.05 || axial > 0.75)) {
          const p = this.project(M4.point(t.model, [0, -3.2, t.spec.BL / 2 + 5.6]))
          const selected = state.tooth === t.tooth
          if (p && p.x > 8 && p.x < this.size.w - 8 && p.y > 8 && p.y < this.size.h - 8
            && (selected || !placed.some(q => Math.abs(q.x - p.x) < 19 && Math.abs(q.y - p.y) < 14))) {
            placed.push(p)
            label.style.transform = `translate(${p.x}px, ${p.y}px) translate(-50%, -50%)`
            label.classList.toggle('is-selected', selected)
            showLabel = true
          }
        }
      }
      label.hidden = !showLabel
      if (badge) badge.hidden = !showBadge
    }
  }

  /** Prioridade na disputa por espaço: selecionado, com marcação, depois o resto. */
  labelRank(t) {
    if (this.state.tooth === t.tooth) return 0
    return this.info[t.tooth]?.marked ? 1 : 2
  }

  /* --- Entrada: toque, mouse e teclado ------------------------------------------- */

  bindEvents() {
    const c = this.canvas
    c.addEventListener('pointerdown', e => this.onPointerDown(e))
    c.addEventListener('pointermove', e => this.onPointerMove(e))
    c.addEventListener('pointerup', e => this.onPointerUp(e))
    c.addEventListener('pointercancel', e => { this.pointers.delete(e.pointerId); this.gesture = null })
    c.addEventListener('pointerleave', () => this.setHover(null))
    c.addEventListener('wheel', (e) => {
      // A roda só aproxima depois que a pessoa tocou no modelo (ou com Ctrl, que é o gesto de pinça
      // do trackpad). Antes disso ela continua rolando a página.
      if (document.activeElement !== c && !e.ctrlKey && !e.metaKey) return
      e.preventDefault()
      this.zoomBy(Math.exp(e.deltaY * (e.ctrlKey ? 0.01 : 0.0012)))
    }, { passive: false })
    c.addEventListener('keydown', e => this.onKey(e))
    c.addEventListener('contextmenu', e => e.preventDefault())
    c.addEventListener('webglcontextlost', (e) => { e.preventDefault(); this.gpu = {}; this.renderer = null })
    c.addEventListener('webglcontextrestored', () => {
      try { this.renderer = new Renderer(this.canvas); this.resize() } catch (err) { if (this.handlers.onError) this.handlers.onError() }
    })
    new ResizeObserver(() => { if (this.renderer) this.resize() }).observe(this.stage)
  }

  local(e) {
    const rect = this.canvas.getBoundingClientRect()
    return { x: e.clientX - rect.left, y: e.clientY - rect.top }
  }

  onPointerDown(e) {
    this.canvas.setPointerCapture(e.pointerId)
    const p = this.local(e)
    this.pointers.set(e.pointerId, p)
    this.tween = null
    if (this.pointers.size === 1) this.gesture = { start: p, last: p, moved: 0, time: performance.now(), multi: false }
    else if (this.gesture) { this.gesture.multi = true; this.gesture.pinch = this.pinchState() }
  }

  pinchState() {
    const [a, b] = [...this.pointers.values()]
    return { dist: Math.hypot(a.x - b.x, a.y - b.y) || 1, cx: (a.x + b.x) / 2, cy: (a.y + b.y) / 2 }
  }

  onPointerMove(e) {
    const p = this.local(e)
    if (!this.pointers.has(e.pointerId)) {
      if (e.pointerType === 'mouse') this.hoverAt(p)
      return
    }
    this.pointers.set(e.pointerId, p)
    const g = this.gesture
    if (!g) return
    if (this.pointers.size >= 2) {
      // Dois dedos: aproximar pela distância e arrastar pelo ponto médio.
      const now = this.pinchState()
      this.zoomBy(g.pinch.dist / now.dist)
      this.pan(now.cx - g.pinch.cx, now.cy - g.pinch.cy)
      g.pinch = now
      return
    }
    const dx = p.x - g.last.x, dy = p.y - g.last.y
    g.moved += Math.abs(dx) + Math.abs(dy)
    g.last = p
    if (g.moved < 6) return
    if (e.shiftKey || e.buttons === 2) this.pan(dx, dy)
    else {
      this.cam.yaw -= dx * 0.0085
      this.cam.pitch = clamp(this.cam.pitch + dy * 0.0085, -88 * DEG, 88 * DEG)
    }
    if (this.preset && this.handlers.onManualView) this.handlers.onManualView()
    this.preset = null
    this.invalidate()
  }

  pan(dx, dy) {
    const mmPerPx = 1 / this.view.pxPerMm
    const v = this.view.view
    const right = [v[0], v[4], v[8]], up = [v[1], v[5], v[9]]
    this.cam.target = V3.add(this.cam.target, V3.add(V3.scale(right, -dx * mmPerPx), V3.scale(up, dy * mmPerPx)))
    this.invalidate()
  }

  onPointerUp(e) {
    const g = this.gesture
    this.pointers.delete(e.pointerId)
    if (this.pointers.size > 0) return
    this.gesture = null
    this.invalidate()
    if (!g || g.multi || g.moved >= 6 || performance.now() - g.time > 600) return
    if (this.state.mode !== 'arch') return
    const hit = this.pickArch(g.start.x, g.start.y)
    if (this.handlers.onSelect) this.handlers.onSelect(hit ? hit.tooth : null, hit ? hit.surface : null)
  }

  hoverAt(p) {
    if (this.state.mode !== 'arch' || this.hoverPending) return
    this.hoverPending = true
    requestAnimationFrame(() => {
      this.hoverPending = false
      if (!this.renderer || !this.view || this.pointers.size) return
      const hit = this.pickArch(p.x, p.y)
      this.setHover(hit ? hit.tooth : null)
    })
  }

  setHover(tooth) {
    if (this.state.hover === tooth) return
    this.state.hover = tooth
    this.canvas.style.cursor = tooth ? 'pointer' : ''
    this.canvas.title = tooth ? toothSummary(this.state.marks, tooth) : ''
    this.invalidate()
  }

  /** Setas percorrem os dentes na ordem da ficha; Enter abre a estrutura. */
  onKey(e) {
    if (e.key === '+' || e.key === '=') { this.zoomBy(0.88); e.preventDefault(); return }
    if (e.key === '-') { this.zoomBy(1.14); e.preventDefault(); return }
    if (this.state.mode !== 'arch') {
      if (e.key === 'Escape' && this.handlers.onExitStructure) this.handlers.onExitStructure()
      return
    }
    const rows = [ROWS.upperPermanent.teeth, ROWS.lowerPermanent.teeth]
    const cur = this.state.tooth
    let row = rows.findIndex(r => r.includes(cur)), col = row >= 0 ? rows[row].indexOf(cur) : -1
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      if (row < 0) { row = 0; col = e.key === 'ArrowRight' ? 7 : 8 }
      col = clamp(col + (e.key === 'ArrowRight' ? 1 : -1), 0, 15)
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (row < 0) col = 7
      row = e.key === 'ArrowDown' ? 1 : 0
    } else if (e.key === 'Enter' && cur) {
      if (this.handlers.onOpenStructure) this.handlers.onOpenStructure(cur)
      e.preventDefault(); return
    } else if (e.key === 'Escape' && cur) {
      this.handlers.onSelect(null, null); return
    } else return
    e.preventDefault()
    this.handlers.onSelect(rows[row][col], null)
  }
}

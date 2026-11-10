import { describe, expect, it } from 'vitest'
import {
  JAW_MAX, LAYOUT, PATTERN, badgeSizePx, buildArchFrame, jawModels, labelRank, meshKey, mixColor, nextTooth,
  numberFacesCamera, placeLabels, toothFromPickId, toothInfo, toothMaterial
} from '~/utils/odontogram3d/scene'
import type { ArchFrameInput, ArrowKey, DrawItem, Palette, Rgb } from '~/utils/odontogram3d/scene'
import { ARCH_TO_SKULL, jawMatrix } from '~/utils/odontogram3d/layout'
import { FOV } from '~/utils/odontogram3d/camera'
import { DEG, M4 } from '~/utils/odontogram3d/math'
import { FACE_ORDER } from '~/utils/odontogram3d/faces'
import type { OdontogramKind, OdontogramMark, OdontogramStatus, OdontogramSurface } from '~/types/api'

const pal: Palette = {
  canvas: [0.1, 0.1, 0.1], tooth: [0.9, 0.88, 0.8], root: [0.8, 0.7, 0.6], outline: [0.2, 0.2, 0.25],
  gold: [0.9, 0.7, 0.2], bone: [0.7, 0.65, 0.6], existing: [0.1, 0.4, 0.9], planned: [0.9, 0.2, 0.2]
}

const mark = (
  tooth: number, kind: OdontogramKind, status: OdontogramStatus = 'existing', surface: OdontogramSurface | null = null
): OdontogramMark => ({ id: `${tooth}-${kind}-${surface}-${status}`, tooth, surface, kind, status, created_at: '', updated_at: '' })

const frame = (over: Partial<ArchFrameInput> = {}) => buildArchFrame({
  marks: [], selectedTooth: null, selectedSurface: null, hoverTooth: null, bone: 'xray', jawDegrees: 5, only: null, palette: pal, ...over
})

const itemsOf = (items: DrawItem[], tooth: number) => items.filter(i => i.tooth === tooth)
const kinds = (items: DrawItem[]): string[] => items.map(i => i.mesh.kind)
const near = (a: readonly number[], b: readonly number[]): void => {
  expect(a).toHaveLength(b.length)
  for (let i = 0; i < a.length; i++) expect(a[i]!).toBeCloseTo(b[i]!, 5)
}

describe('arcada sem marcações', () => {
  const f = frame()

  it('32 dentes no passe opaco, nada no translúcido, osso em raio-X', () => {
    expect(f.opaque).toHaveLength(32)
    expect(kinds(f.opaque).every(k => k === 'tooth')).toBe(true)
    expect(f.translucent).toHaveLength(0)
    expect(f.ghost.map(g => g.mesh.kind)).toEqual(['skull', 'mandible'])
  })

  it('seleção por cor: ids de 1 a 32 na ordem do layout', () => {
    expect(f.pick.map(p => p.id)).toEqual(Array.from({ length: 32 }, (_, i) => i + 1))
    expect(f.pick.every(p => p.faces)).toBe(true)
    for (const p of f.pick) expect(toothFromPickId(p.id)).toBe(LAYOUT[p.id - 1]!.tooth)
  })

  it('um rótulo por dente, todos com prioridade 2 e sem glifo', () => {
    expect(f.labels).toHaveLength(32)
    expect(f.labels.every(l => l.rank === 2 && !l.selected && l.badge === null)).toBe(true)
    expect(new Set(f.labels.map(l => l.tooth)).size).toBe(32)
  })

  it('material padrão do dente: cores da paleta, sem faces marcadas, sem seleção', () => {
    const m = itemsOf(f.opaque, 16)[0]!.material
    expect(m.color).toEqual(pal.tooth)
    expect(m.color2).toEqual(pal.root)
    expect(m.rim).toEqual(pal.outline)
    expect(m.gold).toEqual(pal.gold)
    expect(m.tooth).toBe(true)
    expect(m.rimK).toBe(0.5)
    expect(m.spec).toBe(0.2)
    expect(m.sel).toEqual([0, -1, 0])
    expect(m.tint).toBeUndefined()
    expect(m.alpha).toBeUndefined()
    expect(Array.from(m.faces!).every(v => v === 0)).toBe(true)
  })

  it('molar e incisivo levam parâmetros de face diferentes', () => {
    const molar = itemsOf(f.opaque, 16)[0]!.material
    const incisor = itemsOf(f.opaque, 11)[0]!.material
    expect(molar.crown![1]).toBe(0)
    expect(molar.table![0]).toBeGreaterThan(0)
    expect(incisor.crown![1]).toBeCloseTo(0.84, 10)
    expect(incisor.table).toEqual([0, 0])
  })
})

describe('tipos de marcação × situação (9 × 2)', () => {
  const statuses: OdontogramStatus[] = ['existing', 'planned']
  const color = (s: OdontogramStatus): Rgb => (s === 'existing' ? pal.existing : pal.planned)

  describe.each(statuses)('faces (%s)', (status) => {
    it.each([['restoration', 1], ['cavity', 2], ['sealant', 3]])('%s pinta a face e deixa o dente no passe opaco', (kind: 'restoration' | 'cavity' | 'sealant', code: number) => {
      const f = frame({ marks: [mark(16, kind, status, 'occlusal')] })
      const items = itemsOf(f.opaque, 16)
      expect(kinds(items)).toEqual(['tooth'])
      expect(f.translucent).toHaveLength(0)
      const faces = items[0]!.material.faces!
      near(Array.from(faces.slice(0, 4)), [...color(status), code])
      expect(Array.from(faces.slice(4)).every(v => v === 0)).toBe(true)
      expect(PATTERN[kind]).toBe(code)
      const label = f.labels.find(l => l.tooth === 16)!
      expect(label.rank).toBe(1)
      expect(label.badge).toBeNull()
    })
  })

  describe.each(statuses)('situação do dente (%s)', (status) => {
    it('absent: dente fantasma no passe translúcido, fora do opaco', () => {
      const f = frame({ marks: [mark(16, 'absent', status)] })
      expect(itemsOf(f.opaque, 16)).toHaveLength(0)
      const t = itemsOf(f.translucent, 16)
      expect(kinds(t)).toEqual(['tooth'])
      expect(t[0]!.material.alpha).toBe(0.16)
      expect(t[0]!.material.spec).toBe(0)
      const badge = f.labels.find(l => l.tooth === 16)!.badge!
      expect(badge.kind).toBe('absent')
      expect(badge.status).toBe(status)
      expect(badge.sizeMm).toBeGreaterThan(8)
    })

    it('implant: parafuso opaco na cor da situação; coroa opaca se existente e translúcida se planejada', () => {
      const f = frame({ marks: [mark(36, 'implant', status)] })
      const opaque = itemsOf(f.opaque, 36)
      const screw = opaque.find(i => i.mesh.kind === 'implant')!
      near(screw.material.color, mixColor(color(status), [0.62, 0.62, 0.64], 0.3))
      expect(screw.material.rimK).toBe(0.35)
      expect(screw.material.spec).toBe(0.4)
      expect(opaque.some(i => i.mesh.kind === 'tooth')).toBe(false)
      if (status === 'planned') {
        expect(kinds(opaque)).toEqual(['implant'])
        const crown = itemsOf(f.translucent, 36)
        expect(kinds(crown)).toEqual(['crown'])
        expect(crown[0]!.material.alpha).toBe(0.34)
      } else {
        expect(kinds(opaque)).toEqual(['implant', 'crown'])
        expect(f.translucent).toHaveLength(0)
        expect(opaque[1]!.material.alpha).toBeUndefined()
      }
      expect(f.labels.find(l => l.tooth === 36)!.badge!.kind).toBe('implant')
    })

    it('crown: dente opaco com tingimento da cor da situação', () => {
      const f = frame({ marks: [mark(26, 'crown', status)] })
      const items = itemsOf(f.opaque, 26)
      expect(kinds(items)).toEqual(['tooth'])
      near(items[0]!.material.tint!, [...color(status), 0.42])
      expect(items[0]!.material.color).toEqual(pal.tooth)
      expect(f.translucent).toHaveLength(0)
    })

    it('extraction_indicated: cor puxada para a da situação e contorno forte', () => {
      const f = frame({ marks: [mark(48, 'extraction_indicated', status)] })
      const m = itemsOf(f.opaque, 48)[0]!.material
      near(m.color, mixColor(pal.tooth, color(status), 0.2))
      near(m.color2!, mixColor(pal.root, color(status), 0.2))
      expect(m.rim).toEqual(color(status))
      expect(m.rimK).toBe(0.85)
      expect(m.tint).toBeUndefined()
    })
  })

  describe.each(statuses)('aparelho (%s)', (status) => {
    it.each([['bracket'], ['band']])('%s vai logo depois do dente, na cor da situação', (kind: 'bracket' | 'band') => {
      const f = frame({ marks: [mark(13, kind, status)] })
      const items = itemsOf(f.opaque, 13)
      expect(kinds(items)).toEqual(['tooth', kind])
      const ortho = items[1]!.material
      expect(ortho.color).toEqual(color(status))
      expect(ortho.rimK).toBe(0.3)
      expect(ortho.spec).toBe(0.35)
      expect(f.opaque.indexOf(items[1]!)).toBe(f.opaque.indexOf(items[0]!) + 1)
      expect(f.labels.find(l => l.tooth === 13)!.rank).toBe(1)
    })
  })

  it('a face planejada vence a existente na mesma face', () => {
    const f = frame({ marks: [mark(16, 'restoration', 'existing', 'buccal'), mark(16, 'cavity', 'planned', 'buccal')] })
    const faces = itemsOf(f.opaque, 16)[0]!.material.faces!
    const i = FACE_ORDER.indexOf('buccal') * 4
    near(Array.from(faces.slice(i, i + 4)), [...pal.planned, PATTERN.cavity])
  })

  it('marcações de outro dente não mexem neste', () => {
    const f = frame({ marks: [mark(26, 'absent')] })
    expect(itemsOf(f.opaque, 16)).toHaveLength(1)
    expect(f.labels.find(l => l.tooth === 16)!.rank).toBe(2)
  })

  it('marcação de dente decíduo não aparece (a vista é só de permanentes)', () => {
    const f = frame({ marks: [mark(55, 'absent')] })
    expect(f.translucent).toHaveLength(0)
    expect(f.opaque).toHaveLength(32)
  })
})

describe('toothInfo e toothMaterial', () => {
  it('toothInfo: situação, aparelho, cores e marcado', () => {
    const marks = [mark(14, 'implant', 'planned'), mark(14, 'bracket'), mark(14, 'cavity', 'planned', 'mesial')]
    const info = toothInfo(marks, 14, pal)
    expect(info.state!.kind).toBe('implant')
    expect(info.ortho!.kind).toBe('bracket')
    expect(info.stateColor).toEqual(pal.planned)
    expect(info.orthoColor).toEqual(pal.existing)
    expect(info.marked).toBe(true)
    const none = toothInfo(marks, 15, pal)
    expect(none).toMatchObject({ state: null, ortho: null, stateColor: null, orthoColor: null, marked: false })
  })

  it('toothMaterial: fora de seleção, a face escolhida não conta', () => {
    const t = LAYOUT.find(x => x.tooth === 16)!
    const info = toothInfo([], 16, pal)
    expect(toothMaterial(t, info, pal, { selected: false, hover: false, surface: 'buccal' }).sel).toEqual([0, -1, 0])
    expect(toothMaterial(t, info, pal, { selected: false, hover: true, surface: 'buccal' }).sel).toEqual([0.5, -1, 0])
    expect(toothMaterial(t, info, pal, { selected: true, hover: true, surface: null }).sel).toEqual([1, -1, 0])
    expect(toothMaterial(t, info, pal, { selected: true, hover: false, surface: 'distal' }).sel).toEqual([1, 4, 0])
  })

  it('mixColor interpola canal a canal', () => {
    expect(mixColor([0, 0, 0], [1, 0.5, 0.2], 0.5)).toEqual([0.5, 0.25, 0.1])
    expect(mixColor([1, 1, 1], [0, 0, 0], 0)).toEqual([1, 1, 1])
  })
})

describe('seleção e cursor', () => {
  it('dente selecionado: sel = 1, rótulo com prioridade 0 e primeiro da lista', () => {
    const f = frame({ marks: [mark(26, 'absent'), mark(31, 'cavity', 'existing', 'mesial')], selectedTooth: 14 })
    expect(itemsOf(f.opaque, 14)[0]!.material.sel).toEqual([1, -1, 0])
    expect(f.labels[0]).toMatchObject({ tooth: 14, rank: 0, selected: true })
    expect(f.labels.slice(1, 3).map(l => l.tooth).sort()).toEqual([26, 31])
    expect(f.labels.slice(1, 3).every(l => l.rank === 1)).toBe(true)
    expect(f.labels.slice(3).every(l => l.rank === 2)).toBe(true)
  })

  it('face selecionada vira o índice da face', () => {
    for (const s of FACE_ORDER) {
      const f = frame({ selectedTooth: 11, selectedSurface: s })
      expect(itemsOf(f.opaque, 11)[0]!.material.sel).toEqual([1, FACE_ORDER.indexOf(s), 0])
    }
  })

  it('cursor sobre o dente: 0,5; selecionado vence o cursor', () => {
    expect(itemsOf(frame({ hoverTooth: 22 }).opaque, 22)[0]!.material.sel).toEqual([0.5, -1, 0])
    expect(itemsOf(frame({ hoverTooth: 22, selectedTooth: 22 }).opaque, 22)[0]!.material.sel).toEqual([1, -1, 0])
    expect(itemsOf(frame({ hoverTooth: 22 }).opaque, 23)[0]!.material.sel).toEqual([0, -1, 0])
  })

  it('só o dente selecionado recebe a seleção', () => {
    const f = frame({ selectedTooth: 14, selectedSurface: 'mesial' })
    const selected = f.opaque.filter(i => i.material.sel && i.material.sel[0] === 1)
    expect(selected).toHaveLength(1)
  })

  it('labelRank: selecionado, marcado, resto', () => {
    expect(labelRank(true, true)).toBe(0)
    expect(labelRank(true, false)).toBe(0)
    expect(labelRank(false, true)).toBe(1)
    expect(labelRank(false, false)).toBe(2)
  })
})

describe('vistas oclusais (only)', () => {
  it('only upper: só os 16 dentes de cima e o crânio', () => {
    const f = frame({ only: 'upper', bone: 'solid' })
    expect(f.opaque.filter(i => i.mesh.kind === 'tooth')).toHaveLength(16)
    expect(f.labels.every(l => l.tooth < 30)).toBe(true)
    expect(f.pick.filter(p => p.id > 0)).toHaveLength(16)
    expect(f.opaque.map(i => i.mesh.kind).filter(k => k === 'skull' || k === 'mandible')).toEqual(['skull'])
    expect(frame({ only: 'upper', bone: 'xray' }).ghost.map(g => g.mesh.kind)).toEqual(['skull'])
  })

  it('only lower: só os 16 dentes de baixo e a mandíbula', () => {
    const f = frame({ only: 'lower', bone: 'solid' })
    expect(f.opaque.filter(i => i.mesh.kind === 'tooth')).toHaveLength(16)
    expect(f.labels.every(l => l.tooth > 30)).toBe(true)
    expect(f.opaque.map(i => i.mesh.kind).filter(k => k === 'skull' || k === 'mandible')).toEqual(['mandible'])
    expect(frame({ only: 'lower', bone: 'xray' }).ghost.map(g => g.mesh.kind)).toEqual(['mandible'])
  })

  it('a arcada escondida também some do translúcido e do aparelho', () => {
    const marks = [mark(16, 'absent'), mark(46, 'absent'), mark(13, 'bracket'), mark(43, 'band')]
    const up = frame({ marks, only: 'upper' })
    expect(up.translucent.map(i => i.mesh.kind)).toEqual(['tooth'])
    expect(kinds(up.opaque)).not.toContain('band')
    const low = frame({ marks, only: 'lower' })
    expect(kinds(low.opaque)).not.toContain('bracket')
    expect(kinds(low.opaque)).toContain('band')
  })
})

describe('osso', () => {
  it('sólido: crânio e mandíbula no fim do passe opaco, e entram na seleção sem id', () => {
    const f = frame({ bone: 'solid' })
    expect(kinds(f.opaque).slice(-2)).toEqual(['skull', 'mandible'])
    expect(f.ghost).toHaveLength(0)
    const bonePick = f.pick.filter(p => p.id === 0)
    expect(bonePick.map(p => p.mesh.kind)).toEqual(['skull', 'mandible'])
    expect(bonePick.every(p => !p.faces)).toBe(true)
    const m = f.opaque[f.opaque.length - 1]!.material
    expect(m).toMatchObject({ color: pal.bone, rim: pal.outline, rimK: 0.45, spec: 0.04 })
  })

  it('raio-X: só fantasmas, depois do translúcido, sem entrar na seleção', () => {
    const f = frame({ bone: 'xray' })
    expect(f.ghost).toHaveLength(2)
    expect(f.ghost[0]!.material).toEqual({ color: pal.outline, ghost: [0.05, 0.6, 1.7] })
    expect(f.pick.every(p => p.id > 0)).toBe(true)
    expect(kinds(f.opaque)).not.toContain('skull')
  })

  it('nenhum: sem osso em lugar nenhum', () => {
    const f = frame({ bone: 'none' })
    expect(f.ghost).toHaveLength(0)
    expect(kinds(f.opaque).every(k => k === 'tooth')).toBe(true)
    expect(f.pick).toHaveLength(32)
  })

  it('o crânio fica parado e a mandíbula segue a abertura', () => {
    const closed = frame({ bone: 'solid', jawDegrees: 0 })
    const open = frame({ bone: 'solid', jawDegrees: 20 })
    const skull = (f: typeof closed) => f.opaque.find(i => i.mesh.kind === 'skull')!.model
    const mandible = (f: typeof closed) => f.opaque.find(i => i.mesh.kind === 'mandible')!.model
    expect(Array.from(skull(open))).toEqual(Array.from(M4.ident()))
    expect(Array.from(mandible(closed))).toEqual(Array.from(ARCH_TO_SKULL))
    expect(Array.from(mandible(open))).not.toEqual(Array.from(mandible(closed)))
  })
})

describe('abertura da boca', () => {
  const lowerModel = (jaw: number, tooth: number) => itemsOf(frame({ jawDegrees: jaw }).opaque, tooth)[0]!.model

  it('a arcada de cima não se mexe, a de baixo gira em torno do eixo da mandíbula', () => {
    expect(Array.from(lowerModel(0, 16))).toEqual(Array.from(lowerModel(20, 16)))
    expect(Array.from(lowerModel(0, 46))).not.toEqual(Array.from(lowerModel(20, 46)))
  })

  it('abrir a boca baixa a ponta do incisivo inferior', () => {
    const t = LAYOUT.find(x => x.tooth === 41)!
    const tipAt = (jaw: number): number => M4.point(lowerModel(jaw, 41), [0, t.spec.CH, 0])[1]!
    expect(tipAt(20)).toBeLessThan(tipAt(0) - 5)
  })

  it('jawModels: 0° é só a inclinação do plano oclusal; valores fora da faixa são limitados', () => {
    expect(Array.from(jawModels(0).lower)).toEqual(Array.from(ARCH_TO_SKULL))
    expect(Array.from(jawModels(0).upper)).toEqual(Array.from(ARCH_TO_SKULL))
    expect(Array.from(jawModels(99).lower)).toEqual(Array.from(jawModels(JAW_MAX).lower))
    expect(Array.from(jawModels(-5).lower)).toEqual(Array.from(jawModels(0).lower))
    expect(Array.from(jawModels(12).lower)).toEqual(Array.from(M4.mul(ARCH_TO_SKULL, jawMatrix(12 * DEG))))
    expect(JAW_MAX).toBe(26)
  })
})

describe('identificadores e chaves', () => {
  it('meshKey: peças do dente por arcada e posição, ossos pelo nome', () => {
    expect(meshKey({ kind: 'tooth', arch: 'upper', pos: 3 })).toBe('tooth-upper3')
    expect(meshKey({ kind: 'bracket', arch: 'lower', pos: 8 })).toBe('bracket-lower8')
    expect(meshKey({ kind: 'skull' })).toBe('skull')
    expect(meshKey({ kind: 'mandible' })).toBe('mandible')
  })

  it('toothFromPickId: 0 e ids fora da faixa não são dente', () => {
    expect(toothFromPickId(0)).toBeNull()
    expect(toothFromPickId(33)).toBeNull()
    expect(toothFromPickId(-1)).toBeNull()
    expect(toothFromPickId(1)).toBe(LAYOUT[0]!.tooth)
    expect(toothFromPickId(32)).toBe(LAYOUT[31]!.tooth)
  })
})

describe('rótulos e glifos', () => {
  const label = (n: number) => frame().labels.find(l => l.tooth === n)!

  it('ancoragem e direções vêm do dente no mundo', () => {
    const l = label(16)
    const t = LAYOUT.find(x => x.tooth === 16)!
    const model = M4.mul(ARCH_TO_SKULL, t.local)
    near(l.centre, M4.point(model, [0, t.spec.CH * 0.5, 0]))
    near(l.numberAnchor, M4.point(model, [0, -3.2, t.spec.BL / 2 + 5.6]))
    expect(Math.hypot(...l.facingDir)).toBeCloseTo(1, 5)
    expect(Math.hypot(...l.axialDir)).toBeCloseTo(1, 5)
  })

  it('glifo: tamanho em mm segue o maior lado do dente', () => {
    const f = frame({ marks: [mark(16, 'absent'), mark(11, 'crown', 'planned')] })
    const t16 = LAYOUT.find(x => x.tooth === 16)!.spec
    const t11 = LAYOUT.find(x => x.tooth === 11)!.spec
    expect(f.labels.find(l => l.tooth === 16)!.badge!.sizeMm).toBeCloseTo(Math.max(t16.MD, t16.BL) * 1.05, 10)
    expect(f.labels.find(l => l.tooth === 11)!.badge).toEqual({ kind: 'crown', status: 'planned', sizeMm: Math.max(t11.MD, t11.BL) * 1.05 })
  })

  it('numberFacesCamera: de frente aparece, de costas some, de cima aparece', () => {
    const base = { centre: [0, 0, 0] as const, facingDir: [0, 0, 1] as const, axialDir: [0, 1, 0] as const }
    expect(numberFacesCamera(base, [0, 0, 100])).toBe(true)
    expect(numberFacesCamera(base, [0, 0, -100])).toBe(false)
    expect(numberFacesCamera(base, [0, 100, -1])).toBe(true)
    expect(numberFacesCamera(base, [100, 0, 0])).toBe(true)
    expect(numberFacesCamera(base, [100, 0, -4])).toBe(true)
    expect(numberFacesCamera(base, [100, 0, -6])).toBe(false)
    expect(numberFacesCamera(base, [100, 76, -100])).toBe(false)
    expect(numberFacesCamera(base, [0, 100, -50])).toBe(true)
  })

  it('placeLabels: respeita a margem, a colisão e a prioridade do selecionado', () => {
    const size = { w: 400, h: 300 }
    const c = (tooth: number, x: number, y: number, selected = false) => ({ tooth, x, y, selected })
    expect(Array.from(placeLabels([c(1, 100, 100), c(2, 200, 100)], size))).toEqual([1, 2])
    expect(Array.from(placeLabels([c(1, 100, 100), c(2, 110, 105)], size))).toEqual([1])
    expect(Array.from(placeLabels([c(1, 100, 100), c(2, 119, 100)], size))).toEqual([1, 2])
    expect(Array.from(placeLabels([c(1, 100, 100), c(2, 100, 114)], size))).toEqual([1, 2])
    expect(Array.from(placeLabels([c(1, 100, 100), c(2, 100, 113)], size))).toEqual([1])
    expect(Array.from(placeLabels([c(1, 100, 100), c(2, 105, 100, true)], size))).toEqual([1, 2])
    expect(Array.from(placeLabels([c(1, 8, 100), c(2, 100, 8), c(3, 392, 100), c(4, 100, 292)], size))).toEqual([])
    expect(Array.from(placeLabels([c(1, 9, 9), c(2, 391, 291)], size))).toEqual([1, 2])
    expect(Array.from(placeLabels([c(1, 392, 100, true)], size))).toEqual([])
  })

  it('badgeSizePx: acompanha o dente na tela, limitado de 16 a 46 px', () => {
    const size = { w: 400, h: 800 }
    const px = (400 / (Math.tan(FOV / 2) * 100)) * 10
    expect(badgeSizePx(10, size, 100)).toBeCloseTo(Math.min(46, Math.max(16, px)), 8)
    expect(badgeSizePx(10, size, 100000)).toBe(16)
    expect(badgeSizePx(10, size, 1)).toBe(46)
    expect(badgeSizePx(2, size, 100, 40 * DEG)).toBeLessThan(badgeSizePx(2, size, 100, 20 * DEG))
    expect(badgeSizePx(2, size, 100)).toBeGreaterThan(16)
    expect(badgeSizePx(2, size, 100)).toBeLessThan(46)
  })
})

describe('nextTooth', () => {
  const key = (c: number | null, k: ArrowKey): number => nextTooth(c, k)

  it('percorre as arcadas na ordem da ficha (direita do paciente primeiro)', () => {
    const upper = [18, 17, 16, 15, 14, 13, 12, 11, 21, 22, 23, 24, 25, 26, 27, 28]
    for (let i = 0; i < upper.length - 1; i++) {
      expect(key(upper[i]!, 'ArrowRight')).toBe(upper[i + 1])
      expect(key(upper[i + 1]!, 'ArrowLeft')).toBe(upper[i])
    }
    const lower = [48, 47, 46, 45, 44, 43, 42, 41, 31, 32, 33, 34, 35, 36, 37, 38]
    for (let i = 0; i < lower.length - 1; i++) {
      expect(key(lower[i]!, 'ArrowRight')).toBe(lower[i + 1])
      expect(key(lower[i + 1]!, 'ArrowLeft')).toBe(lower[i])
    }
  })

  it('nas pontas das fileiras fica onde está', () => {
    expect(key(18, 'ArrowLeft')).toBe(18)
    expect(key(28, 'ArrowRight')).toBe(28)
    expect(key(48, 'ArrowLeft')).toBe(48)
    expect(key(38, 'ArrowRight')).toBe(38)
  })

  it('cruzar a linha média passa do 11 para o 21 e do 41 para o 31', () => {
    expect(key(11, 'ArrowRight')).toBe(21)
    expect(key(21, 'ArrowLeft')).toBe(11)
    expect(key(41, 'ArrowRight')).toBe(31)
    expect(key(31, 'ArrowLeft')).toBe(41)
  })

  it('cima e baixo trocam de arcada mantendo a coluna', () => {
    expect(key(11, 'ArrowDown')).toBe(41)
    expect(key(41, 'ArrowUp')).toBe(11)
    expect(key(18, 'ArrowDown')).toBe(48)
    expect(key(28, 'ArrowDown')).toBe(38)
    expect(key(38, 'ArrowUp')).toBe(28)
    expect(key(48, 'ArrowUp')).toBe(18)
    expect(key(16, 'ArrowDown')).toBe(46)
    expect(key(36, 'ArrowUp')).toBe(26)
  })

  it('já na arcada de destino, cima/baixo não mudam o dente', () => {
    expect(key(11, 'ArrowUp')).toBe(11)
    expect(key(41, 'ArrowDown')).toBe(41)
    expect(key(26, 'ArrowUp')).toBe(26)
  })

  it('sem seleção: esquerda/direita entram pelo meio da superior; cima/baixo pela coluna central', () => {
    expect(key(null, 'ArrowRight')).toBe(21)
    expect(key(null, 'ArrowLeft')).toBe(11)
    expect(key(null, 'ArrowDown')).toBe(41)
    expect(key(null, 'ArrowUp')).toBe(11)
  })

  it('dente fora da vista (decíduo) conta como sem seleção', () => {
    expect(key(55, 'ArrowRight')).toBe(21)
    expect(key(55, 'ArrowLeft')).toBe(11)
    expect(key(55, 'ArrowDown')).toBe(41)
    expect(key(85, 'ArrowUp')).toBe(11)
  })
})

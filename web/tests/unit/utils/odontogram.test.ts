import { describe, expect, it } from 'vitest'
import type { OdontogramKind, OdontogramMark, OdontogramSurface } from '~/types/api'
import {
  archRows, canMarkAbsent, defaultDentition, eventChange, facePosition, isDeciduous, isToothAbsent,
  isUpper, markLabel, marksOfTooth, surfaceLabel, surfaceMarks, toothOrtho, toothState,
  ORTHO_KINDS, STATE_KINDS, ARCH_BOX, viewSupportsDentition, TOOTH_SHAPES, VIEW_LABELS, archFacePosition, archSlots, facePolygon, surfaceSummary, toothType, SURFACE_KINDS, KIND_LABELS, faceFill, statusColor, toothSummary, SURFACES, STATUS_LABELS, DENTITION_LABELS
} from '~/utils/odontogram'

function mark(tooth: number, kind: OdontogramKind, surface: OdontogramSurface | null = null, status: 'existing' | 'planned' = 'existing'): OdontogramMark {
  return { id: `${tooth}-${kind}-${surface}`, tooth, surface, kind, status, created_at: '', updated_at: '' }
}

describe('archRows', () => {
  it('permanentes: dentes 18→11, 21→28 em cima e 48→41, 31→38 embaixo', () => {
    const [upper, lower] = archRows('permanent')
    expect(upper).toEqual({ key: 'upper-permanent', upper: true, teeth: [18, 17, 16, 15, 14, 13, 12, 11, 21, 22, 23, 24, 25, 26, 27, 28] })
    expect(lower).toEqual({ key: 'lower-permanent', upper: false, teeth: [48, 47, 46, 45, 44, 43, 42, 41, 31, 32, 33, 34, 35, 36, 37, 38] })
  })

  it('decíduos: 55→51, 61→65 em cima e 85→81, 71→75 embaixo', () => {
    const [upper, lower] = archRows('deciduous')
    expect(upper!.teeth).toEqual([55, 54, 53, 52, 51, 61, 62, 63, 64, 65])
    expect(lower!.teeth).toEqual([85, 84, 83, 82, 81, 71, 72, 73, 74, 75])
    expect([upper!.upper, lower!.upper]).toEqual([true, false])
  })

  it('misto: decíduos entre os permanentes', () => {
    expect(archRows('mixed').map(r => r.key)).toEqual([
      'upper-permanent', 'upper-deciduous', 'lower-deciduous', 'lower-permanent'
    ])
  })

  it('cada dente aparece uma vez', () => {
    const all = archRows('mixed').flatMap(r => r.teeth)
    expect(new Set(all).size).toBe(52)
  })
})

describe('defaultDentition', () => {
  it('permanente sem marcação ou só em permanentes', () => {
    expect(defaultDentition([])).toBe('permanent')
    expect(defaultDentition([{ tooth: 48 }, { tooth: 11 }])).toBe('permanent')
  })
  it('mista com marcação em decíduo', () => {
    expect(defaultDentition([{ tooth: 11 }, { tooth: 51 }])).toBe('mixed')
    expect(defaultDentition([{ tooth: 85 }])).toBe('mixed')
  })
})

describe('isDeciduous / isUpper', () => {
  it.each([
    [18, false, true], [28, false, true], [38, false, false], [48, false, false],
    [51, true, true], [65, true, true], [71, true, false], [85, true, false]
  ])('dente %i: decíduo=%s, superior=%s', (tooth, deciduous, upper) => {
    expect(isDeciduous(tooth)).toBe(deciduous)
    expect(isUpper(tooth)).toBe(upper)
  })
})

describe('surfaceLabel', () => {
  it.each([
    [11, 'occlusal', 'Incisal'], [13, 'occlusal', 'Incisal'], [14, 'occlusal', 'Oclusal'],
    [36, 'occlusal', 'Oclusal'], [53, 'occlusal', 'Incisal'], [54, 'occlusal', 'Oclusal'],
    [16, 'lingual', 'Palatina'], [26, 'lingual', 'Palatina'], [55, 'lingual', 'Palatina'],
    [36, 'lingual', 'Lingual'], [46, 'lingual', 'Lingual'], [75, 'lingual', 'Lingual'],
    [36, 'buccal', 'Vestibular'], [36, 'mesial', 'Mesial'], [36, 'distal', 'Distal']
  ] as const)('dente %i, %s → %s', (tooth, surface, label) => {
    expect(surfaceLabel(tooth, surface)).toBe(label)
  })
})

describe('facePosition', () => {
  it('oclusal é o centro', () => {
    expect(facePosition(16, 'occlusal')).toBe('center')
    expect(facePosition(46, 'occlusal')).toBe('center')
  })
  it('vestibular fica para fora do mapa', () => {
    expect(facePosition(16, 'buccal')).toBe('top')
    expect(facePosition(46, 'buccal')).toBe('bottom')
    expect(facePosition(16, 'lingual')).toBe('bottom')
    expect(facePosition(46, 'lingual')).toBe('top')
  })
  it('mesial aponta para a linha média: à direita nos quadrantes 1, 4, 5 e 8', () => {
    for (const t of [11, 46, 53, 82]) {
      expect(facePosition(t, 'mesial')).toBe('right')
      expect(facePosition(t, 'distal')).toBe('left')
    }
  })
  it('mesial à esquerda nos quadrantes 2, 3, 6 e 7', () => {
    for (const t of [21, 36, 64, 72]) {
      expect(facePosition(t, 'mesial')).toBe('left')
      expect(facePosition(t, 'distal')).toBe('right')
    }
  })
})

describe('consultas às marcações', () => {
  const marks = [
    mark(36, 'crown'),
    mark(36, 'cavity', 'mesial', 'planned'),
    mark(36, 'restoration', 'mesial'),
    mark(36, 'bracket'),
    mark(11, 'absent')
  ]

  it('marksOfTooth filtra pelo dente', () => {
    expect(marksOfTooth(marks, 36)).toHaveLength(4)
    expect(marksOfTooth(marks, 12)).toEqual([])
  })

  it('toothState devolve o estado, não face nem aparelho', () => {
    expect(toothState(marks, 36)?.kind).toBe('crown')
    expect(toothState(marks, 11)?.kind).toBe('absent')
    expect(toothState(marks, 12)).toBeNull()
    expect(toothState([mark(36, 'bracket'), mark(36, 'cavity', 'mesial')], 36)).toBeNull()
  })

  it('toothOrtho devolve bráquete ou banda', () => {
    expect(toothOrtho(marks, 36)?.kind).toBe('bracket')
    expect(toothOrtho([mark(36, 'band')], 36)?.kind).toBe('band')
    expect(toothOrtho(marks, 11)).toBeNull()
    expect(toothOrtho([mark(36, 'crown')], 36)).toBeNull()
  })

  it('surfaceMarks lista planejada antes da existente, só da face e do dente', () => {
    expect(surfaceMarks(marks, 36, 'mesial').map(m => m.kind)).toEqual(['cavity', 'restoration'])
    expect(surfaceMarks([mark(36, 'restoration', 'mesial'), mark(36, 'cavity', 'mesial', 'planned')], 36, 'mesial').map(m => m.kind))
      .toEqual(['cavity', 'restoration'])
    expect(surfaceMarks(marks, 36, 'distal')).toEqual([])
    expect(surfaceMarks(marks, 37, 'mesial')).toEqual([])
  })

  it('isToothAbsent só para o estado ausente', () => {
    expect(isToothAbsent(marks, 11)).toBe(true)
    expect(isToothAbsent(marks, 36)).toBe(false)
    expect(isToothAbsent(marks, 12)).toBe(false)
  })

  it('canMarkAbsent exige dente sem face nem aparelho', () => {
    expect(canMarkAbsent(marks, 36)).toBe(false)
    expect(canMarkAbsent([mark(36, 'band')], 36)).toBe(false)
    expect(canMarkAbsent([mark(36, 'cavity', 'mesial')], 36)).toBe(false)
    expect(canMarkAbsent([mark(36, 'crown')], 36)).toBe(true)
    expect(canMarkAbsent(marks, 12)).toBe(true)
    expect(canMarkAbsent([mark(37, 'bracket')], 36)).toBe(true)
  })
})

describe('rótulos', () => {
  it('markLabel: tipo e face quando há face', () => {
    expect(markLabel(mark(36, 'cavity', 'occlusal'))).toBe('Cárie · Oclusal')
    expect(markLabel(mark(11, 'restoration', 'occlusal'))).toBe('Restauração · Incisal')
    expect(markLabel(mark(36, 'crown'))).toBe('Coroa')
  })

  it('eventChange descreve de → para', () => {
    expect(eventChange({ from_status: null, to_status: 'planned' })).toBe('Sem marcação → Planejado')
    expect(eventChange({ from_status: 'planned', to_status: 'existing' })).toBe('Planejado → Existente')
    expect(eventChange({ from_status: 'existing', to_status: null })).toBe('Existente → Sem marcação')
  })

  it('todo tipo tem rótulo e pertence a um só grupo', () => {
    const groups = [SURFACE_KINDS, STATE_KINDS, ORTHO_KINDS].flat()
    expect(new Set(groups).size).toBe(groups.length)
    expect(Object.keys(KIND_LABELS).sort()).toEqual([...groups].sort())
  })
})

describe('cores e preenchimentos', () => {
  it('azul existente, vermelho planejado', () => {
    expect(statusColor('existing')).toBe('var(--color-info-accent)')
    expect(statusColor('planned')).toBe('var(--color-danger-accent)')
  })

  it('restauração é sólida; cárie e selante usam padrão', () => {
    expect(faceFill('restoration', 'existing')).toBe('var(--color-info-accent)')
    expect(faceFill('restoration', 'planned')).toBe('var(--color-danger-accent)')
    expect(faceFill('cavity', 'planned')).toBe('url(#odo-cavity-planned)')
    expect(faceFill('sealant', 'existing')).toBe('url(#odo-sealant-existing)')
  })
})

describe('toothSummary', () => {
  it('dente sem marcação está presente', () => {
    expect(toothSummary([mark(11, 'crown')], 12)).toBe('Dente 12: presente, sem marcações')
  })

  it('lista as marcações do dente com a situação', () => {
    const marks = [mark(36, 'crown'), mark(36, 'cavity', 'mesial', 'planned'), mark(37, 'absent')]
    expect(toothSummary(marks, 36)).toBe('Dente 36: Coroa (Existente); Cárie · Mesial (Planejado)')
  })
})

describe('constantes da tela', () => {
  it('faces na ordem da tela', () => {
    expect(SURFACES).toEqual(['occlusal', 'buccal', 'lingual', 'mesial', 'distal'])
  })

  it('grupos de tipos', () => {
    expect(SURFACE_KINDS).toEqual(['cavity', 'restoration', 'sealant'])
    expect(STATE_KINDS).toEqual(['absent', 'implant', 'crown', 'extraction_indicated'])
    expect(ORTHO_KINDS).toEqual(['bracket', 'band'])
  })

  it('rótulos em pt-BR', () => {
    expect(KIND_LABELS).toEqual({
      cavity: 'Cárie', restoration: 'Restauração', sealant: 'Selante',
      absent: 'Ausente', implant: 'Implante', crown: 'Coroa', extraction_indicated: 'Extração indicada',
      bracket: 'Bráquete', band: 'Banda'
    })
    expect(STATUS_LABELS).toEqual({ existing: 'Existente', planned: 'Planejado' })
    expect(DENTITION_LABELS).toEqual({ permanent: 'Permanentes', deciduous: 'Decíduos', mixed: 'Misto' })
  })
})

describe('toothType', () => {
  it.each([
    [11, 'incisor'], [22, 'incisor'], [33, 'canine'], [14, 'premolar'], [45, 'premolar'],
    [16, 'molar'], [38, 'molar'], [51, 'incisor'], [53, 'canine'], [54, 'molar'], [85, 'molar']
  ])('dente %i é %s', (tooth, type) => {
    expect(toothType(tooth)).toBe(type)
  })
})

describe('facePolygon', () => {
  it('as quatro faces laterais e a central formam a caixa (pontos conhecidos)', () => {
    expect(facePolygon('top', 40, 40)).toBe('0,0 40,0 28,12 12,12')
    expect(facePolygon('bottom', 40, 40)).toBe('12,28 28,28 40,40 0,40')
    expect(facePolygon('left', 40, 40)).toBe('0,0 12,12 12,28 0,40')
    expect(facePolygon('right', 40, 40)).toBe('40,0 40,40 28,28 28,12')
    expect(facePolygon('center', 40, 40)).toBe('12,12 28,12 28,28 12,28')
  })

  it('usa largura e altura próprias do tipo', () => {
    const { w, h } = TOOTH_SHAPES.molar
    expect(facePolygon('top', w, h)).toBe('0,0 38,0 26.6,10.8 11.4,10.8')
  })
})

describe('archFacePosition', () => {
  it('oclusal no centro, vestibular para fora e lingual para dentro, em qualquer dente', () => {
    for (const tooth of [16, 21, 36, 41, 55, 75]) {
      expect(archFacePosition(tooth, 'occlusal')).toBe('center')
      expect(archFacePosition(tooth, 'buccal')).toBe('top')
      expect(archFacePosition(tooth, 'lingual')).toBe('bottom')
    }
  })

  it.each([
    // [dente, lado da face mesial]
    [11, 'right'], [21, 'left'], [31, 'right'], [41, 'left'],
    [51, 'right'], [61, 'left'], [71, 'right'], [81, 'left']
  ] as const)('dente %i: mesial à %s e distal do lado oposto', (tooth, side) => {
    expect(archFacePosition(tooth, 'mesial')).toBe(side)
    expect(archFacePosition(tooth, 'distal')).toBe(side === 'right' ? 'left' : 'right')
  })
})

describe('surfaceSummary', () => {
  it('face sem marcação', () => {
    expect(surfaceSummary([], 36, 'mesial')).toBe('sem marcação')
  })

  it('lista a planejada primeiro, com situação', () => {
    const marks = [mark(36, 'restoration', 'mesial'), mark(36, 'cavity', 'mesial', 'planned'), mark(36, 'cavity', 'distal')]
    expect(surfaceSummary(marks, 36, 'mesial')).toBe('Cárie (Planejado); Restauração (Existente)')
  })
})

describe('VIEW_LABELS', () => {
  it('nomes das vistas', () => {
    expect(VIEW_LABELS).toEqual({ 'arch': 'Arcada', 'compact': 'Compacta', '3d': '3D' })
  })
})

describe('archSlots', () => {
  const [upper, lower] = archRows('permanent') as [ReturnType<typeof archRows>[0], ReturnType<typeof archRows>[0]]
  const mid = ARCH_BOX.width / 2

  it('um slot por dente, na ordem FDI da arcada', () => {
    expect(archSlots(upper).map(s => s.tooth)).toEqual(upper.teeth)
    expect(archSlots(lower).map(s => s.tooth)).toEqual(lower.teeth)
  })

  it('a ferradura é simétrica em relação à linha média', () => {
    for (const row of [upper, lower]) {
      const slots = archSlots(row)
      slots.forEach((s, i) => {
        const mirror = slots[slots.length - 1 - i]!
        expect(s.x + mirror.x).toBeCloseTo(2 * mid, 0)
        expect(s.y).toBeCloseTo(mirror.y, 0)
        expect(s.rotation + mirror.rotation).toBeCloseTo(0, 0)
      })
    }
  })

  it('18 fica na esquerda, 28 na direita; incisivos na frente e molares nas pontas', () => {
    const slots = archSlots(upper)
    const by = (tooth: number) => slots.find(s => s.tooth === tooth)!
    expect(by(18).x).toBeLessThan(mid)
    expect(by(28).x).toBeGreaterThan(mid)
    // arcada superior: linha média no alto (y menor) e molares embaixo
    expect(by(11).y).toBeLessThan(by(16).y)
    expect(by(11).y).toBeLessThan(by(18).y)
    expect(by(11).rotation).toBeCloseTo(-by(21).rotation, 0)
    expect(Math.abs(by(11).rotation)).toBeLessThan(15)
    expect(Math.abs(by(18).rotation)).toBeGreaterThan(60)
  })

  it('arcada inferior é espelhada: linha média embaixo, dente virado de cabeça para baixo', () => {
    const slots = archSlots(lower)
    const by = (tooth: number) => slots.find(s => s.tooth === tooth)!
    expect(by(41).y).toBeGreaterThan(by(46).y)
    expect(Math.abs(by(41).rotation)).toBeGreaterThan(165)
    expect(by(48).x).toBeLessThan(mid)
    expect(by(38).x).toBeGreaterThan(mid)
  })

  it('o giro mantém a vestibular para fora: o dente da esquerda gira para a esquerda', () => {
    const slots = archSlots(upper)
    expect(slots.find(s => s.tooth === 17)!.rotation).toBeLessThan(0)
    expect(slots.find(s => s.tooth === 27)!.rotation).toBeGreaterThan(0)
  })

  it('dentes vizinhos não se sobrepõem', () => {
    for (const row of [upper, lower, ...archRows('deciduous')]) {
      const slots = archSlots(row)
      for (let i = 1; i < slots.length; i++) {
        const a = slots[i - 1]!
        const b = slots[i]!
        const need = ((TOOTH_SHAPES[a.type].w * a.scale + TOOTH_SHAPES[b.type].w * b.scale) / 2) * 0.8
        expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThanOrEqual(need)
      }
    }
  })

  it('tudo cabe na área de desenho, inclusive os números', () => {
    for (const row of archRows('mixed')) {
      for (const s of archSlots(row, row.key.endsWith('deciduous'))) {
        for (const [x, y] of [[s.x, s.y], [s.labelX, s.labelY]] as const) {
          expect(x).toBeGreaterThan(0)
          expect(x).toBeLessThan(ARCH_BOX.width)
          expect(y).toBeGreaterThan(0)
          expect(y).toBeLessThan(ARCH_BOX.height)
        }
      }
    }
  })

  it('o número fica por fora da curva (permanente) e por dentro (decíduo aninhado)', () => {
    const [up] = archRows('permanent')
    const incisor = archSlots(up!).find(s => s.tooth === 11)!
    expect(incisor.labelY).toBeLessThan(incisor.y)
    const [, , dec] = archRows('mixed')
    const nested = archSlots(dec!, true).find(s => s.tooth === 81)!
    // inferior: linha média embaixo; "dentro" é para cima
    expect(nested.labelY).toBeLessThan(nested.y)
  })

  it('decíduo aninhado é menor e mais fechado que o permanente', () => {
    const outer = archSlots(upper).find(s => s.tooth === 11)!
    const [, deciduousUpper] = archRows('mixed')
    const inner = archSlots(deciduousUpper!, true).find(s => s.tooth === 51)!
    expect(inner.scale).toBeLessThan(outer.scale)
    expect(inner.y).toBeGreaterThan(outer.y)
  })
})

describe('viewSupportsDentition', () => {
  it.each([
    ['arch', 'permanent', true], ['arch', 'deciduous', true], ['arch', 'mixed', true],
    ['compact', 'permanent', true], ['compact', 'deciduous', true], ['compact', 'mixed', true],
    ['3d', 'permanent', true], ['3d', 'deciduous', false], ['3d', 'mixed', false]
  ] as const)('%s com dentição %s: %s', (view, dentition, expected) => {
    expect(viewSupportsDentition(view, dentition)).toBe(expected)
  })
})

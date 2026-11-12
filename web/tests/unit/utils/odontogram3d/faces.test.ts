import { describe, expect, it } from 'vitest'
import {
  FACE_ORDER, INCISAL_FROM, TABLE_CENTER, TABLE_NORMAL_Y, crownFaceParams, faceAt
} from '~/utils/odontogram3d/faces'
import { specOf } from '~/utils/odontogram3d/teeth'
import { SURFACES } from '~/utils/odontogram'
import type { Vec3 } from '~/utils/odontogram3d/math'

const molar = crownFaceParams(specOf(16))
const incisor = crownFaceParams(specOf(11))
const [hx, hz] = molar.table!

describe('crownFaceParams', () => {
  it('anteriores não têm mesa e usam a fração incisal', () => {
    expect(incisor.table).toBeNull()
    expect(incisor.incisalFrom).toBe(INCISAL_FROM)
    expect(incisor.height).toBe(specOf(11).CH)
  })

  it('posteriores têm mesa menor que a coroa, e a do molar é mais larga que a do pré-molar', () => {
    const spec = specOf(16)
    const pre = crownFaceParams(specOf(14))
    expect(hx).toBeLessThan(spec.MD / 2)
    expect(hz).toBeLessThan(spec.BL / 2)
    expect(hx).toBeGreaterThan(spec.MD / 2 * 0.9)
    expect(molar.table![0]).toBeGreaterThan(pre.table![0])
    expect(molar.incisalFrom).toBe(0)
  })

  it('o molar usa o perfil do molar e o pré-molar o do pré-molar', () => {
    expect(hx).toBeCloseTo(specOf(16).MD / 2 * (0.9 + 0.1 * 0.1726), 10)
    expect(hz).toBeCloseTo(specOf(16).BL / 2 * (0.64 + 0.36 * 0.1726), 10)
    const pre = crownFaceParams(specOf(14))
    expect(pre.table![0]).toBeCloseTo(specOf(14).MD / 2 * (0.84 + 0.16 * 0.1726), 10)
    expect(pre.table![1]).toBeCloseTo(specOf(14).BL / 2 * (0.60 + 0.40 * 0.1726), 10)
  })
})

describe('FACE_ORDER', () => {
  it('lista as cinco faces na ordem do shader e cobre SURFACES', () => {
    expect(FACE_ORDER).toEqual(['occlusal', 'buccal', 'lingual', 'mesial', 'distal'])
    expect([...FACE_ORDER].sort()).toEqual([...SURFACES].sort())
  })
})

describe('faceAt: paredes (normal horizontal)', () => {
  const table: Array<[string, Vec3, string]> = [
    ['+Z é vestibular', [0, 0, 1], 'buccal'],
    ['-Z é lingual', [0, 0, -1], 'lingual'],
    ['-X é mesial', [-1, 0, 0], 'mesial'],
    ['+X é distal', [1, 0, 0], 'distal'],
    ['diagonal com |z| maior é vestibular', [0.6, 0, 0.8], 'buccal'],
    ['diagonal com |x| maior é distal', [0.8, 0, 0.6], 'distal'],
    ['diagonal com |x| maior, negativa, é mesial', [-0.8, 0, -0.6], 'mesial'],
    ['empate |z| = |x| fica com vestibular/lingual', [0.707, 0, 0.707], 'buccal'],
    ['empate negativo em z é lingual', [0.707, 0, -0.707], 'lingual']
  ]
  it.each(table)('posterior: %s', (_n: string, n: Vec3, face: string) => {
    expect(faceAt(n, [hx * 1.2, 2, hz * 1.2], molar)).toBe(face)
  })
  it.each(table)('anterior: %s', (_n: string, n: Vec3, face: string) => {
    expect(faceAt(n, [0, 1, 0], incisor)).toBe(face)
  })
})

describe('faceAt: mesa oclusal dos posteriores', () => {
  const up: Vec3 = [0, 1, 0]

  it('o centro da mesa é oclusal', () => {
    expect(faceAt(up, [0, 5, 0], molar)).toBe('occlusal')
    expect(faceAt(up, [hx * 0.49, 5, hz * 0.49], molar)).toBe('occlusal')
    expect(faceAt(up, [-hx * 0.49, 5, -hz * 0.49], molar)).toBe('occlusal')
  })

  it('fora do centro, a borda da mesa vira a parede mais próxima', () => {
    expect(faceAt(up, [0, 5, hz * 0.9], molar)).toBe('buccal')
    expect(faceAt(up, [0, 5, -hz * 0.9], molar)).toBe('lingual')
    expect(faceAt(up, [-hx * 0.9, 5, 0], molar)).toBe('mesial')
    expect(faceAt(up, [hx * 0.9, 5, 0], molar)).toBe('distal')
  })

  it('nos cantos, vence o eixo mais distante do centro (empate fica com vestibular/lingual)', () => {
    expect(faceAt(up, [hx * 0.6, 5, hz * 0.9], molar)).toBe('buccal')
    expect(faceAt(up, [hx * 0.9, 5, hz * 0.6], molar)).toBe('distal')
    expect(faceAt(up, [-hx * 0.9, 5, -hz * 0.6], molar)).toBe('mesial')
    expect(faceAt(up, [hx * 0.7, 5, hz * 0.7], molar)).toBe('buccal')
    expect(faceAt(up, [hx * 0.7, 5, -hz * 0.7], molar)).toBe('lingual')
  })

  it('o limite do centro é 0,5 da meia-mesa, excluído', () => {
    expect(faceAt(up, [hx * TABLE_CENTER, 5, 0], molar)).toBe('distal')
    expect(faceAt(up, [0, 5, hz * TABLE_CENTER], molar)).toBe('buccal')
    expect(faceAt(up, [hx * (TABLE_CENTER - 0.001), 5, 0], molar)).toBe('occlusal')
  })

  it('a altura do ponto não importa nos posteriores', () => {
    expect(faceAt(up, [0, 0, 0], molar)).toBe('occlusal')
    expect(faceAt([1, 0, 0], [0, 100, 0], molar)).toBe('distal')
  })

  it('normal inclinada abaixo de 0,52 não é oclusal, mesmo no centro', () => {
    expect(faceAt([0, TABLE_NORMAL_Y, 0.85], [0, 5, 0], molar)).toBe('buccal')
    expect(faceAt([0, TABLE_NORMAL_Y + 0.01, 0.85], [0, 5, 0], molar)).toBe('occlusal')
  })

  it('usa a mesa do dente: o ponto fora da mesa do pré-molar pode estar dentro da do molar', () => {
    const pre = crownFaceParams(specOf(14))
    const x = molar.table![0] * 0.45
    expect(faceAt(up, [x, 5, 0], molar)).toBe('occlusal')
    expect(faceAt(up, [x * 1.4, 5, 0], pre)).toBe('distal')
  })
})

describe('faceAt: borda incisal dos anteriores', () => {
  const side: Vec3 = [0, 0, 1]

  it('normal voltada para cima é incisal em qualquer altura', () => {
    expect(faceAt([0, 1, 0], [0, 0, 0], incisor)).toBe('occlusal')
    expect(faceAt([0, TABLE_NORMAL_Y + 0.01, 0.8], [0, 1, 0], incisor)).toBe('occlusal')
  })

  it('normal horizontal só é incisal acima de 84% da altura', () => {
    const h = incisor.height
    expect(faceAt(side, [0, h * 0.5, 0], incisor)).toBe('buccal')
    expect(faceAt(side, [0, h * INCISAL_FROM - 0.01, 0], incisor)).toBe('buccal')
    expect(faceAt(side, [0, h * INCISAL_FROM, 0], incisor)).toBe('buccal')
    expect(faceAt(side, [0, h * INCISAL_FROM + 0.01, 0], incisor)).toBe('occlusal')
  })

  it('normal com y logo abaixo de 0,52 não é incisal na parte baixa', () => {
    expect(faceAt([0, TABLE_NORMAL_Y, 0.85], [0, 1, 0], incisor)).toBe('buccal')
  })

  it('a mesa não existe: nenhuma coordenada x/z muda o resultado', () => {
    expect(faceAt([0, 1, 0], [50, 1, 50], incisor)).toBe('occlusal')
    expect(faceAt([-1, 0, 0], [50, 1, 50], incisor)).toBe('mesial')
  })
})

describe('faceAt: dentes reais da arcada', () => {
  it('um ponto na parede vestibular do molar e outro no lingual', () => {
    const spec = specOf(16)
    expect(faceAt([0, 0.1, 1], [0, spec.CH * 0.4, spec.BL / 2], crownFaceParams(spec))).toBe('buccal')
    expect(faceAt([0, 0.1, -1], [0, spec.CH * 0.4, -spec.BL / 2], crownFaceParams(spec))).toBe('lingual')
  })
})

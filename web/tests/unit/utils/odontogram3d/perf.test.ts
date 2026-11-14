import { describe, expect, it } from 'vitest'
import { REPORT_HEADER, TARGETS, frameStats, makeReport, reportRow, seconds, verdicts } from '~/utils/odontogram3d/perf'
import type { PerfReport, ViewerTiming } from '~/utils/odontogram3d/perf'

const timing = (over: Partial<ViewerTiming> = {}): ViewerTiming => (
  { firstFrame: 1300, skullMs: 800, mandibleMs: 400, ready: 3000, ...over }
)
const report = (over: Partial<PerfReport> = {}): PerfReport => (
  { teethMs: 300, boneMs: 2000, boneBuildMs: 1200, spin: null, recovery: null, ...over }
)

describe('TARGETS', () => {
  it('guarda as metas da issue', () => {
    expect(TARGETS).toEqual({ teethMs: 500, boneMs: 2500, fps: 30 })
  })
})

describe('frameStats', () => {
  it('sem intervalos válidos devolve null', () => {
    expect(frameStats([])).toBeNull()
    expect(frameStats([0, -4, Number.NaN, Number.POSITIVE_INFINITY])).toBeNull()
  })

  it('60 quadros por segundo certinhos', () => {
    const s = frameStats(Array.from({ length: 60 }, () => 1000 / 60))!
    expect(s.frames).toBe(60)
    expect(s.fps).toBeCloseTo(60, 6)
    expect(s.p95Ms).toBeCloseTo(1000 / 60, 6)
    expect(s.worstMs).toBeCloseTo(1000 / 60, 6)
  })

  it('fps é quadros ÷ tempo, não o inverso da média dos intervalos mais rápidos', () => {
    // 3 quadros em 100 ms + 1 em 700 ms: 4 quadros em 800 ms = 5 q/s.
    const s = frameStats([100 / 3, 100 / 3, 100 / 3, 700])!
    expect(s.fps).toBeCloseTo(5, 6)
    expect(s.worstMs).toBe(700)
  })

  it('p95 é o posto mais próximo (20 quadros: o 19º)', () => {
    const deltas = [...Array.from({ length: 19 }, (_, i) => 10 + i), 500]
    const s = frameStats(deltas)!
    expect(s.p95Ms).toBe(28)
    expect(s.worstMs).toBe(500)
  })

  it('p95 com poucos quadros cai no maior', () => {
    expect(frameStats([16, 40])!.p95Ms).toBe(40)
    expect(frameStats([16])!.p95Ms).toBe(16)
  })

  it('não depende da ordem dos intervalos', () => {
    const a = frameStats([30, 10, 20, 500, 15])!
    const b = frameStats([500, 15, 20, 30, 10])!
    expect(a).toEqual(b)
  })

  it('ignora intervalos inválidos no meio da série', () => {
    const s = frameStats([20, Number.NaN, 20, 0, -1])!
    expect(s.frames).toBe(2)
    expect(s.fps).toBeCloseTo(50, 6)
  })
})

describe('makeReport', () => {
  it('conta teethMs e boneMs desde a escolha da vista', () => {
    const r = makeReport(1000, timing(), null, null)
    expect(r.teethMs).toBe(300)
    expect(r.boneMs).toBe(2000)
    expect(r.boneBuildMs).toBe(1200)
    expect(r.spin).toBeNull()
    expect(r.recovery).toBeNull()
  })

  it('marca ausente fica null, sem virar número', () => {
    const r = makeReport(1000, timing({ firstFrame: null, ready: null, skullMs: null, mandibleMs: null }), null, null)
    expect(r.teethMs).toBeNull()
    expect(r.boneMs).toBeNull()
    expect(r.boneBuildMs).toBeNull()
  })

  it('malha só conta com crânio e mandíbula medidos', () => {
    expect(makeReport(0, timing({ skullMs: 900, mandibleMs: null }), null, null).boneBuildMs).toBeNull()
    expect(makeReport(0, timing({ skullMs: null, mandibleMs: 90 }), null, null).boneBuildMs).toBeNull()
    expect(makeReport(0, timing({ skullMs: 0, mandibleMs: 0 }), null, null).boneBuildMs).toBe(0)
  })

  it('repassa giro e recuperação', () => {
    const spin = { frames: 90, fps: 30, p95Ms: 40, worstMs: 80 }
    const r = makeReport(0, timing(), spin, { ms: 120 })
    expect(r.spin).toBe(spin)
    expect(r.recovery).toEqual({ ms: 120 })
  })
})

describe('verdicts', () => {
  it('sem medida, tudo pendente', () => {
    expect(verdicts(report({ teethMs: null, boneMs: null }))).toEqual({
      teeth: 'pending', bone: 'pending', spin: 'pending', recovery: 'pending'
    })
  })

  it.each([
    [500, 'ok'], [499, 'ok'], [501, 'miss'], [0, 'ok']
  ])('dentes em %i ms: %s (limite incluso)', (ms: number, expected: string) => {
    expect(verdicts(report({ teethMs: ms })).teeth).toBe(expected)
  })

  it.each([
    [2500, 'ok'], [2501, 'miss']
  ])('osso em %i ms: %s (limite incluso)', (ms: number, expected: string) => {
    expect(verdicts(report({ boneMs: ms })).bone).toBe(expected)
  })

  it.each([
    [30, 'ok'], [29.9, 'miss'], [60, 'ok']
  ])('giro a %f q/s: %s (30 conta)', (fps: number, expected: string) => {
    expect(verdicts(report({ spin: { frames: 90, fps, p95Ms: 20, worstMs: 30 } })).spin).toBe(expected)
  })

  it('contexto: voltou é ok, não voltou é falha', () => {
    expect(verdicts(report({ recovery: { ms: 0 } })).recovery).toBe('ok')
    expect(verdicts(report({ recovery: { ms: null } })).recovery).toBe('miss')
  })
})

describe('seconds', () => {
  it.each([
    [null, '—'], [0, '0,00 s'], [1234, '1,23 s'], [2500, '2,50 s'], [12, '0,01 s']
  ])('%s → %s', (ms: number | null, expected: string) => {
    expect(seconds(ms)).toBe(expected)
  })
})

describe('reportRow', () => {
  it('cabeçalho e linha têm o mesmo número de colunas', () => {
    const cols = (s: string) => s.split('\n')[0]!.split('|').length
    expect(cols(REPORT_HEADER)).toBe(reportRow('x', report()).split('|').length)
  })

  it('linha completa', () => {
    const r = report({
      spin: { frames: 180, fps: 47.6, p95Ms: 31.2, worstMs: 90 }, recovery: { ms: 142.4 }
    })
    expect(reportRow('Galaxy A54', r)).toBe(
      '| Galaxy A54 | 0,30 s ✅ | 2,00 s (malha 1,20 s) ✅ | 48 q/s (p95 31 ms) ✅ | voltou em 142 ms ✅ |'
    )
  })

  it('metas que falham levam ❌; o que falta vira traço', () => {
    const r = report({
      teethMs: 800, boneMs: 4000, spin: { frames: 60, fps: 20, p95Ms: 70, worstMs: 120 }, recovery: { ms: null }
    })
    expect(reportRow('iPhone', r)).toBe(
      '| iPhone | 0,80 s ❌ | 4,00 s (malha 1,20 s) ❌ | 20 q/s (p95 70 ms) ❌ | não voltou ❌ |'
    )
    expect(reportRow('Notebook', report({ teethMs: null, boneMs: null, boneBuildMs: null }))).toBe(
      '| Notebook | — | — | — | — |'
    )
  })

  it('nome vazio vira "sem nome" e a barra do nome não quebra a tabela', () => {
    expect(reportRow('   ', report())).toContain('| sem nome |')
    expect(reportRow('A | B', report())).toContain('| A / B |')
  })

  it('nome sai sem espaços nas pontas', () => {
    expect(reportRow('  Moto G  ', report()).startsWith('| Moto G |')).toBe(true)
  })
})

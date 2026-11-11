/**
 * Medição de desempenho da vista 3D em aparelho real (O3D-10): metas da
 * issue, estatística dos quadros, veredito por meta e a linha da tabela do
 * PR. Só aritmética e texto; quem lê o relógio e a GPU é `gl/viewer.ts`.
 */

/** Metas propostas (docs/plan/odontograma-3d.md, O3D-10). Tempos em ms. */
export const TARGETS = { teethMs: 500, boneMs: 2500, fps: 30 } as const

export interface FrameStats {
  frames: number
  /** Quadros por segundo no período (quadros ÷ tempo). */
  fps: number
  /** Duração do quadro que 95% dos quadros não passam (ms). */
  p95Ms: number
  worstMs: number
}

/** Estatística de intervalos entre quadros (ms). `null` sem intervalos válidos. */
export function frameStats(deltas: readonly number[]): FrameStats | null {
  const valid = deltas.filter(d => Number.isFinite(d) && d > 0)
  if (valid.length === 0) return null
  const total = valid.reduce((sum, d) => sum + d, 0)
  const sorted = [...valid].sort((a, b) => a - b)
  // Posto mais próximo: o menor valor que cobre 95% dos quadros.
  const p95 = sorted[Math.ceil(sorted.length * 0.95) - 1]!
  return { frames: valid.length, fps: (valid.length / total) * 1000, p95Ms: p95, worstMs: sorted[sorted.length - 1]! }
}

/** Marcas de `performance.now()` que o visualizador anota ao subir. */
export interface ViewerTiming {
  /** Primeiro quadro com os dentes, já apresentado. */
  firstFrame: number | null
  /** Tempo de gerar o crânio e a mandíbula (ms cada). */
  skullMs: number | null
  mandibleMs: number | null
  /** Osso gerado e na tela. */
  ready: number | null
}

/** Resultado do teste de contexto perdido: `ms` é o tempo de restaurar até o quadro seguinte; `null` = não voltou. */
export interface RecoveryResult { ms: number | null }

export interface PerfReport {
  /** Da escolha da vista até o primeiro quadro com dentes. */
  teethMs: number | null
  /** Da escolha da vista até o osso na tela. */
  boneMs: number | null
  /** Parte do osso que é geração de malha (crânio + mandíbula), para ver o ganho de cada corte. */
  boneBuildMs: number | null
  spin: FrameStats | null
  recovery: RecoveryResult | null
}

export type Verdict = 'ok' | 'miss' | 'pending'

const since = (start: number, mark: number | null) => (mark === null ? null : mark - start)

/** Monta o relatório a partir das marcas (`start` é o instante em que a vista foi escolhida). */
export function makeReport(
  start: number, timing: ViewerTiming, spin: FrameStats | null, recovery: RecoveryResult | null
): PerfReport {
  const { skullMs, mandibleMs } = timing
  return {
    teethMs: since(start, timing.firstFrame),
    boneMs: since(start, timing.ready),
    boneBuildMs: skullMs === null || mandibleMs === null ? null : skullMs + mandibleMs,
    spin,
    recovery
  }
}

/** Dentro da meta é `ok`; sem medida ainda é `pending`. */
export function verdicts(r: PerfReport): Record<'teeth' | 'bone' | 'spin' | 'recovery', Verdict> {
  const within = (value: number | null, max: number): Verdict => value === null ? 'pending' : value <= max ? 'ok' : 'miss'
  return {
    teeth: within(r.teethMs, TARGETS.teethMs),
    bone: within(r.boneMs, TARGETS.boneMs),
    spin: r.spin === null ? 'pending' : r.spin.fps >= TARGETS.fps ? 'ok' : 'miss',
    recovery: r.recovery === null ? 'pending' : r.recovery.ms === null ? 'miss' : 'ok'
  }
}

export const seconds = (ms: number | null): string => (ms === null ? '—' : `${(ms / 1000).toFixed(2).replace('.', ',')} s`)

/** Colunas da tabela do PR; mantém a ordem de `reportRow`. */
export const REPORT_HEADER = '| Aparelho | Dentes | Osso | Giro | Contexto |\n| -- | --: | --: | --: | -- |'

/** Só medidas existentes chegam aqui: sem medida a coluna é um traço. */
const mark = (v: Verdict): string => v === 'ok' ? '✅' : '❌'

/** Linha da tabela de medidas do PR (pt-BR, vírgula decimal). */
export function reportRow(device: string, r: PerfReport): string {
  const v = verdicts(r)
  const spin = r.spin
    ? `${r.spin.fps.toFixed(0)} q/s (p95 ${r.spin.p95Ms.toFixed(0)} ms) ${mark(v.spin)}`
    : '—'
  const recovery = r.recovery
    ? r.recovery.ms === null ? `não voltou ${mark('miss')}` : `voltou em ${r.recovery.ms.toFixed(0)} ms ${mark('ok')}`
    : '—'
  const bone = r.boneMs === null ? '—' : `${seconds(r.boneMs)} (malha ${seconds(r.boneBuildMs)}) ${mark(v.bone)}`
  const teeth = r.teethMs === null ? '—' : `${seconds(r.teethMs)} ${mark(v.teeth)}`
  // Barra vertical no nome do aparelho quebraria a tabela.
  return `| ${device.trim().replaceAll('|', '/') || 'sem nome'} | ${teeth} | ${bone} | ${spin} | ${recovery} |`
}

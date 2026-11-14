import { describe, expect, it } from 'vitest'
import { mountSuspended } from '@nuxt/test-utils/runtime'
import OdontogramPerfPanel from '~/components/odontogram/OdontogramPerfPanel.vue'
import type { PerfReport } from '~/utils/odontogram3d/perf'

const report: PerfReport = {
  teethMs: 300,
  boneMs: 3100,
  boneBuildMs: 1800,
  spin: { frames: 150, fps: 50, p95Ms: 25, worstMs: 60 },
  recovery: null
}

describe('OdontogramPerfPanel', () => {
  it('mostra cada medida, o veredito e a linha da tabela', async () => {
    const w = await mountSuspended(OdontogramPerfPanel, { props: { report, device: null, busy: null } })
    expect(w.get('[data-testid=perf-teeth]').text()).toBe('0,30 s')
    expect(w.get('[data-testid=perf-bone]').text()).toBe('3,10 s (malha 1,80 s)')
    expect(w.get('[data-testid=perf-spin]').text()).toBe('50 q/s · p95 25 ms')
    expect(w.get('[data-testid=perf-recovery]').text()).toBe('—')
    expect(w.text()).toContain('Dentro da meta')
    expect(w.text()).toContain('Fora da meta')
    expect(w.text()).toContain('Sem medida')
    expect(w.get('[data-testid=perf-line]').text()).toBe('| sem nome | 0,30 s ✅ | 3,10 s (malha 1,80 s) ❌ | 50 q/s (p95 25 ms) ✅ | — |')
  })

  it('os botões emitem e ficam travados enquanto mede', async () => {
    const w = await mountSuspended(OdontogramPerfPanel, { props: { report, device: null, busy: null } })
    await w.get('[data-testid=perf-run-spin]').trigger('click')
    await w.get('[data-testid=perf-run-context]').trigger('click')
    expect(w.emitted('spin')).toHaveLength(1)
    expect(w.emitted('context')).toHaveLength(1)

    await w.setProps({ busy: 'spin' })
    expect(w.get('[data-testid=perf-run-spin]').attributes('disabled')).toBeDefined()
    expect(w.get('[data-testid=perf-run-context]').attributes('disabled')).toBeDefined()
  })

  it('mostra o aparelho quando conhecido', async () => {
    const device = { userAgent: 'UA', gpu: 'Mali-G57', webgl: 2 as const, dpr: 2.5, canvas: '900×600', cores: 8 }
    const w = await mountSuspended(OdontogramPerfPanel, { props: { report, device, busy: null } })
    const text = w.get('[data-testid=perf-device]').text().replace(/\s+/g, ' ')
    expect(text).toContain('Mali-G57 · WebGL 2 · densidade 2.5 · canvas 900×600 · 8 núcleos')
    expect(text).toContain('UA')
  })
})

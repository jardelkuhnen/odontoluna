import { vi } from 'vitest'
import type { ViewerHandlers } from '~/utils/odontogram3d/gl/viewer'

/** Viewer falso: o happy-dom não tem WebGL, então o componente é testado contra este. */
export class FakeViewer {
  static instances: FakeViewer[] = []

  readonly setMarks = vi.fn()
  readonly setSelection = vi.fn()
  readonly setBone = vi.fn()
  readonly setJaw = vi.fn()
  readonly setNumbers = vi.fn()
  readonly setReadonly = vi.fn()
  readonly applyPreset = vi.fn()
  readonly zoomBy = vi.fn()
  readonly themeChanged = vi.fn()
  readonly screenOf = vi.fn(() => null)
  readonly dispose = vi.fn()

  constructor(readonly canvas: HTMLCanvasElement, readonly stage: HTMLElement, readonly handlers: ViewerHandlers) {
    FakeViewer.instances.push(this)
  }
}

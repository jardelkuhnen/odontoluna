<script setup lang="ts">
/**
 * Campo de assinatura com o dedo (ou caneta/mouse): canvas com eventos de
 * ponteiro. Os traços ficam em coordenadas relativas ao tamanho do campo e
 * são redesenhados quando ele muda (girar o tablet não apaga a assinatura).
 * `toPng()` exporta em preto sobre fundo branco.
 */
type Point = [number, number]

const emit = defineEmits<{ 'update:empty': [empty: boolean] }>()

const canvas = ref<HTMLCanvasElement | null>(null)
const strokes: Point[][] = []
let drawing = false
let observer: ResizeObserver | null = null

function context() {
  return canvas.value?.getContext('2d') ?? null
}

function redraw() {
  const el = canvas.value
  const ctx = context()
  if (!el || !ctx) return
  ctx.clearRect(0, 0, el.width, el.height)
  ctx.lineWidth = 2.5 * (window.devicePixelRatio || 1)
  ctx.lineCap = 'round'
  ctx.lineJoin = 'round'
  ctx.strokeStyle = '#000'
  ctx.fillStyle = '#000'
  for (const stroke of strokes) {
    const [first, ...rest] = stroke
    if (!first) continue
    ctx.beginPath()
    ctx.moveTo(first[0] * el.width, first[1] * el.height)
    if (!rest.length) {
      // Toque sem arrastar: um ponto.
      ctx.arc(first[0] * el.width, first[1] * el.height, ctx.lineWidth / 2, 0, Math.PI * 2)
      ctx.fill()
      continue
    }
    for (const [x, y] of rest) ctx.lineTo(x * el.width, y * el.height)
    ctx.stroke()
  }
}

function fit() {
  const el = canvas.value
  if (!el) return
  const ratio = window.devicePixelRatio || 1
  const width = Math.round(el.clientWidth * ratio)
  const height = Math.round(el.clientHeight * ratio)
  if (width === 0 || height === 0 || (el.width === width && el.height === height)) return
  el.width = width
  el.height = height
  redraw()
}

function point(e: PointerEvent): Point {
  const rect = canvas.value!.getBoundingClientRect()
  return [(e.clientX - rect.left) / rect.width, (e.clientY - rect.top) / rect.height]
}

function start(e: PointerEvent) {
  if (!canvas.value) return
  canvas.value.setPointerCapture?.(e.pointerId)
  drawing = true
  strokes.push([point(e)])
  redraw()
  emit('update:empty', false)
}

function move(e: PointerEvent) {
  if (!drawing) return
  strokes.at(-1)?.push(point(e))
  redraw()
}

function end() {
  drawing = false
}

function clear() {
  strokes.length = 0
  drawing = false
  redraw()
  emit('update:empty', true)
}

/** PNG (data URL) da assinatura em preto sobre branco; null sem nenhum traço. */
function toPng(): string | null {
  const el = canvas.value
  if (!el || !strokes.length) return null
  const out = document.createElement('canvas')
  out.width = el.width
  out.height = el.height
  const ctx = out.getContext('2d')!
  ctx.fillStyle = '#fff'
  ctx.fillRect(0, 0, out.width, out.height)
  ctx.drawImage(el, 0, 0)
  return out.toDataURL('image/png')
}

onMounted(() => {
  fit()
  observer = new ResizeObserver(fit)
  if (canvas.value) observer.observe(canvas.value)
})
onBeforeUnmount(() => observer?.disconnect())

defineExpose({ clear, toPng })
</script>

<template>
  <canvas
    ref="canvas"
    class="block w-full h-56 sm:h-72 rounded-token-md bg-white border border-default touch-none cursor-crosshair"
    role="img"
    aria-label="Campo de assinatura: desenhe com o dedo"
    data-testid="signature-pad"
    @pointerdown.prevent="start"
    @pointermove.prevent="move"
    @pointerup="end"
    @pointercancel="end"
    @pointerleave="end"
  />
</template>

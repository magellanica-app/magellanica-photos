import { ref } from 'vue'

export const MAX_ZOOM = 16

interface Point {
  x: number
  y: number
}

// One zoom and pan shared by every pane of the comparison. The shift is a
// fraction of the pane's own size, so panes of different sizes show the same
// part of their photo. A point is a fraction of the pane too, from its centre.
export function useCompareZoom() {
  const scale = ref(1)
  const fx = ref(0)
  const fy = ref(0)

  const pointers = new Map<number, Point>()
  let pinch = 0

  function clampShift() {
    if (scale.value <= 1) {
      fx.value = 0
      fy.value = 0
      return
    }
    const limit = (scale.value - 1) / 2
    fx.value = Math.min(limit, Math.max(-limit, fx.value))
    fy.value = Math.min(limit, Math.max(-limit, fy.value))
  }

  // Zooms so that the part of the photo under the point stays under it.
  function zoomAt(point: Point, next: number) {
    const target = Math.min(MAX_ZOOM, Math.max(1, next))
    const u = { x: (point.x - fx.value) / scale.value, y: (point.y - fy.value) / scale.value }
    scale.value = target
    fx.value = point.x - u.x * target
    fy.value = point.y - u.y * target
    clampShift()
  }

  function reset() {
    scale.value = 1
    fx.value = 0
    fy.value = 0
  }

  function zoomBy(factor: number) {
    zoomAt({ x: 0, y: 0 }, scale.value * factor)
  }

  function local(event: { clientX: number; clientY: number }, element: Element): Point {
    const rect = element.getBoundingClientRect()
    return { x: (event.clientX - rect.left) / rect.width - 0.5, y: (event.clientY - rect.top) / rect.height - 0.5 }
  }

  function onWheel(event: WheelEvent) {
    // A pinch on a trackpad arrives as a wheel with ctrlKey, with small steps.
    const speed = event.ctrlKey ? 0.01 : 0.0025
    zoomAt(local(event, event.currentTarget as Element), scale.value * Math.exp(-event.deltaY * speed))
  }

  function onPointerDown(event: PointerEvent) {
    const element = event.currentTarget as Element
    element.setPointerCapture(event.pointerId)
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY })
    if (pointers.size === 2) {
      const [a, b] = [...pointers.values()] as [Point, Point]
      pinch = Math.hypot(a.x - b.x, a.y - b.y)
    }
  }

  function onPointerMove(event: PointerEvent) {
    const previous = pointers.get(event.pointerId)
    if (!previous) {
      return
    }
    const element = event.currentTarget as Element
    const rect = element.getBoundingClientRect()
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY })
    if (pointers.size === 2) {
      const [a, b] = [...pointers.values()] as [Point, Point]
      const distance = Math.hypot(a.x - b.x, a.y - b.y)
      if (pinch > 0 && distance > 0) {
        const middle = local({ clientX: (a.x + b.x) / 2, clientY: (a.y + b.y) / 2 }, element)
        zoomAt(middle, scale.value * (distance / pinch))
      }
      pinch = distance
      return
    }
    if (scale.value > 1) {
      fx.value += (event.clientX - previous.x) / rect.width
      fy.value += (event.clientY - previous.y) / rect.height
      clampShift()
    }
  }

  function onPointerUp(event: PointerEvent) {
    pointers.delete(event.pointerId)
    pinch = 0
  }

  function onDoubleClick(event: MouseEvent) {
    zoomAt(local(event, event.currentTarget as Element), scale.value > 1 ? 1 : 3)
  }

  return { scale, fx, fy, reset, zoomBy, onWheel, onPointerDown, onPointerMove, onPointerUp, onDoubleClick }
}

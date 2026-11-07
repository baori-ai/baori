import { useRef, useState, type KeyboardEvent, type PointerEvent } from 'react'

import type { Pan } from '../diagram/stage/frame.js'

const ARROW_STEP = 96
const DRAG_FROM = 4
const ARROWS: Readonly<Record<string, Pan>> = {
  ArrowLeft: { x: ARROW_STEP, y: 0 },
  ArrowRight: { x: -ARROW_STEP, y: 0 },
  ArrowUp: { x: 0, y: ARROW_STEP },
  ArrowDown: { x: 0, y: -ARROW_STEP },
}

export interface StageMoves {
  readonly onFocus: (event: { readonly target: EventTarget }) => void
  readonly onKeyDown: (event: KeyboardEvent) => void
  readonly onWheel: (event: { readonly deltaX: number; readonly deltaY: number }) => void
  readonly onPointerDown: (event: PointerEvent) => void
  readonly onPointerMove: (event: PointerEvent) => void
  readonly onPointerUp: () => void
  readonly onPointerLeave: () => void
  readonly onClickCapture: (event: { readonly detail: number; stopPropagation: () => void }) => void
}

interface MoveEdges {
  readonly panBy: (by: Pan) => void
  readonly focusOn: (path: string) => void
}

const pathOfFocus = (target: EventTarget): string | null | undefined =>
  target instanceof Element ? target.closest('[data-step]')?.getAttribute('data-step') : undefined

type DragMoves = Pick<
  StageMoves,
  'onPointerDown' | 'onPointerMove' | 'onPointerUp' | 'onPointerLeave' | 'onClickCapture'
>

interface Drag {
  readonly moves: DragMoves
  readonly dragging: boolean
  readonly isPressed: () => boolean
}

const useDrag = (panBy: MoveEdges['panBy']): Drag => {
  const [dragging, setDragging] = useState(false)
  const drag = useRef<Pan | undefined>(undefined)
  const dragged = useRef(false)
  const endDrag = (): void => {
    drag.current = undefined
    setDragging(false)
  }
  const moves: DragMoves = {
    onPointerDown: ({ clientX, clientY }) => {
      drag.current = { x: clientX, y: clientY }
      dragged.current = false
    },
    onPointerMove: ({ clientX, clientY }) => {
      const from = drag.current
      if (from === undefined) return
      const by = { x: clientX - from.x, y: clientY - from.y }
      if (!dragged.current && Math.hypot(by.x, by.y) < DRAG_FROM) return
      dragged.current = true
      setDragging(true)
      drag.current = { x: clientX, y: clientY }
      panBy(by)
    },
    onPointerUp: endDrag,
    onPointerLeave: endDrag,
    onClickCapture: (event) => {
      if (dragged.current && event.detail !== 0) event.stopPropagation()
      dragged.current = false
    },
  }
  return { moves, dragging, isPressed: () => drag.current !== undefined }
}

/**
 * Keyboard and pointer on the stage: arrows, wheel and drag pan, and focus by keyboard aims at what
 * it landed on. A press also focuses, but aiming then would move the step from under the release.
 */
export function useStageMoves({ panBy, focusOn }: MoveEdges): {
  readonly moves: StageMoves
  readonly dragging: boolean
} {
  const { moves, dragging, isPressed } = useDrag(panBy)
  return {
    dragging,
    moves: {
      ...moves,
      onFocus: ({ target }) => {
        const path = pathOfFocus(target)
        if (typeof path === 'string' && !isPressed()) focusOn(path)
      },
      onKeyDown: (event) => {
        const by = ARROWS[event.key]
        if (by === undefined) return
        event.preventDefault()
        panBy(by)
      },
      onWheel: ({ deltaX, deltaY }) => {
        panBy({ x: deltaX === 0 ? -deltaY : -deltaX, y: 0 })
      },
    },
  }
}

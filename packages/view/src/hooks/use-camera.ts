import { useState, type RefObject } from 'react'

import {
  fittedFrame,
  followFrame,
  hasOffStage,
  NO_PAN,
  nodeOfPath,
  reinedPan,
  type Frame,
  type Pan,
} from '../diagram/stage/frame.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { useRoom } from './use-room.js'
import { useStageMoves, type StageMoves } from './use-stage-moves.js'

interface Moved {
  readonly aim: string | undefined
  readonly fitted: boolean
  readonly focus?: string
  readonly pan: Pan
}

export interface Camera {
  readonly frame: Frame
  readonly offStage: boolean
  readonly dragging: boolean
  readonly moves: StageMoves
}

/** The stage's frame: fitted with the panel closed; with it open, the aim centred, and movable by hand. */
export function useCamera(
  stage: RefObject<HTMLElement | null>,
  graph: PlanGraph,
  { aim, fitted }: { readonly aim: string | undefined; readonly fitted: boolean },
): Camera {
  const room = useRoom(stage)
  const [held, setHeld] = useState<Moved>({ aim, fitted, pan: NO_PAN })
  const moved = held.aim === aim && held.fitted === fitted ? held : { aim, fitted, pan: NO_PAN }
  const node = nodeOfPath(graph.nodes, moved.focus ?? aim)
  const { moves, dragging } = useStageMoves({
    panBy: (by) => {
      const wanted = { x: moved.pan.x + by.x, y: moved.pan.y + by.y }
      if (!fitted) setHeld({ ...moved, pan: reinedPan(graph, room, { aim: node, pan: wanted }) })
    },
    focusOn: (focus) => {
      setHeld({ aim, fitted, focus, pan: NO_PAN })
    },
  })
  const frame = fitted
    ? fittedFrame(graph, room)
    : followFrame(graph, room, { aim: node, pan: moved.pan })
  return { frame, offStage: !fitted && hasOffStage(graph, room, frame), dragging, moves }
}

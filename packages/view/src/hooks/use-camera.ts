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
  type Room,
} from '../diagram/stage/frame.js'
import type { Spotlit } from '../diagram/journey/spot.js'
import { rowsFrame, spotFrame } from '../diagram/journey/spot-frame.js'
import { isRows } from '../diagram/journey/rows.js'
import type { PlanGraph } from '../diagram/plan-graph.js'
import { useRoom } from './use-room.js'
import { useStageMoves, type StageMoves } from './use-stage-moves.js'

interface Aiming {
  readonly aim: string | undefined
  readonly fitted: boolean
  readonly spotlit?: Spotlit | undefined
  readonly across?: number
}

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

const storyFrame = (graph: PlanGraph, room: Room, aiming: Aiming & { spotlit: Spotlit }): Frame => {
  if (isRows(graph))
    return rowsFrame(graph, room, { rect: aiming.spotlit.rect, across: aiming.across })
  return aiming.spotlit.rect === undefined
    ? fittedFrame(graph, room)
    : spotFrame(aiming.spotlit.rect, room, aiming.across)
}

/** The frame: a story's spot; else fitted with the panel closed, or the aim centred and movable. */
export function useCamera(
  stage: RefObject<HTMLElement | null>,
  graph: PlanGraph,
  aiming: Aiming,
): Camera {
  const { aim, fitted, spotlit } = aiming
  const room = useRoom(stage)
  const [held, setHeld] = useState<Moved>({ aim, fitted, pan: NO_PAN })
  const moved = held.aim === aim && held.fitted === fitted ? held : { aim, fitted, pan: NO_PAN }
  const node = nodeOfPath(graph.nodes, moved.focus ?? aim)
  const { moves, dragging } = useStageMoves({
    panBy: (by) => {
      const wanted = { x: moved.pan.x + by.x, y: moved.pan.y + by.y }
      if (fitted || spotlit !== undefined) return
      setHeld({ ...moved, pan: reinedPan(graph, room, { aim: node, pan: wanted }) })
    },
    focusOn: (focus) => {
      setHeld({ aim, fitted, focus, pan: NO_PAN })
    },
  })
  if (spotlit !== undefined) {
    return {
      frame: storyFrame(graph, room, { ...aiming, spotlit }),
      offStage: false,
      dragging,
      moves,
    }
  }
  const frame = fitted
    ? fittedFrame(graph, room)
    : followFrame(graph, room, { aim: node, pan: moved.pan })
  return { frame, offStage: !fitted && hasOffStage(graph, room, frame), dragging, moves }
}

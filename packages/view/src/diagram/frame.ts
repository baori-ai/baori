import type { GraphNode, PlanGraph } from './plan-graph.js'

export interface Room {
  readonly width: number
  readonly height: number
}

export interface Pan {
  readonly x: number
  readonly y: number
}

export interface Frame extends Pan {
  readonly scale: number
}

type Drawing = Pick<PlanGraph, 'width' | 'height'>
type Aim = Pick<GraphNode, 'x' | 'y' | 'width' | 'height'>

export interface Aimed {
  readonly aim: Aim | undefined
  readonly pan?: Pan
}

const FITTED_MOST = 1.25
const READABLE = 1
const FOLLOW_MOST = 1.25
const FILL = 0.8

export const NO_PAN: Pan = { x: 0, y: 0 }

const unmeasured = ({ width, height }: Room): boolean => width === 0 || height === 0

const settled = (drawn: number, room: number, wanted: number): number =>
  drawn <= room ? (room - drawn) / 2 : Math.min(0, Math.max(room - drawn, wanted))

/** The whole drawing, centred: what the stage shows with the panel closed. */
export const fittedFrame = (drawing: Drawing, room: Room): Frame => {
  if (unmeasured(room)) return { scale: 1, ...NO_PAN }
  const scale = Math.min(FITTED_MOST, room.width / drawing.width, room.height / drawing.height)
  return {
    scale,
    x: settled(drawing.width * scale, room.width, 0),
    y: settled(drawing.height * scale, room.height, 0),
  }
}

/** Never below the readable size, and as tall as the stage allows, so the height is used. */
const followScale = (drawing: Drawing, room: Room): number =>
  Math.min(FOLLOW_MOST, Math.max(READABLE, (room.height * FILL) / drawing.height))

/** The aim centred at a readable size, moved by the pan, and never past the drawing's edges. */
export const followFrame = (drawing: Drawing, room: Room, { aim, pan = NO_PAN }: Aimed): Frame => {
  if (unmeasured(room)) return { scale: 1, ...NO_PAN }
  const scale = followScale(drawing, room)
  const middleX = aim === undefined ? 0 : (aim.x + aim.width / 2) * scale
  const middleY =
    aim === undefined ? (drawing.height * scale) / 2 : (aim.y + aim.height / 2) * scale
  return {
    scale,
    x: settled(drawing.width * scale, room.width, room.width / 2 - middleX + pan.x),
    y: settled(drawing.height * scale, room.height, room.height / 2 - middleY + pan.y),
  }
}

/** The pan that really took effect, so pushing against an edge does not store up distance. */
export const reinedPan = (drawing: Drawing, room: Room, aimed: Aimed): Pan => {
  const still = followFrame(drawing, room, { aim: aimed.aim })
  const moved = followFrame(drawing, room, aimed)
  return { x: moved.x - still.x, y: moved.y - still.y }
}

/** Whether any of the drawing sits off the stage in this frame. */
export const hasOffStage = (drawing: Drawing, room: Room, { scale }: Frame): boolean =>
  drawing.width * scale > room.width || drawing.height * scale > room.height

/** The node a path draws on: its own, or the collapsed frame it sits inside. */
export const nodeOfPath = (
  nodes: readonly GraphNode[],
  path: string | undefined,
): GraphNode | undefined => {
  if (path === undefined) return undefined
  const found = nodes.find(({ id }) => id === path)
  if (found !== undefined) return found
  const parent = path.lastIndexOf('.')
  return parent === -1 ? undefined : nodeOfPath(nodes, path.slice(0, parent))
}

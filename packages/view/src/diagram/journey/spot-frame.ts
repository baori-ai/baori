import { NO_PAN, settled, type Frame, type Room } from '../stage/frame.js'
import type { Rect } from './spot.js'

const BASE_WIDTH = 1280
const LARGEST = 2.6
const PER_WIDTH = 1.5
const SIDE_ROOM = 300
const TOP_ROOM = 100
const WIDTH_USED = 0.94
const HEIGHT_USED = 0.86

/** How large a step may grow: 1.5 times per 1280 px of stage width, never under 1. */
export const spotCap = (width: number): number =>
  Math.max(1, Math.min(LARGEST, (PER_WIDTH * width) / BASE_WIDTH))

/** The spot on the stage, centred or a share across it, as large as it fits, up to the cap. */
export const spotFrame = (rect: Rect, room: Room, across = 0.5): Frame => {
  if (room.width === 0 || room.height === 0) return { scale: 1, ...NO_PAN }
  const scale = Math.min(
    spotCap(room.width),
    (WIDTH_USED * room.width) / (rect.width + SIDE_ROOM),
    (HEIGHT_USED * room.height) / (rect.height + TOP_ROOM),
  )
  return {
    scale,
    x: room.width * across - (rect.x + rect.width / 2) * scale,
    y: room.height / 2 - (rect.y + rect.height / 2) * scale,
  }
}

/** The least a story in rows is drawn at while it follows a step, so a card's title reads at body size. */
export const ROW_LEAST = 0.9

/** The least the whole plan is drawn at, as small as the mock draws it and no smaller; the camera pans past the rest. */
export const WHOLE_LEAST = 0.6

const ROW_MOST = 1.25

const clamp = (value: number, least: number, most: number): number =>
  Math.min(most, Math.max(least, value))

/**
 * The story camera on a drawing in rows. Following a step it keeps one readable scale, the rows filling the stage's
 * width when they can, and centres the step, as the mock's camera does, sideways too when a row is wider. The whole plan
 * shows at the fit, never under the mock's smallest, from its top when it is taller than the stage.
 */
export const rowsFrame = (
  drawing: Room,
  room: Room,
  { rect, across = 0.5 }: { readonly rect: Rect | undefined; readonly across?: number | undefined },
): Frame => {
  if (room.width === 0 || room.height === 0) return { scale: 1, ...NO_PAN }
  const wide = (WIDTH_USED * room.width) / drawing.width
  if (rect === undefined) {
    const scale = clamp(
      Math.min(wide, (HEIGHT_USED * room.height) / drawing.height),
      WHOLE_LEAST,
      ROW_MOST,
    )
    return {
      scale,
      x: settled(drawing.width * scale, room.width, 0),
      y: settled(drawing.height * scale, room.height, 0),
    }
  }
  const scale = clamp(wide, ROW_LEAST, ROW_MOST)
  return {
    scale,
    x: room.width * across - (rect.x + rect.width / 2) * scale,
    y: room.height / 2 - (rect.y + rect.height / 2) * scale,
  }
}

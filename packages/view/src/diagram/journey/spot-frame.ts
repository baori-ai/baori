import { NO_PAN, type Frame, type Room } from '../stage/frame.js'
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

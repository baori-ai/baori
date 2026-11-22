import { caller, type Transport } from '../api.js'
import { KeyHold, keyHold } from '../key-hold.js'

type Group = 'market' | 'offer' | 'customers' | 'work' | 'money' | 'people' | 'numbers' | 'rules'

interface StateCount {
  readonly state: string
  readonly count: number
}

export interface GroupCount {
  readonly group: Group
  readonly count: number
}

export interface KindCount {
  readonly kind: string
  readonly group: Group | ''
  readonly count: number
  readonly states: readonly StateCount[]
}

interface StuckRow {
  readonly id: string
  readonly kind: string
  readonly group: Group
  readonly state: string
  readonly days: number
}

interface UnhandledRow {
  readonly kind: string
  readonly what: string
  readonly count: number
}

/** GET /api/brain/board: the picture in counts, its problems and the happenings queued for intake. */
export interface Board {
  readonly empty: boolean
  readonly groups: readonly GroupCount[]
  readonly kinds: readonly KindCount[]
  readonly stuck: readonly StuckRow[]
  readonly stuckAll: number
  readonly unhandled: readonly UnhandledRow[]
  readonly joinFlags: number
  readonly queued: number
}

interface Health {
  readonly code: string
  readonly count: number
}

/** GET /api/brain/status: installed, version, health codes and counts only. */
interface Status {
  readonly installed: boolean
  readonly version: string
  readonly health: readonly Health[]
}

/** The See board's API: reads only, so nothing here can change the picture. */
export interface BoardApi {
  readonly board: () => Promise<Board>
  readonly status: () => Promise<Status>
}

/** The answer of a guard that is not the Brain's board. */
export const NOT_A_BOARD = 'The guard did not give the Brain board.'

const isBoard = (value: Partial<Board>): value is Board =>
  Array.isArray(value.groups) && Array.isArray(value.stuck) && Array.isArray(value.unhandled)

export function createBoardApi(transport: Transport, hold: KeyHold = new KeyHold()): BoardApi {
  const call = caller(transport, hold)
  return {
    board: async () => {
      const answer = await call<Partial<Board>>('/api/brain/board')
      if (!isBoard(answer)) throw new Error(NOT_A_BOARD)
      return answer
    },
    status: () => call<Status>('/api/brain/status'),
  }
}

export const guardBoardApi = (): BoardApi =>
  createBoardApi((url, init) => fetch(url, init), keyHold())

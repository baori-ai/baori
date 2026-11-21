import type { Controls, ControlState } from '@baori/contract'

import type { Move } from '../state/controls/controls.js'
import { confirmInBrowser } from '../components/stepup/step-up-confirm.js'
import { caller, type Transport } from './api.js'
import { KeyHold, keyHold } from './key-hold.js'
import { stepUpTransport } from './stepup/step-up.js'

/** A guard whose answer is not a controls answer, so the state stays unknown. */
export const NOT_CONTROLS = 'The guard did not give the control state.'

/** What a control carries: the reason, the revision the person read, and the held runs a release or cancel names. */
export interface ControlBody {
  readonly reason?: string
  readonly revision?: number
  readonly runs?: readonly string[]
}

/** What the held runs' screen does to them. */
export type HeldMove = 'release' | 'cancel'

/** The controls API of the guard the view is served by, the same one the guard controls command calls. */
export interface ControlsApi {
  readonly read: () => Promise<Controls>
  readonly apply: (move: Move, body: ControlBody) => Promise<ControlState>
  readonly held: (move: HeldMove, body: ControlBody) => Promise<ControlState>
}

export function createControlsApi(
  transport: Transport,
  hold: KeyHold = new KeyHold(),
): ControlsApi {
  const call = caller(transport, hold)
  const post = async (path: string, body: ControlBody): Promise<ControlState> =>
    (
      await call<{ state: ControlState }>(`/api/controls/${path}`, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      })
    ).state
  return {
    read: async () => {
      const answer = await call<Partial<Controls>>('/api/controls')
      if (typeof answer.state?.action !== 'string' || answer.table === undefined)
        throw new Error(NOT_CONTROLS)
      return answer as Controls
    },
    apply: (move, body) => post(move, body),
    held: (move, body) => post(`held/${move}`, body),
  }
}

export const guardControls = (): ControlsApi =>
  createControlsApi(
    stepUpTransport((url, init) => fetch(url, init), confirmInBrowser),
    keyHold(),
  )

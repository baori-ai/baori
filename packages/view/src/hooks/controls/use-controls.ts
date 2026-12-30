import { useCallback, useEffect, useState } from 'react'
import type { Controls } from '@baori/contract'

import type { ControlBody, ControlsApi, HeldMove } from '../../data/controls-api.js'
import { stopHold } from '../../data/hold/stop-hold.js'
import { readsOnlyControls } from '../../state/controls/capacity.js'
import { asksConfirm, type Move } from '../../state/controls/controls.js'

/** How often the view reads the control state again, so a control applied elsewhere shows. */
const READ_EVERY_MS = 5_000

export interface ControlsModel {
  /** The controls answer; undefined while unknown, as when the guard did not answer. */
  readonly read: Controls | undefined
  /** The last answer there was, kept while the state is unknown. */
  readonly last: Controls | undefined
  /** The move being applied, so every button is disabled until it ends. */
  readonly busy: Move | HeldMove | undefined
  /** The guard's sentence when it refused the last move. */
  readonly refusal: string | undefined
  /** The move waiting on its confirmation. */
  readonly confirming: Move | undefined
  readonly releasing: boolean
  readonly press: (move: Move) => void
  readonly confirm: (reason: string) => void
  readonly cancel: () => void
  readonly openRelease: (open: boolean) => void
  readonly held: (move: HeldMove, runs: readonly string[]) => void
  /** Drops an open confirmation or release screen unsent, as when the person leaves the page. */
  readonly drop: () => void
}

const sentenceOf = (error: unknown): string =>
  error instanceof Error ? error.message : 'The guard did not take the control.'

interface Refresh {
  readonly refresh: () => Promise<void>
}

/** Reads the control state now and every few seconds; a read that fails leaves it unknown, never none. */
const useRead = (api: ControlsApi): Pick<ControlsModel, 'read' | 'last'> & Refresh => {
  const [read, setRead] = useState<Controls | undefined>(undefined)
  const [last, setLast] = useState<Controls | undefined>(undefined)
  const refresh = useCallback(
    () =>
      api.read().then(
        (answer) => {
          stopHold.set(readsOnlyControls(answer))
          setRead(answer)
          setLast(answer)
        },
        () => {
          setRead(undefined)
        },
      ),
    [api],
  )
  useEffect(() => {
    const first = setTimeout(() => void refresh())
    const every = setInterval(() => void refresh(), READ_EVERY_MS)
    return () => {
      clearTimeout(first)
      clearInterval(every)
    }
  }, [refresh])
  return { read, last, refresh }
}

/** Applies one move at a time: every button waits while it goes, and a refusal keeps the guard's sentence. */
const useApplying = (refresh: () => Promise<void>) => {
  const [busy, setBusy] = useState<Move | HeldMove | undefined>(undefined)
  const [refusal, setRefusal] = useState<string | undefined>(undefined)
  const run = async (move: Move | HeldMove, act: () => Promise<unknown>): Promise<void> => {
    setBusy(move)
    setRefusal(undefined)
    await act().catch((error: unknown) => {
      setRefusal(sentenceOf(error))
    })
    await refresh()
    setBusy(undefined)
  }
  return { busy, refusal, run }
}

/** The Console's controls: reads the state, applies a move after its confirmation, and releases or cancels held runs. */
export function useControls(api: ControlsApi): ControlsModel {
  const { read, last, refresh } = useRead(api)
  const { busy, refusal, run } = useApplying(refresh)
  const [confirming, setConfirming] = useState<Move | undefined>(undefined)
  const [releasing, setReleasing] = useState(false)
  const drop = useCallback(() => {
    setConfirming(undefined)
    setReleasing(false)
  }, [])
  const apply = (move: Move, body: ControlBody): void => {
    const revision = read === undefined ? {} : { revision: read.state.revision }
    void run(move, () => api.apply(move, { ...body, ...revision }))
  }
  return {
    read,
    last,
    busy,
    refusal,
    confirming,
    releasing,
    press: (move) => {
      if (asksConfirm(move)) setConfirming(move)
      else apply(move, {})
    },
    confirm: (reason) => {
      setConfirming(undefined)
      if (confirming !== undefined) apply(confirming, reason === '' ? {} : { reason })
    },
    cancel: () => {
      setConfirming(undefined)
    },
    openRelease: setReleasing,
    held: (move, runs) => void run(move, () => api.held(move, { runs })),
    drop,
  }
}

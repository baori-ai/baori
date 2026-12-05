import { useState } from 'react'

import type { Plan } from '@baori/contract'

import { realClock } from '../../data/clock.js'
import { readStored } from '../../data/sse.js'
import { reduceAll } from '../../state/reduce-run.js'
import { stepSquares, type Square } from '../../state/search/step-squares.js'
import { urlOf } from '../story/telling-types.js'

/** The drawer's squares: loading, drawn from the run's events, or the read failed. */
export type Squares = 'loading' | 'live' | 'failed' | readonly Square[]

interface DrawerRun {
  readonly id: string
  readonly agent: string
  readonly status: string
}

export interface RunHistoryModel {
  readonly text: string
  readonly setText: (text: string) => void
  readonly open: DrawerRun | undefined
  readonly squares: Squares
  readonly openRun: (run: DrawerRun) => void
  readonly close: () => void
}

const LIVE = new Set(['running', 'waiting', 'parked'])

/**
 * Run history's own state, kept by the console so Back finds the drawer, the search box and the filters as they
 * were. A drawer reads its run's stored events once per visit; reopening the same run reads nothing again.
 */
export function useRunHistory(planOf: (agent: string) => Plan | undefined): RunHistoryModel {
  const [text, setText] = useState('')
  const [open, setOpen] = useState<DrawerRun | undefined>(undefined)
  const [read, setRead] = useState<ReadonlyMap<string, Squares>>(new Map())
  const keep = (id: string, squares: Squares): void => {
    setRead((was) => new Map([...was, [id, squares]]))
  }
  const openRun = (run: DrawerRun): void => {
    setOpen(run)
    if (LIVE.has(run.status) || read.has(run.id)) return
    keep(run.id, 'loading')
    void readStored({ url: urlOf(run.id), from: 0, clock: realClock }).then(
      (events) => {
        keep(run.id, stepSquares(planOf(run.agent)?.steps, reduceAll(events)))
      },
      () => {
        keep(run.id, 'failed')
      },
    )
  }
  const squares: Squares =
    open === undefined || LIVE.has(open.status) ? 'live' : (read.get(open.id) ?? 'loading')
  return {
    text,
    setText,
    open,
    squares,
    openRun,
    close: () => {
      setOpen(undefined)
    },
  }
}

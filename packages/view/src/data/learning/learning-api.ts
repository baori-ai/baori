import type { EntryAction, LearnedRow } from '../../state/learning/learned.js'
import { confirmInBrowser } from '../../components/stepup/step-up-confirm.js'
import { caller, type Transport } from '../api.js'
import { KeyHold, keyHold } from '../key-hold.js'
import { stepUpTransport } from '../stepup/step-up.js'

/** A guard whose answer is not a learned list, so nothing is drawn from it. */
export const NOT_LEARNED = 'The guard did not give the learned entries.'

/** One page of the learned list and where the next one starts, empty at the end. */
interface LearnedPage {
  readonly entries: readonly LearnedRow[]
  readonly cursor: string
}

/** The learned list's API: the pages, an entry's versions, and undo and switch off behind step-up. */
export interface LearningApi {
  readonly learned: (cursor: string, set?: string) => Promise<LearnedPage>
  readonly versions: (id: string) => Promise<readonly LearnedRow[]>
  readonly change: (id: string, action: EntryAction) => Promise<LearnedRow>
}

const isPage = (value: unknown): value is LearnedPage =>
  typeof value === 'object' &&
  value !== null &&
  Array.isArray((value as { entries?: unknown }).entries) &&
  typeof (value as { cursor?: unknown }).cursor === 'string'

export function createLearningApi(
  transport: Transport,
  hold: KeyHold = new KeyHold(),
): LearningApi {
  const call = caller(transport, hold)
  const entry = (id: string): string => `/api/learning/learned/${encodeURIComponent(id)}`
  return {
    learned: async (cursor, set) => {
      const query = new URLSearchParams({ cursor, ...(set === undefined ? {} : { set }) })
      const page = await call<unknown>(`/api/learning/learned?${query.toString()}`)
      if (!isPage(page)) throw new Error(NOT_LEARNED)
      return page
    },
    versions: async (id) =>
      (await call<{ versions: readonly LearnedRow[] }>(`${entry(id)}/versions`)).versions,
    change: async (id, action) =>
      (
        await call<{ entry: LearnedRow }>(`${entry(id)}/${action}`, {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: '{}',
        })
      ).entry,
  }
}

/** guardLearning is the learned list's API on the guard the console is served by, with step-up on every change. */
export const guardLearning = (): LearningApi =>
  createLearningApi(
    stepUpTransport((url, init) => fetch(url, init), confirmInBrowser),
    keyHold(),
  )

import { agentWords } from '../needs/need-words.js'
import type { RailRow } from '../run-rows.js'
import { statusWords } from '../search/run-history.js'
import { startedAt } from '../search/run-times.js'

const SHORT_ID = 6

/** The run id as a short quiet suffix: its last few characters, without the `run_` prefix. */
export const shortRunId = (id: string): string => `#${id.replace(/^run_/, '').slice(-SHORT_ID)}`

/** When a run started, as Run history shows it; a run listed before its row arrives says nothing. */
const whenWords = (created: string): string => (created === '' ? '' : startedAt(created))

/** These states say more than a waiting approval: a held run waits on the stop, not on a person. */
const BEATS_PENDING = new Set(['held', 'stopped', 'queued'])

/** What the run came to in Run history's plain words: it needs you, it is parked, or its status. */
const whatWords = (row: RailRow): string => {
  if (row.rank === 'pending' && !BEATS_PENDING.has(row.state)) return statusWords('waiting').word
  if (row.rank === 'parked') return statusWords('parked').word
  return statusWords(row.state).word
}

/** A run's choice in the title-bar picker, in plain words: whose run, what it came to, when, then its short id. */
export const runChoiceWords = (row: RailRow): string =>
  [agentWords(row.agent), whatWords(row), whenWords(row.created), shortRunId(row.id)]
    .filter((part) => part !== '')
    .join(' · ')

import type { ReactElement } from 'react'

import { actorWords } from '../../state/actor.js'
import {
  startedAt,
  statusWords,
  tookWords,
  whyStopped,
  type HistoryRow,
} from '../../state/search/run-history.js'
import { Icon } from '../player/Icon.js'

export interface RunFactsProps {
  readonly row: HistoryRow
}

/** What each run's row says: its status chip, what happened, agent, when in UTC, who started it and how long. */
export const RunFacts = ({ row }: RunFactsProps): ReactElement => (
  <>
    <span className="run-chip" data-tone={row.status}>
      <Icon name={statusWords(row.status).icon} className="nav-icon" />
      {statusWords(row.status).word}
    </span>
    <span className="run-what">
      <b>{whyStopped(row, undefined)}</b>
      <small className="mono">{row.id}</small>
    </span>
    <span className="run-agent">{row.agent}</span>
    <span className="run-when" data-run-started="yes">
      {startedAt(row.created)}
    </span>
    <span className="run-actor" data-run-actor="yes">
      {actorWords(row.actor)}
    </span>
    <span className="run-took">{tookWords(row.durationMs)}</span>
  </>
)

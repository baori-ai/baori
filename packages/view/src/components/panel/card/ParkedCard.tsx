import type { ReactElement } from 'react'

import type { ParkedRow } from '../../../state/run-rows.js'

export interface ParkedCardProps {
  readonly parked: ParkedRow
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly onSettle: (happened: boolean) => void
}

export const ParkedCard = ({
  parked,
  refused,
  settling,
  onSettle,
}: ParkedCardProps): ReactElement => (
  <section className="card" data-card="parked" aria-label="Settle a parked write">
    <h2 className="card-title">Parked: did this write happen?</h2>
    <p className="said">{parked.unknown}</p>
    <p className="card-condition">The guard never sends this write again, whichever you say.</p>
    <button
      type="button"
      className="settle"
      disabled={settling}
      onClick={() => {
        onSettle(true)
      }}
    >
      <strong>It happened</strong>
      The run goes on from the next step.
    </button>
    <button
      type="button"
      className="settle"
      disabled={settling}
      onClick={() => {
        onSettle(false)
      }}
    >
      <strong>It did not happen</strong>
      The run fails with no fallback, and nothing is sent again.
    </button>
    {refused === undefined ? null : (
      <p className="said" data-refused="yes">
        {refused}
      </p>
    )}
  </section>
)

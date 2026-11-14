import { useState, type ReactElement } from 'react'

import { settledOutput, type Typed } from '../../../../state/answer.js'
import type { ParkedRow } from '../../../../state/run-rows.js'
import { NeedFields } from './NeedFields.js'
import { SettleButton } from './SettleButton.js'

export interface ParkedCardProps {
  readonly parked: ParkedRow
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly onSettle: (happened: boolean, output?: Readonly<Record<string, unknown>>) => void
}

export const ParkedCard = ({
  parked,
  refused,
  settling,
  onSettle,
}: ParkedCardProps): ReactElement => {
  const [typed, setTyped] = useState<Typed>({})
  const needs = parked.needs ?? []
  return (
    <section className="card" data-card="parked" aria-label="Settle a parked write">
      <h2 className="card-title">Parked: did this write happen?</h2>
      <p className="said">{parked.unknown}</p>
      <p className="card-condition">The guard never sends this write again, whichever you say.</p>
      <NeedFields needs={needs} typed={typed} onType={setTyped} />
      <SettleButton
        settling={settling}
        word="It happened"
        effect="The run goes on from the next step."
        onPress={() => {
          onSettle(true, needs.length === 0 ? undefined : settledOutput(typed))
        }}
      />
      <SettleButton
        settling={settling}
        word="It did not happen"
        effect="The run fails with no fallback, and nothing is sent again."
        onPress={() => {
          onSettle(false)
        }}
      />
      {refused === undefined ? null : (
        <p className="said" data-refused="yes">
          {refused}
        </p>
      )}
    </section>
  )
}

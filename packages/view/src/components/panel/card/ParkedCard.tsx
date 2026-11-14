import { useState, type ReactElement } from 'react'

import { settledOutput, type Typed } from '../../../state/answer.js'
import type { ParkedRow } from '../../../state/run-rows.js'

export interface ParkedCardProps {
  readonly parked: ParkedRow
  readonly refused?: string | undefined
  readonly settling?: boolean | undefined
  readonly onSettle: (happened: boolean, output?: Readonly<Record<string, unknown>>) => void
}

interface NeedFieldProps {
  readonly field: string
  readonly value: string
  readonly onChange: (value: string) => void
}

const NeedField = ({ field, value, onChange }: NeedFieldProps): ReactElement => (
  <div className="field">
    <label htmlFor={`need-${field}`}>What the write gave as {field}</label>
    <input
      id={`need-${field}`}
      type="text"
      autoComplete="off"
      value={value}
      onChange={(event) => {
        onChange(event.target.value)
      }}
    />
  </div>
)

interface NeedFieldsProps {
  readonly needs: readonly string[]
  readonly typed: Typed
  readonly onType: (typed: Typed) => void
}

const NeedFields = ({ needs, typed, onType }: NeedFieldsProps): ReactElement | null =>
  needs.length === 0 ? null : (
    <>
      <p className="card-condition">If it happened, give what it answered: later steps read it.</p>
      {needs.map((field) => (
        <NeedField
          key={field}
          field={field}
          value={typed[field] ?? ''}
          onChange={(value) => {
            onType({ ...typed, [field]: value })
          }}
        />
      ))}
    </>
  )

interface SettleButtonProps {
  readonly settling?: boolean | undefined
  readonly word: string
  readonly effect: string
  readonly onPress: () => void
}

const SettleButton = ({ settling, word, effect, onPress }: SettleButtonProps): ReactElement => (
  <button type="button" className="settle" disabled={settling} onClick={onPress}>
    <strong>{word}</strong>
    {effect}
  </button>
)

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

import type { ReactElement } from 'react'

import type { Speed } from '../../state/story/story-clock.js'
import { SPEEDS } from '../player/PlayerSpeeds.js'
import { Choice } from '../shell/Choice.js'

export interface SpeedChoiceProps {
  readonly labelledBy: string
  readonly speed: Speed
  readonly onPick: (speed: Speed) => void
}

const speedOf = (value: string): Speed =>
  SPEEDS.find((each) => String(each.speed) === value)?.speed ?? 1

/** The Speed choice of Settings: the player bar's speeds, each its short word with its full name for a screen reader. */
export const SpeedChoice = ({ labelledBy, speed, onPick }: SpeedChoiceProps): ReactElement => {
  const options = SPEEDS.map(({ speed: each, word, name }) => ({
    value: String(each),
    label: (
      <>
        <span aria-hidden="true">{word}</span>
        <span className="sr-only">{name}</span>
      </>
    ),
  }))
  return (
    <Choice
      labelledBy={labelledBy}
      name="speed"
      className="pick"
      value={String(speed)}
      options={options}
      onPick={(value) => {
        onPick(speedOf(value))
      }}
    />
  )
}

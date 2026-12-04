import type { ReactElement } from 'react'

export interface RealTimeSwitchProps {
  readonly on: boolean
  readonly labelId: string
  readonly hintId: string
  readonly onChange: (on: boolean) => void
}

/** Real time as a switch: Space or a click turns it on or off, and a screen reader hears on or off. */
export const RealTimeSwitch = ({
  on,
  labelId,
  hintId,
  onChange,
}: RealTimeSwitchProps): ReactElement => (
  <button
    type="button"
    role="switch"
    className="toggle"
    aria-checked={on}
    aria-labelledby={labelId}
    aria-describedby={hintId}
    data-switch="real-time"
    onClick={() => {
      onChange(!on)
    }}
  />
)

import type { ReactElement } from 'react'

export interface SettingSwitchProps {
  readonly on: boolean
  /** The switch's name for the page and its tests, such as real-time or personality. */
  readonly name: string
  readonly labelId: string
  readonly hintId: string
  readonly onChange: (on: boolean) => void
}

/** A setting as a switch: Space or a click turns it on or off, and a screen reader hears on or off. */
export const SettingSwitch = ({
  on,
  name,
  labelId,
  hintId,
  onChange,
}: SettingSwitchProps): ReactElement => (
  <button
    type="button"
    role="switch"
    className="toggle"
    aria-checked={on}
    aria-labelledby={labelId}
    aria-describedby={hintId}
    data-switch={name}
    onClick={() => {
      onChange(!on)
    }}
  />
)

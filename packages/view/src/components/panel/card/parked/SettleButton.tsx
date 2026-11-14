import type { ReactElement } from 'react'

export interface SettleButtonProps {
  readonly settling?: boolean | undefined
  readonly word: string
  readonly effect: string
  readonly onPress: () => void
}

/** One answer to whether a parked write happened, with its effect in words. */
export const SettleButton = ({
  settling,
  word,
  effect,
  onPress,
}: SettleButtonProps): ReactElement => (
  <button type="button" className="settle" disabled={settling} onClick={onPress}>
    <strong>{word}</strong>
    {effect}
  </button>
)

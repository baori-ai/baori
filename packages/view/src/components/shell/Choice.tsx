import type { KeyboardEvent, ReactElement, ReactNode } from 'react'

import { choiceAfter } from './choice-keys.js'

interface ChoiceOption<T extends string> {
  readonly value: T
  readonly label: ReactNode
}

export interface ChoiceProps<T extends string> {
  /** The id of the visible label that names the group. */
  readonly labelledBy: string
  readonly options: readonly ChoiceOption<T>[]
  readonly value: T
  readonly onPick: (value: T) => void
  readonly className: string
  readonly name: string
}

/** Arrow keys, Home and End pick the next option and move focus onto it, as a radio group does. */
const mover =
  <T extends string>({ options, onPick }: ChoiceProps<T>, current: number) =>
  (event: KeyboardEvent<HTMLButtonElement>): void => {
    const next = choiceAfter(event.key, current, options.length)
    const option = next === undefined ? undefined : options[next]
    if (next === undefined || option === undefined) return
    event.preventDefault()
    onPick(option.value)
    const radios =
      event.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>('[role="radio"]')
    radios?.[next]?.focus()
  }

/**
 * One radio group: arrow keys move the choice and Tab leaves the group, the chosen option is announced as checked and
 * shows a check or a heavier weight besides its colour.
 */
export const Choice = <T extends string>(props: ChoiceProps<T>): ReactElement => {
  const { labelledBy, options, value, onPick, className, name } = props
  const current = Math.max(
    0,
    options.findIndex((option) => option.value === value),
  )
  const move = mover(props, current)
  return (
    <div className={className} role="radiogroup" aria-labelledby={labelledBy} data-choice={name}>
      {options.map((option, index) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          aria-checked={index === current}
          tabIndex={index === current ? 0 : -1}
          data-value={option.value}
          onClick={() => {
            onPick(option.value)
          }}
          onKeyDown={move}
        >
          {option.label}
        </button>
      ))}
    </div>
  )
}

import { useEffect, useRef, type ReactElement } from 'react'

import {
  LEARNED_WORDS,
  entryName,
  focusKey,
  type EntryAction,
  type LearnedRow,
} from '../../state/learning/learned.js'

export interface ChangeButtonProps {
  readonly row: LearnedRow
  readonly action: EntryAction
  readonly disabled: boolean
  readonly focus?: string | undefined
  readonly onChange: (id: string, action: EntryAction) => void
  /** The button's words, when the page names the change its own way. */
  readonly words?: string | undefined
}

/** One change a person makes to a learned entry; focus comes back to it after its step-up ends. */
export const ChangeButton = ({
  row,
  action,
  disabled,
  focus,
  onChange,
  words = LEARNED_WORDS[action],
}: ChangeButtonProps): ReactElement => {
  const button = useRef<HTMLButtonElement>(null)
  const key = focusKey(row.id, action)
  useEffect(() => {
    if (focus === key) button.current?.focus()
  }, [focus, key])
  return (
    <button
      type="button"
      className="decline"
      ref={button}
      disabled={disabled}
      aria-label={`${words}: ${entryName(row)}`}
      data-focus={key}
      onClick={() => {
        onChange(row.id, action)
      }}
    >
      {words}
    </button>
  )
}

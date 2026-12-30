import type { Controls } from '@baori/contract'

/** The guard could not lower its capacity; the flag alone holds the stop. */
export const NOT_LOWERED =
  'The capacity was not lowered. The stop holds all the same: every new run is refused.'

/** A release that could not put the capacity back leaves the stop in force, with the same button to press again. */
export const NOT_RESTORED =
  'The capacity could not be put back, so the stop stays in force. Press Undo emergency stop again.'

const SENTENCES = { lowered: [], notLowered: [NOT_LOWERED], restoreFailed: [NOT_RESTORED] } as const

/** What a person reads about the capacity while an emergency stop is in force; nothing when it went as asked. */
export const capacityLines = ({ capacity }: Controls): readonly string[] =>
  capacity === undefined ? [] : SENTENCES[capacity]

/** Whether the guard runs on the small capacity of an emergency stop, so the page reads only the controls. */
export const readsOnlyControls = (read: Controls | undefined): boolean =>
  read?.state.action === 'emergencyStop' && read.capacity !== undefined

/** The state read last before the guard stopped answering, never said as the state in force now. */
export const lastKnownLines = (last: Controls | undefined): readonly string[] => {
  if (last === undefined) return []
  const { action, at } = last.state
  if (action === 'none') return ['Last known: every agent was running normally.']
  const name = last.table.rows.find((row) => row.action === action)?.name ?? action
  return [`Last known: ${name}${at === undefined ? '' : `, applied at ${at}`}.`]
}

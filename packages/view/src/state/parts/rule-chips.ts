import type { Step } from '@baori/contract'

/** The icon beside a rule word; each is a name the view's icon set draws. */
type RuleIcon = 'clock' | 'user-check' | 'skip' | 'retry' | 'backup' | 'lock' | 'alert'

/** One rule a single step carries, as an icon and plain words. */
export interface RuleChip {
  readonly icon: RuleIcon
  readonly word: string
}

interface StepFields {
  readonly for?: string
  readonly until?: string
  readonly within?: string
  readonly event?: string
  readonly access?: string
  readonly idempotency?: { readonly supported?: boolean }
}

const waitChip = (step: Step & StepFields): readonly RuleChip[] => {
  if (step.kind === 'wait' && step.for !== undefined)
    return [{ icon: 'clock', word: `Waits ${step.for}` }]
  if (step.kind === 'wait' && step.until !== undefined)
    return [{ icon: 'clock', word: `Waits until ${step.until}` }]
  if (step.kind === 'waitFor')
    return [{ icon: 'clock', word: `Waits up to ${step.within} for ${step.event}` }]
  if (step.kind === 'approval' && step.within !== undefined)
    return [{ icon: 'user-check', word: `Answered within ${step.within}` }]
  return []
}

const conditionChip = (step: Step): readonly RuleChip[] => {
  const label = step.condition?.label
  if (label === undefined) return []
  return [{ icon: 'skip', word: step.kind === 'gate' ? `Stops ${label}` : `Only ${label}` }]
}

const guardedChip = (step: Step & StepFields): readonly RuleChip[] => {
  if (step.kind !== 'tool' || step.access !== 'write') return []
  if (step.idempotency?.supported === true) return [{ icon: 'lock', word: 'Sent at most once' }]
  return step.condition?.check === undefined
    ? []
    : [{ icon: 'lock', word: 'The guard checks its condition before it runs' }]
}

const tries = (step: Step): readonly RuleChip[] => {
  const count = step.retry?.tries
  return count === undefined ? [] : [{ icon: 'retry', word: `${String(count)} tries` }]
}

const marks = (step: Step): readonly RuleChip[] => [
  ...(step.optional === true
    ? [{ icon: 'skip' as const, word: 'Optional: goes on without it' }]
    : []),
  ...(step.orUse === undefined
    ? []
    : [{ icon: 'backup' as const, word: 'A backup step runs if it fails' }]),
  ...(step.untrusted === true
    ? [{ icon: 'alert' as const, word: 'Its text is never followed as an order' }]
    : []),
]

/** The rules one step carries, from the compiled step only, in a fixed order; a step with none gives none. */
export const ruleChips = (step: Step): readonly RuleChip[] => [
  ...conditionChip(step),
  ...waitChip(step),
  ...tries(step),
  ...guardedChip(step),
  ...marks(step),
]

const SHORT_UNITS: Readonly<Record<string, readonly [string, string]>> = {
  s: ['sec', 'sec'],
  m: ['min', 'min'],
  h: ['hour', 'hours'],
  d: ['day', 'days'],
  w: ['week', 'weeks'],
}

/** A plan's span in the stage's short words: 10m is 10 min, 2d is 2 days; one it cannot read stays as written. */
export const shortSpan = (span: string): string => {
  const found = /^(\d+)([smhdw])$/.exec(span)
  const unit = SHORT_UNITS[found?.[2] ?? '']
  if (found === null || unit === undefined) return span
  const count = Number(found[1])
  return `${String(count)} ${count === 1 ? unit[0] : unit[1]}`
}

const shortWait = (step: Step & StepFields): readonly RuleChip[] => {
  const span = step.kind === 'wait' ? step.for : step.within
  if (step.kind === 'wait' && step.until !== undefined)
    return [{ icon: 'clock', word: `until ${step.until}` }]
  if (span === undefined || !['wait', 'waitFor', 'approval'].includes(step.kind)) return []
  return [{ icon: step.kind === 'approval' ? 'user-check' : 'clock', word: shortSpan(span) }]
}

const shortGuarded = (step: Step & StepFields): readonly RuleChip[] =>
  guardedChip(step).length > 0 ? [{ icon: 'lock', word: 'guarded' }] : []

const shortMarks = (step: Step): readonly RuleChip[] => [
  ...(step.optional === true ? [{ icon: 'skip' as const, word: 'optional' }] : []),
  ...(step.orUse === undefined ? [] : [{ icon: 'backup' as const, word: 'backup' }]),
  ...(step.untrusted === true ? [{ icon: 'alert' as const, word: 'untrusted' }] : []),
]

/** The rules under a step on the stage, each an icon and one or two words: 10 min, 2 days, 2 tries, guarded. */
export const ruleWords = (step: Step): readonly RuleChip[] => [
  ...shortWait(step),
  ...tries(step),
  ...shortGuarded(step),
  ...shortMarks(step),
]

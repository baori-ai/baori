import { plainKind, plainStatus } from './plain-words.js'
import { stepIcon, type StepIconName } from './step-icons.js'
import type { NumberedStep, Part, PartName } from '../../state/parts/plan-parts.js'
import { ruleWords } from '../../state/parts/rule-chips.js'
import type { RunState } from '../../state/run-state.js'

/** What the right rail says about the step the story is on. */
export interface StepRailView {
  readonly number: number
  readonly total: number
  readonly part: PartName
  /** "Step N of M", the progress bar's name. */
  readonly label: string
  /** "Step N of M · Part", the rail's heading, announced once per step. */
  readonly heading: string
  readonly icon: StepIconName
  /** Two or three plain facts: what kind of step, how it went, and its first rule when it has one. */
  readonly facts: readonly string[]
}

/** The numbered step a beat's focus is on: the step itself, the small agent around it, or a box's first step. */
const stepOfFocus = (parts: readonly Part[], focus: string): NumberedStep | undefined => {
  const steps = parts.flatMap((part) => part.steps)
  return (
    steps.find(({ path }) => path === focus || focus.startsWith(`${path}.`)) ??
    steps.find(({ path }) => path.startsWith(`${focus}.`))
  )
}

const factsOf = (step: NumberedStep, run: RunState): readonly string[] => {
  const status = plainStatus(run.steps[step.path]?.status ?? 'idle')
  const [rule] = ruleWords(step.step)
  return [
    plainKind(step.step),
    status === '' ? 'Not reached yet' : status,
    rule?.word ?? '',
  ].filter((fact) => fact !== '')
}

/** The rail for a beat's focus, or nothing when the beat is on no single step (the title, the start, the end). */
export const stepRail = (
  parts: readonly Part[],
  focus: string,
  run: RunState,
): StepRailView | undefined => {
  const found = stepOfFocus(parts, focus)
  const part = parts.find((one) => one.steps.some(({ path }) => path === found?.path))
  if (found === undefined || part === undefined) return undefined
  const total = parts.reduce((sum, one) => sum + one.steps.length, 0)
  const label = `Step ${String(found.number)} of ${String(total)}`
  return {
    number: found.number,
    total,
    part: part.name,
    label,
    heading: `${label} · ${part.name}`,
    icon: stepIcon(found.step).icon,
    facts: factsOf(found, run),
  }
}

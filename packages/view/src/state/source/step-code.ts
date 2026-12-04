import type { Step } from '@baori/contract'

import { kindWord } from '../../diagram/words.js'

interface CodeFields {
  readonly tool?: string
  readonly access?: string
  readonly approvers?: readonly string[]
  readonly for?: string
  readonly until?: string
  readonly within?: string
  readonly model?: string
  readonly memory?: string
  readonly verb?: string
  readonly set?: string
  readonly agent?: string
  readonly event?: string
}

const toolPart = ({ tool, access }: CodeFields): readonly string[] =>
  tool === undefined ? [] : [access === undefined ? tool : `${tool} ${access}`]

const durationPart = (step: CodeFields): readonly string[] => {
  if (step.for !== undefined) return [`for ${step.for}`]
  if (step.until !== undefined) return [`until ${step.until}`]
  return step.within === undefined ? [] : [`within ${step.within}`]
}

const namedPart = (step: CodeFields): readonly string[] =>
  [
    step.model,
    step.memory === undefined ? undefined : `${step.memory} ${String(step.verb)}`,
    step.set,
    step.agent,
    step.event,
  ].filter((part) => part !== undefined)

/**
 * A step's one technical line, from the compiled step in the Technical switch's words: its kind and key, then its
 * tool and access, approvers, model, memory, knowledge set, sub-agent or event, and its duration.
 */
export const stepCode = (step: Step): string => {
  const fields = step as Step & CodeFields
  return [
    kindWord(step.kind),
    step.id,
    ...toolPart(fields),
    ...(fields.approvers === undefined ? [] : [fields.approvers.join(', ')]),
    ...namedPart(fields),
    ...durationPart(fields),
  ].join(' · ')
}

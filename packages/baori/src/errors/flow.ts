import { BuildError } from './BuildError.js'
import { place, type Where } from './where.js'

export function duplicateKey(where: Where, first: number): BuildError {
  return new BuildError(
    'duplicate-key',
    `${where.cls} has the key ${where.key} ${place(where)}, which line ${String(first)} already ` +
      `uses. Give one of them another key with .as('...').`,
  )
}

export function reservedKey(where: Where): BuildError {
  return new BuildError(
    'reserved-key',
    `${where.cls} has the key actor ${place(where)}, which every context keeps for who started the run. ` +
      `Give it another key with .as('...').`,
  )
}

export function duplicateId(where: Where, first: number): BuildError {
  return new BuildError(
    'duplicate-id',
    `${where.cls} is named ${where.key} with .as ${place(where)}, but line ${String(first)} ` +
      `already uses ${where.key}. Pick another name in .as('...').`,
  )
}

export function twoWaits(flow: string, lines: readonly number[]): BuildError {
  const [first = 0, second = 0] = lines
  return new BuildError(
    'two-waits',
    `Lines ${String(first)} and ${String(second)} of the ${flow} flow both wait without a name, ` +
      `so both would get the id wait. Name each wait with .as('...') on its line.`,
  )
}

export function approvalWithoutWrite(where: Where): BuildError {
  return new BuildError(
    'approval-without-write',
    `${where.cls} ${place(where)} has no write after it to bind. Move it above the write it ` +
      `approves, or remove it.`,
  )
}

export function approvalAfterWrite(where: Where, approval: string): BuildError {
  return new BuildError(
    'approval-after-write',
    `${where.cls} ${place(where)} needs the approval ${approval}, but ${approval} does not come ` +
      `before it. Move the .approval(...) line for ${approval} above line ${String(where.line)}.`,
  )
}

export function subAgentFallback(where: Where, fallback: string, file: string): BuildError {
  return new BuildError(
    'sub-agent-fallback',
    `${where.cls} ${place(where)} in ${file} is a sub-agent with .orUse(${fallback}), which a sub-agent line ` +
      `cannot have: its plan would leave the fallback out. Remove the .orUse, or give the fallback ` +
      `to a step inside ${where.cls}.`,
  )
}

/** A within on a step line whose step is no slow tool, so nothing waits on it. */
export function withinNotSlow(where: Where): BuildError {
  return new BuildError(
    'within-not-slow',
    `${where.cls} ${place(where)} has .within...(), but only an approval or a slow tool waits, and ` +
      `${where.cls} is not a slow tool. Remove the within, or declare readonly slow = true on the tool.`,
  )
}

/** A modifier on a line it does not apply to. */
export interface Misplaced {
  readonly modifier: string
  readonly line: number
  readonly kind: string
  readonly allowed: readonly string[]
}

export function misplacedModifier(misplaced: Misplaced): BuildError {
  const { modifier, line, kind, allowed } = misplaced
  const found =
    kind === 'empty' ? 'the flow has no line before it' : `line ${String(line)} is a ${kind} line`
  return new BuildError(
    'misplaced-modifier',
    `.${modifier}() on line ${String(line)} applies to ${allowed.join(' or ')} lines, but ` +
      `${found}. Move .${modifier}() to a line it applies to.`,
  )
}

export function missingCondition(label: string): BuildError {
  return new BuildError(
    'missing-condition',
    `The condition labelled '${label}' has no function. Give it as a second argument: ` +
      `.when('${label}', (c) => ...).`,
  )
}

export function unreadableCondition(where: Where, verb: 'when' | 'stopUnless'): BuildError {
  return new BuildError(
    'unreadable-condition',
    `${where.cls} ${place(where)} has a condition too complicated to say in plain words. Write ` +
      `the words yourself: .${verb}('...', (c) => ...).`,
  )
}

export function unknownTarget(target: string): BuildError {
  return new BuildError(
    'unknown-target',
    `onFailed().alert('${target}') names a target Baori cannot read. Use '#channel' for Slack ` +
      `or an email address.`,
  )
}

const what = {
  throws: 'throws',
  clock: 'reads the clock',
  random: 'reads random numbers',
  environment: 'reads the environment',
  filesystem: 'reads the filesystem',
} as const

/** Why a mapping is not pure. */
export type Impurity = keyof typeof what

export function impureMapping(where: Where, impurity: Impurity): BuildError {
  return new BuildError(
    'impure-mapping',
    `${where.cls} has a mapping ${place(where)} that ${what[impurity]}. Mappings must be pure: ` +
      `read only c and return a value.`,
  )
}

export function denied(where: Where): BuildError {
  return new BuildError(
    'denied',
    `${where.cls} has a mapping ${place(where)} that reached outside the context (a file, a ` +
      `socket or a process), and Node's permission model refused it. Mappings must be pure: ` +
      `read only c and return a value.`,
  )
}

export function evaluatorStopped(subject: string, reason: string): BuildError {
  return new BuildError(
    'evaluator-stopped',
    `Baori could not evaluate the mappings of ${subject}: ${reason}. The evaluator loads the ` +
      "agent's file and what it imports in a sealed process: it may read only the project and its " +
      'packages, it has no environment and no node:sqlite, and it cannot write or open a socket. ' +
      'Remove or change what stopped it, and compile again.',
  )
}

export function invalidPlan(agent: string, problems: string): BuildError {
  return new BuildError(
    'invalid-plan',
    `The compiled plan of ${agent} is not valid: ${problems}. Fix the class property or the ` +
      `flow line the path points to.`,
  )
}

/** A step in a sub-agent's flow failed: the sentence names the parent line too. */
export function insideSubAgent(where: Where, inner: BuildError): BuildError {
  return new BuildError(inner.code, `In ${where.cls} ${place(where)}: ${inner.message}`)
}

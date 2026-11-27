import type { SeamError } from '../seams/ai-first.js'

/** The stable codes baori create refuses with. */
export type CreateCode =
  | 'create_draft_missing'
  | 'create_draft_invalid'
  | 'create_project_exists'
  | 'create_agents_exists'
  | 'create_conflict'

/** A create refusal: what happened, the stable code and the next step. Nothing was written. */
export class CreateRefusal extends Error implements SeamError {
  override readonly name = 'CreateRefusal'
  readonly code: CreateCode
  readonly next_step: string

  constructor(code: CreateCode, what: string, nextStep: string) {
    super(`${what} ${nextStep}`)
    this.code = code
    this.next_step = nextStep
  }
}

export const draftMissing = (file: string): CreateRefusal =>
  new CreateRefusal(
    'create_draft_missing',
    `There is no draft description at ${file}.`,
    'Describe your agent to the AI in your editor; it writes the draft file. Then run baori create --draft <file>.',
  )

export const draftInvalid = (file: string, problems: readonly string[]): CreateRefusal =>
  new CreateRefusal(
    'create_draft_invalid',
    `The draft description ${file} is not valid: ${problems.join('; ')}.`,
    'Fix those fields, or ask the AI to write the draft again, then run baori create again.',
  )

export const projectExists = (where: string): CreateRefusal =>
  new CreateRefusal(
    'create_project_exists',
    `${where} already holds a Baori project, so nothing was written.`,
    'Run baori create in an empty folder or a repository with no Baori app yet.',
  )

export const agentsExists = (where: string): CreateRefusal =>
  new CreateRefusal(
    'create_agents_exists',
    `${where} already has an agents/ folder, and baori create never writes into one, so nothing was written.`,
    'Move or rename that folder, or run baori create in another folder.',
  )

export const conflicts = (paths: readonly string[]): CreateRefusal =>
  new CreateRefusal(
    'create_conflict',
    `These files already exist and baori create never overwrites a file: ${paths.join(', ')}. Nothing was written.`,
    'Move them aside, then run baori create again.',
  )

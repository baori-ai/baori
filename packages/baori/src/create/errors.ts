import type { SeamError } from '../seams/ai-first.js'

/** The stable codes baori create refuses with. */
export type CreateCode =
  | 'create_draft_missing'
  | 'create_draft_invalid'
  | 'create_project_exists'
  | 'create_inside_project'
  | 'create_agents_exists'
  | 'create_conflict'
  | 'create_example_unknown'
  | 'create_folder_not_empty'
  | 'create_flags_both'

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

/** A folder inside a Baori project: the project is the folder that holds agents/, or the app itself in an older one. */
export const insideProject = (folder: string, project: string, app: string): CreateRefusal =>
  new CreateRefusal(
    'create_inside_project',
    `${folder} is inside the Baori project at ${project}, so nothing was written.`,
    `Work on that project in ${app}, or run baori create in a folder outside it.`,
  )

export const agentsExists = (where: string): CreateRefusal =>
  new CreateRefusal(
    'create_agents_exists',
    `${where} already has an agents/ folder, and baori create never writes into one, so nothing was written.`,
    'Move or rename that folder, or run baori create <parent> with the folder the app should go under, so the app lands in <parent>/agents.',
  )

export const conflicts = (paths: readonly string[]): CreateRefusal =>
  new CreateRefusal(
    'create_conflict',
    `These files already exist and baori create never overwrites a file: ${paths.join(', ')}. Nothing was written.`,
    'Move them aside, then run baori create again.',
  )

/** baori create with neither a draft nor an example, with the shipped examples and the command for one. */
export const nothingGiven = (shipped: readonly string[]): CreateRefusal =>
  new CreateRefusal(
    'create_draft_missing',
    'There is no draft description: --draft names no file.',
    `Describe your agent to the AI in your editor; it writes the draft file. Then run baori create --draft <file>. Or start from an example with baori create my-app --example support-triage. The examples are: ${shipped.join(', ')}.`,
  )

export const exampleUnknown = (name: string, shipped: readonly string[]): CreateRefusal =>
  new CreateRefusal(
    'create_example_unknown',
    `There is no example named ${name}.`,
    `The examples are: ${shipped.join(', ')}.`,
  )

/** A Baori example whose files this build does not hold: a build from the repository has them only once shipped. */
export const exampleNotShipped = (name: string): CreateRefusal =>
  new CreateRefusal(
    'create_example_unknown',
    `This build of Baori does not hold the files of ${name}.`,
    'Use a released baori, or run node packages/baori/scripts/ship-examples.mjs in your clone, then run baori create again.',
  )

export const folderNotEmpty = (folder: string): CreateRefusal =>
  new CreateRefusal(
    'create_folder_not_empty',
    `${folder} is not empty.`,
    'Pick a new folder; nothing was changed.',
  )

export const flagsBoth = (): CreateRefusal =>
  new CreateRefusal(
    'create_flags_both',
    'baori create takes --example <name> or --draft <file>,',
    'not both',
  )

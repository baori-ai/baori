import { BuildError } from '../BuildError.js'

/** The catalog entries of the make commands that write into a project. */
export const makeCodes = [
  'make-bad-name',
  'make-exists',
  'make-no-project',
  'make-outside-project',
  'make-stub-word',
] as const

const visible = (given: string): string => (given === '' ? 'An empty name' : `"${given}"`)

export function makeBadClassName(command: string, given: string): BuildError {
  return new BuildError(
    'make-bad-name',
    `${visible(given)} cannot be the name of the class. Name it in PascalCase for what it does, ` +
      'such as LookupOrder, and not after a Baori class, such as Tool. Nothing was written. Run ' +
      `baori ${command} <Name>.`,
  )
}

export function makeBadFolderName(command: string, given: string): BuildError {
  return new BuildError(
    'make-bad-name',
    `${visible(given)} cannot be the name. Use kebab-case, starting with a letter, of 2 to 50 ` +
      `characters, such as refund-replies. Nothing was written. Run baori ${command} <name>.`,
  )
}

export function makeExists(what: string, command: string): BuildError {
  return new BuildError(
    'make-exists',
    `${what} is already here, and baori ${command} never writes over one. Nothing was written. ` +
      'Pick another name, or remove it first.',
  )
}

export function makeNoProject(folder: string, command: string): BuildError {
  return new BuildError(
    'make-no-project',
    `${folder} holds no baori.config.ts, so it is no Baori project and nothing was written. Go to ` +
      `the folder of your app, which baori create names agents, and run baori ${command} there.`,
  )
}

export function makeOutsideProject(file: string): BuildError {
  return new BuildError(
    'make-outside-project',
    `${file} is in a folder that a symbolic link takes outside this project, so nothing was ` +
      'written. Replace the link with a real folder, then run the command again.',
  )
}

export function makeStubWord(stub: string, word: string, known: readonly string[]): BuildError {
  return new BuildError(
    'make-stub-word',
    `The template ${stub} holds {{${word}}}, which Baori cannot fill in, so nothing was written. ` +
      `It can hold ${known.map((one) => `{{${one}}}`).join(', ')}. Correct the template and try again.`,
  )
}

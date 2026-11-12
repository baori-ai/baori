import { BuildError } from '../BuildError.js'

const visible = (given: string): string => (given === '' ? 'An empty name' : `"${given}"`)

export function makeStoreBadName(command: string, given: string): BuildError {
  return new BuildError(
    'store-make-bad-name',
    `${visible(given)} cannot be the name of the class. Name it in PascalCase as a noun for what ` +
      'is kept, such as CustomerNotes or Policies, never ending in Memory or Knowledge; the name ' +
      `Conversation is reserved. Nothing was written. Run baori ${command} <Name>.`,
  )
}

export function makeStoreExists(file: string, command: string): BuildError {
  return new BuildError(
    'store-make-exists',
    `The file ${file} is already here, and baori ${command} never writes over one. Nothing was ` +
      'written. Pick another name, or remove the file first.',
  )
}

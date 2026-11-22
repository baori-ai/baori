import { BuildError } from '../errors/BuildError.js'

/** The catalog entries the usage homes raise. errors/codes.ts spreads them into the catalog. */
export const usageCodes = [
  'usage-unknown-connection',
  'usage-no-document-home',
  'usage-memory-home',
] as const

const raised = (code: (typeof usageCodes)[number], message: string): BuildError =>
  new BuildError(code, message)

const listed = (names: readonly string[]): string =>
  names.length === 0 ? 'none' : names.join(', ')

/** A knowledge set names a connection that config/connections.ts does not hold. */
export function unknownConnection(set: string, name: string, known: readonly string[]): BuildError {
  return raised(
    'usage-unknown-connection',
    `config/knowledge.ts homes the knowledge set ${set} on the connection ${name}, which config/connections.ts ` +
      `does not hold. The connections are: ${listed(known)}. Name one of them, or write home: 'run-database'.`,
  )
}

/** A knowledge set names a connection whose connector cannot store, list and update a document. */
export function noDocumentHome(named: {
  set: string
  name: string
  driver: string
  why: string
}): BuildError {
  const { set, name, driver, why } = named
  return raised(
    'usage-no-document-home',
    `config/knowledge.ts homes the knowledge set ${set} on the connection ${name}, but its driver ${driver} ${why}. ` +
      `A home must be able to store, list and update a document. Name a connection whose connector declares ` +
      `documentHome, such as s3 or google-drive, or write home: 'run-database'.`,
  )
}

/** Memory names a home other than the run database. */
export function memoryHome(home: string): BuildError {
  return raised(
    'usage-memory-home',
    `config/memory.ts homes memory on ${home}, but memory lives in the run database only. ` +
      `Write defineMemoryHomes({ home: 'run-database' }), or delete config/memory.ts.`,
  )
}

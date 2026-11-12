import { BuildError } from '../BuildError.js'
import { visible } from './names.js'

const CONFIG = 'config/connections.ts'

export function specMissing(connection: string, file: string): BuildError {
  return new BuildError(
    'connector-spec-missing',
    `Connection ${connection} names the API description ${visible(file)}, and the project has ` +
      `no such file. Check in the description and name it with spec: in ${CONFIG}, as a path ` +
      'from the project root like specs/desk.json.',
  )
}

export function specOutside(connection: string, file: string): BuildError {
  return new BuildError(
    'connector-spec-outside',
    `Connection ${connection} names the API description ${visible(file)}, which is outside the ` +
      'project. Nothing outside the project is read and nothing is fetched: copy the ' +
      `description into the project and name that file with spec: in ${CONFIG}.`,
  )
}

export function specUnreadable(
  connection: string,
  file: string,
  reason: string | { readonly why: string; readonly cause: unknown },
): BuildError {
  const { why, cause } = typeof reason === 'string' ? { why: reason, cause: undefined } : reason
  return new BuildError(
    'connector-spec-unreadable',
    `The API description ${file} of connection ${connection} cannot be read: ${why}. Write it ` +
      'as one JSON or YAML document, in a file that ends with .json, .yaml or .yml.',
    { cause },
  )
}

export function specVersion(connection: string, file: string, found: unknown): BuildError {
  const stated = typeof found === 'string' ? `states the version ${visible(found)}` : 'states none'
  return new BuildError(
    'connector-spec-version',
    `The API description ${file} of connection ${connection} ${stated} under openapi, and ` +
      'Baori reads OpenAPI 3.0 and 3.1 only. Convert the description to one of the two.',
  )
}

export function refRemote(connection: string, ref: string): BuildError {
  return new BuildError(
    'connector-ref-remote',
    `The API description of connection ${connection} holds the reference ${visible(ref)}, ` +
      'which points at a web address. Nothing is fetched at build: copy what it points at ' +
      'into the project and point the reference at that file.',
  )
}

export function refOutside(connection: string, ref: string): BuildError {
  return new BuildError(
    'connector-ref-outside',
    `The API description of connection ${connection} holds the reference ${visible(ref)}, ` +
      'which leaves the project. Nothing outside the project is read: copy what it points at ' +
      'into the project and point the reference at that file.',
  )
}

export function refMissing(connection: string, ref: string): BuildError {
  return new BuildError(
    'connector-ref-missing',
    `The API description of connection ${connection} holds the reference ${visible(ref)}, and ` +
      'nothing is there. Fix the reference, or add what it names.',
  )
}

export function refLoop(connection: string, ref: string): BuildError {
  return new BuildError(
    'connector-ref-loop',
    `The API description of connection ${connection} holds the reference ${visible(ref)}, ` +
      'which leads back to itself, so its schema never ends. Exclude the operation that uses ' +
      `it with exclude: in ${CONFIG}, or describe it without the loop.`,
  )
}

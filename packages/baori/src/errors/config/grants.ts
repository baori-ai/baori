import { BuildError } from '../BuildError.js'
import type { Declared } from '../declarations.js'

/** A tool's connection and the access it needs. */
export interface Needed {
  readonly tool: string
  readonly connection: string
  readonly access: string
}

export function connectionNotGranted(declared: Declared, needed: Needed): BuildError {
  const grant = `${needed.connection}:${needed.access}`
  return new BuildError(
    'connection-not-granted',
    `${declared.agent} uses the tool ${needed.tool}, which needs ${grant}, but ` +
      `${declared.manifest} does not grant it. Add ${grant} under connections:`,
  )
}

export function connectionUndeclared(file: string, connection: string): BuildError {
  return new BuildError(
    'connection-undeclared',
    `${file} declares the connection ${connection}, which config/connections.ts does not ` +
      `declare. Add ${connection} there, or name a declared connection.`,
  )
}

export function connectionCall(file: string, problem: string): BuildError {
  return new BuildError('connection-call', `${file} ${problem}.`)
}

export function connectionUnreachable(name: string, reason: string): BuildError {
  return new BuildError('connection-unreachable', `this.connection('${name}') ${reason}.`)
}

import { BuildError } from './BuildError.js'
import type { Declared, Widening } from './declarations.js'

const manifest = (agent: string): string => `agents/${agent}/agent.yaml`

/** A class names a service other than the connection that lists its tool. */
export function serviceMismatch(
  declared: Declared,
  clash: Pick<Widening, 'connection'> & { readonly service: string },
): BuildError {
  return new BuildError(
    'service-mismatch',
    `${declared.cls} names the service ${clash.service}, but its tool is listed under ` +
      `connections.${clash.connection} in baori.config.ts. Remove service from the class, or ` +
      `list the tool under connections.${clash.service}.`,
  )
}

export function noDataClass(declared: Declared, name: string): BuildError {
  return new BuildError(
    'no-data-class',
    `${declared.cls} and ${name} under notifications: in ${manifest(declared.agent)} share no ` +
      'data class, so the message could carry nothing. Give them at least one data class ' +
      'in common.',
  )
}

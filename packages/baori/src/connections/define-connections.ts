import type { EnvRead } from './env.js'

/** A setting of a connection: a plain value, an env() read, or a list or map of them. */
export type Setting =
  string | number | boolean | EnvRead | readonly Setting[] | { readonly [name: string]: Setting }

/** One connection: the driver it is an instance of, and its settings. */
export interface ConnectionSpec {
  readonly driver: string
  readonly [setting: string]: Setting
}

/** Connections by name. */
export type ConnectionSpecs = Readonly<Record<string, ConnectionSpec>>

const recorded: ConnectionSpecs[] = []

/** The defineConnections calls made since the last take, in order. */
export function takeConnections(): ConnectionSpecs[] {
  return recorded.splice(0)
}

/** Declares the project's connections in config/connections.ts, each a named instance of a driver. */
export function defineConnections<const T extends ConnectionSpecs>(connections: T): T {
  recorded.push(connections)
  return connections
}

/**
 * The connection names of the project, augmented by the .baori/config.d.ts the build writes, each
 * with the client this.connection() gives for it.
 */
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- augmented by config.d.ts
export interface ConnectionNames {}

/** The env keys config/ reads, augmented by .baori/config.d.ts. */
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- augmented by config.d.ts
export interface ConfigKeys {}

/** A connection name: any string until the build writes config.d.ts, then only the declared ones. */
export type ConnectionName = [keyof ConnectionNames] extends [never]
  ? string
  : Extract<keyof ConnectionNames, string>

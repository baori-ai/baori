import { BuildError } from '../BuildError.js'
import type { CatalogCode } from '../codes.js'
import { visible } from './names.js'

interface Told {
  readonly code: CatalogCode
  readonly lead: string
  readonly fix: string
}

const unreachable: Told = {
  code: 'connector-unreachable',
  lead: 'could not be reached, so its tool list was not checked',
  fix: 'Check the address in config/connections.ts and that the server is up, then run it again.',
}

const malformed: Told = {
  code: 'connector-answer-malformed',
  lead: 'gave an answer Baori cannot use',
  fix: 'Check that the address in config/connections.ts is an MCP server, then run it again.',
}

const told: Readonly<Record<string, Told>> = {
  unreachable,
  host: unreachable,
  malformed,
  'too-large': malformed,
  drift: {
    code: 'connector-drifted',
    lead: 'no longer takes this call as it is pinned',
    fix: 'Run baori build with the key set to see what changed.',
  },
  'no-key': {
    code: 'connector-key-unset',
    lead: 'was not asked, because its key is not set',
    fix: 'Set the key in .env, then run it again.',
  },
  refused: {
    code: 'connector-key-refused',
    lead: 'refused the key or token',
    fix: 'Set a key the server accepts in .env, then run it again.',
  },
  version: {
    code: 'connector-protocol-version',
    lead: 'speaks another MCP version',
    fix: 'Use a server that speaks the version of this guard.',
  },
  timeout: {
    code: 'connector-timeout',
    lead: 'gave no answer in time',
    fix: 'Run it again, or ask the owner of the server.',
  },
  redirect: {
    code: 'connector-redirect',
    lead: 'answered with a redirect, which Baori never follows',
    fix: "Write the server's final address in config/connections.ts.",
  },
}

/** The sentence of one failure the guard reported for a connection, by its kind. */
export function mcpFailed(connection: string, kind: string, said: string): BuildError {
  const { code, lead, fix } = told[kind] ?? malformed
  return new BuildError(
    code,
    `The server of connection ${connection} ${lead}. The guard said: ${said}. ${fix}`,
  )
}

export function mcpGuardFailed(connection: string, said: string): BuildError {
  return new BuildError(
    'connector-guard-failed',
    `The guard could not ask the server of connection ${connection}: ${said}. Run baori build ` +
      'again; if it stays, run baori doctor.',
  )
}

export function mcpNoKey(connection: string, keys: readonly string[], file: string): BuildError {
  const set = keys.length === 0 ? 'Run' : `Set ${keys.join(' and ')} in .env and run`
  return new BuildError(
    'connector-no-key',
    `Connection ${connection} has no pinned tool list yet, and no build with its key set has ` +
      `asked its server for one. ${set} baori build, then commit ${file}.`,
  )
}

export function pinChanged(connection: string, count: number): BuildError {
  return new BuildError(
    'connector-pin-changed',
    `The server of connection ${connection} lists its tools differently from the pinned list: ` +
      `${String(count)} ${count === 1 ? 'tool differs' : 'tools differ'}, shown above. Nothing ` +
      'was written and the build stopped. Read the change, and if it is right, run ' +
      `baori connections:accept ${connection}`,
  )
}

export function notMcp(connection: string, known: readonly string[]): BuildError {
  const list =
    known.length === 0
      ? 'This project has no connection with driver mcp.'
      : `The mcp connections are: ${known.join(', ')}.`
  return new BuildError(
    'connector-not-mcp',
    `${visible(connection)} is not a connection with driver mcp, and only those have a pinned ` +
      `tool list. ${list}`,
  )
}

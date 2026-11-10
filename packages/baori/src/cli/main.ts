import '../compile/evaluate/resolve-hook.js'

import { badCommand } from '../errors/cli.js'
import { buildCommand } from './build-command.js'
import { acceptCommand, acceptedOf } from './connections/accept-command.js'
import { buildGuard, type GuardBuild } from './guard-process.js'
import { devCommand } from './dev-command.js'
import { doctorCommand } from './doctor/doctor-command.js'
import { entriesListCommand } from './entries-list-command.js'
import { explainCommand } from './explain-command.js'
import { keyCreateCommand } from './key-create-command.js'
import { keyListCommand } from './key-list-command.js'
import { keyRevokeCommand } from './key-revoke-command.js'
import { createFlagsOf, keyNameOf, keyUsages } from './keys/key-flags.js'
import type { Io } from './io.js'
import {
  buildFlagsOf,
  devLiveOf,
  devPortOf,
  doctorFlagsOf,
  explainAgentOf,
  storyFlagsOf,
} from './parse-flags.js'
import { storyCommand } from './story/story-command.js'

/** The one boundary a test replaces: how the guard's binary is made. */
export interface CliSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
}

type Handler = (rest: readonly string[], io: Io, seams: CliSeams) => Promise<number> | number

const commands: ReadonlyMap<string, Handler> = new Map<string, Handler>([
  ['build', (rest, io, seams) => buildCommand(buildFlagsOf(rest), io, seams)],
  ['dev', (rest, io) => devCommand({ port: devPortOf(rest), live: devLiveOf(rest) }, io)],
  ['doctor', (rest, io) => doctorCommand(doctorFlagsOf(rest), io)],
  ['explain', (rest, io) => explainCommand(explainAgentOf(rest), io)],
  ['story', (rest, io) => storyCommand(storyFlagsOf(rest), io)],
  ['entries:list', (rest, io) => entriesListCommand({ json: rest.includes('--json') }, io)],
  ['connections:accept', (rest, io, seams) => acceptCommand(acceptedOf(rest), io, seams)],
  ['key:create', (rest, io) => keyCreateCommand(createFlagsOf(rest), io)],
  ['key:list', (rest, io) => keyListCommand({ json: rest.includes('--json') }, io)],
  ['key:revoke', (rest, io) => keyRevokeCommand(keyNameOf(rest[0], keyUsages.revoke), io)],
])

async function dispatch(args: readonly string[], io: Io, seams: CliSeams): Promise<number> {
  const [command, ...rest] = args
  const handler = commands.get(command ?? '')
  if (handler === undefined) throw badCommand(command)
  return handler(rest, io, seams)
}

/** Runs one command and gives its exit code. An error's own sentence reaches the person unwrapped. */
export async function main(
  args: readonly string[],
  io: Io,
  seams: CliSeams = { buildGuard },
): Promise<number> {
  try {
    return await dispatch(args, io, seams)
  } catch (error) {
    io.err(error instanceof Error ? error.message : String(error))
    return 1
  }
}

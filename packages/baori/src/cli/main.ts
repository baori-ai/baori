import '../compile/evaluate/resolve-hook.js'

import { badCommand } from '../errors/cli.js'
import { buildCommand } from './build-command.js'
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

async function dispatch(args: readonly string[], io: Io): Promise<number> {
  const [command, ...rest] = args
  if (command === 'build') return buildCommand(buildFlagsOf(rest), io)
  if (command === 'dev') return devCommand({ port: devPortOf(rest), live: devLiveOf(rest) }, io)
  if (command === 'doctor') return doctorCommand(doctorFlagsOf(rest), io)
  if (command === 'explain') return explainCommand(explainAgentOf(rest), io)
  if (command === 'story') return storyCommand(storyFlagsOf(rest), io)
  if (command === 'entries:list') return entriesListCommand({ json: rest.includes('--json') }, io)
  if (command === 'key:create') return keyCreateCommand(createFlagsOf(rest), io)
  if (command === 'key:list') return keyListCommand({ json: rest.includes('--json') }, io)
  if (command === 'key:revoke') return keyRevokeCommand(keyNameOf(rest[0], keyUsages.revoke), io)
  throw badCommand(command)
}

/** Runs one command and gives its exit code. An error's own sentence reaches the person unwrapped. */
export async function main(args: readonly string[], io: Io): Promise<number> {
  try {
    return await dispatch(args, io)
  } catch (error) {
    io.err(error instanceof Error ? error.message : String(error))
    return 1
  }
}

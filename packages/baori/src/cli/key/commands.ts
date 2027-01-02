/** The key commands: the keys a program uses, and the key of this device that approves a release. */
import { keyCreateCommand } from '../key-create-command.js'
import { keyListCommand } from '../key-list-command.js'
import { keyRevokeCommand } from '../key-revoke-command.js'
import { createFlagsOf, keyNameOf, keyUsages } from '../keys/key-flags.js'
import type { Handler } from '../main.js'
import { presenceCommand, presenceFlagsOf } from './presence-command.js'

const commands: readonly (readonly [string, Handler])[] = [
  ['key:create', (rest, io) => keyCreateCommand(createFlagsOf(rest), io)],
  ['key:list', (rest, io) => keyListCommand({ json: rest.includes('--json') }, io)],
  ['key:revoke', (rest, io) => keyRevokeCommand(keyNameOf(rest[0], keyUsages.revoke), io)],
  [
    'key:presence',
    (rest, io, seams) => presenceCommand(presenceFlagsOf(rest), io, seams.presenceHome),
  ],
]

/** The key commands by name, for the command table of main. */
export const keyCommands = (): readonly (readonly [string, Handler])[] => commands

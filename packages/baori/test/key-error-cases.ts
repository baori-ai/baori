import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { CatalogCode } from '../src/index.js'
import { keyCreateCommand } from '../src/cli/key-create-command.js'
import { keyListCommand } from '../src/cli/key-list-command.js'
import { keyRevokeCommand } from '../src/cli/key-revoke-command.js'
import { createFlagsOf } from '../src/cli/keys/key-flags.js'
import { keep } from './cli-support.js'

const registers = (body: () => unknown) => async (): Promise<void> => {
  await Promise.resolve()
  body()
}

const emptyRoot = (): string => mkdtempSync(join(tmpdir(), 'baori-keys-'))

const takenKey = async (): Promise<void> => {
  const root = emptyRoot()
  await Promise.resolve()
  keyCreateCommand({ name: 'a', permissions: ['operator'] }, keep(root))
  keyCreateCommand({ name: 'a', permissions: ['operator'] }, keep(root))
}

const brokenKeys = async (): Promise<void> => {
  const root = emptyRoot()
  mkdirSync(join(root, '.baori'))
  writeFileSync(join(root, '.baori', 'keys.json'), '{')
  await Promise.resolve()
  keyListCommand({ json: false }, keep(root))
}

/** The catalog cases of the key commands. */
export const keyCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  ['key-reserved', 'a key named DEV_KEY', registers(() => createFlagsOf(['DEV_KEY']))],
  ['key-taken', 'a taken key name', takenKey],
  ['key-bad-permission', 'a bare wildcard', registers(() => createFlagsOf(['a', '--can', '*']))],
  ['key-file-broken', 'a keys file that is not JSON', brokenKeys],
  [
    'key-bad-name',
    'a key name with a capital',
    registers(() => createFlagsOf(['Bad', '--can', 'operator'])),
  ],
  [
    'key-bad-expiry',
    'an expiry of 0d',
    registers(() => createFlagsOf(['a', '--can', 'operator', '--expires', '0d'])),
  ],
  [
    'key-unknown',
    'revoking a name with no key',
    registers(() => keyRevokeCommand('nobody', keep(emptyRoot()))),
  ],
]

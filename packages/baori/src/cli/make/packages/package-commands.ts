import type { Io } from '../../io.js'
import type { Scaffold } from '../connector-files.js'
import { channelFiles } from './channel-files.js'
import { packageWords } from './package-stubs.js'
import { stepPackageFiles } from './step-package.js'
import { packageAskedOf, withOwnStubs, writePackage } from './write-package.js'

/** baori make:channel: a connector package whose one tool sends a message, into connector-<name>/. */
export function makeChannelCommand(args: readonly string[], io: Io): number {
  const command = 'make:channel'
  const { name: driver, scope } = packageAskedOf(command, args)
  const scaffold: Scaffold =
    scope === undefined
      ? { driver, name: `@baori/connector-${driver}` }
      : { driver, name: `@${scope}/baori-connector-${driver}`, outside: true }
  const base = channelFiles(scaffold)
  const words = packageWords(scaffold)
  const files = withOwnStubs(io.cwd, { kind: 'channel', files: base, base, words })
  const folder = `connector-${driver}`
  writePackage(io, { command, folder, files })
  io.out('Its one tool, send-message, is a write: an agent grants it, and the guard sends it.')
  io.out(`Next: npm test --prefix ${folder}`)
  return 0
}

/** baori make:package: a private npm package with one step and its test, into package-<name>/. It publishes nothing. */
export function makePackageCommand(args: readonly string[], io: Io): number {
  const command = 'make:package'
  const { name: driver, scope } = packageAskedOf(command, args)
  const name = scope === undefined ? driver : `@${scope}/${driver}`
  const base = stepPackageFiles(name)
  const words = packageWords({ driver, name })
  const files = withOwnStubs(io.cwd, { kind: 'package', files: base, base, words })
  const folder = `package-${driver}`
  writePackage(io, { command, folder, files })
  io.out('The package is private and nothing was published.')
  io.out(`Next: npm install --prefix ${folder}, then npm test --prefix ${folder}`)
  return 0
}

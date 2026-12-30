import { connectorFiles, type Scaffold } from '../connector-files.js'
import { baoriVersion, rangesFor } from '../connector-workflow.js'
import type { StubWords } from '../project/stubs.js'
import { channelFiles } from './channel-files.js'
import { stepPackageFiles } from './step-package.js'

interface Manifest {
  readonly dependencies?: object
  readonly devDependencies?: object
  readonly peerDependencies?: object
}

/** What a package template is filled with; its versions of Baori are words too, so a kept template never goes stale. */
export const packageWords = (scaffold: Scaffold): StubWords => ({
  driver: scaffold.driver,
  DRIVER: scaffold.driver.toUpperCase().replaceAll('-', '_'),
  name: scaffold.name,
  ...rangesFor(scaffold),
  version: baoriVersion,
})

function withRangeWords(files: Record<string, string>): Record<string, string> {
  const manifest = JSON.parse(files['package.json'] ?? '{}') as Manifest
  const { peerDependencies: peers } = manifest
  const ranged = {
    ...manifest,
    ...(manifest.dependencies !== undefined && {
      dependencies: { '@baori/contract': '{{contract}}' },
      devDependencies: { baori: '{{baori}}' },
    }),
    ...(peers !== undefined && { peerDependencies: { ...peers, baori: '{{version}}' } }),
  }
  return { ...files, 'package.json': `${JSON.stringify(ranged, null, 2)}\n` }
}

const open: Scaffold = { driver: '{{driver}}', name: '{{name}}', outside: true }

/** The templates of the package commands, each file as its generator writes it for words instead of names. */
export function packageStubs(): Record<string, string> {
  const kinds = {
    connector: connectorFiles(open),
    channel: channelFiles(open),
    package: stepPackageFiles('{{name}}'),
  }
  return Object.fromEntries(
    Object.entries(kinds).flatMap(([kind, files]) =>
      Object.entries(withRangeWords(files)).map(([file, text]) => [`${kind}/${file}`, text]),
    ),
  )
}

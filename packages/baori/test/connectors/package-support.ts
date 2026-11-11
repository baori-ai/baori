import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const examples = join(import.meta.dirname, '../../../contract/examples/connectors')

/** The baori block of the contract's payments example, as an object a test may change. */
export function paymentsBlock(): Record<string, unknown> {
  return JSON.parse(readFileSync(join(examples, 'connector.json'), 'utf8')) as Record<
    string,
    unknown
  >
}

/** The baori block of the contract's chat example. */
export function chatBlock(): Record<string, unknown> {
  return JSON.parse(readFileSync(join(examples, 'connector-chat.json'), 'utf8')) as Record<
    string,
    unknown
  >
}

/** The files of a project that depends on the given packages, each with its package.json. */
export function installedFiles(
  packages: Readonly<Record<string, unknown>>,
): Record<string, string> {
  const names = Object.keys(packages)
  const own = { name: 'shop', dependencies: Object.fromEntries(names.map((name) => [name, '*'])) }
  const files: Record<string, string> = { 'package.json': JSON.stringify(own) }
  for (const [name, baori] of Object.entries(packages)) {
    const manifest = baori === undefined ? { name } : { name, baori }
    files[`node_modules/${name}/package.json`] = JSON.stringify(manifest)
    files[`node_modules/${name}/index.js`] = `throw new Error('${name} was run')\n`
  }
  return files
}

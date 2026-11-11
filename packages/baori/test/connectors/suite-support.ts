import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { connectorFindings, type Finding } from '../../src/connector/index.js'
import { within } from '../config-support.js'

/** The folder of the fixture connector packages. */
export const packagesFolder = join(import.meta.dirname, '../__fixtures__/connector-packages')

const sound = (file: string): string => readFileSync(join(packagesFolder, 'sound', file), 'utf8')

type Json = Record<string, unknown>

/** What a test changes of the sound package: its package.json, its block, its files. */
export interface Change {
  readonly manifest?: (manifest: Json) => Json | undefined
  readonly block?: (block: Json) => Json
  readonly spec?: (spec: Json) => Json
  readonly fake?: string | null
}

/** The findings of the suite on a copy of the sound package with one thing changed. */
export function findingsWith(change: Change): Promise<Finding[]> {
  const manifest = JSON.parse(sound('package.json')) as Json
  const block = change.block?.(manifest.baori as Json) ?? manifest.baori
  const changed = { ...manifest, baori: block }
  const written = change.manifest === undefined ? changed : change.manifest(changed)
  const spec = JSON.parse(sound('openapi.json')) as Json
  const files: Record<string, string> = {
    'openapi.json': JSON.stringify(change.spec?.(spec) ?? spec),
    ...(written !== undefined && { 'package.json': JSON.stringify(written) }),
    ...(change.fake !== null && { 'fake.js': change.fake ?? sound('fake.js') }),
  }
  return within(files, (root) => connectorFindings(root))
}

/** A block with one tool changed. */
export const withTool =
  (tool: string, change: Json) =>
  (block: Json): Json => {
    const tools = block.tools as Record<string, Json>
    return { ...block, tools: { ...tools, [tool]: { ...tools[tool], ...change } } }
  }

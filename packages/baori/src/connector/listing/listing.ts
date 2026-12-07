import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, sep } from 'node:path'

import {
  checkPinned,
  type ConnectorMetadata,
  type VerifiedEntry,
  type VerifiedSource,
} from '@baori/contract'

import { manifestAt } from '../../connectors/package/package-reader.js'
import { connectorFindings } from '../suite.js'
import type { Finding } from '../checks-shape.js'

const ALWAYS = ['package.json', 'README.md', 'LICENSE']

function filesUnder(folder: string, path: string): string[] {
  if (!existsSync(path)) return []
  if (!statSync(path).isDirectory()) return [relative(folder, path).split(sep).join('/')]
  return readdirSync(path)
    .filter((name) => name !== 'node_modules')
    .flatMap((name) => filesUnder(folder, join(path, name)))
}

/**
 * The content hash of a package: the sha256 over the package.json and every file it ships by its
 * files list, each by path and its own sha256, in path order. The same files always give the same
 * hash, whether read from a workspace folder or an unpacked tarball.
 */
export function contentHash(folder: string): string {
  const manifest = manifestAt(join(folder, 'package.json')) as { files?: unknown }
  const listed = Array.isArray(manifest.files) ? manifest.files.map(String) : []
  const paths = [...ALWAYS, ...listed].flatMap((path) => filesUnder(folder, join(folder, path)))
  const lines = [...new Set(paths)].sort().map((path) => {
    const own = createHash('sha256')
      .update(readFileSync(join(folder, path)))
      .digest('hex')
    return `${path}\0${own}\n`
  })
  return `sha256:${createHash('sha256').update(lines.join('')).digest('hex')}`
}

const sorted = (values: readonly string[] = []): string[] => [...new Set(values)].sort()

function mcpParts(folder: string, block: ConnectorMetadata): Partial<VerifiedEntry> {
  const { mcp } = block
  if (mcp === undefined) return {}
  const pin = checkPinned(JSON.parse(readFileSync(join(folder, mcp.pinned), 'utf8')))
  const tools = pin.ok ? pin.value.tools : []
  const read = new Set(mcp.read)
  return {
    tools: Object.fromEntries(
      tools.map(({ tool }) => [
        tool,
        { access: read.has(tool) ? 'read' : 'write', scopes: sorted(mcp.tools?.[tool]?.scopes) },
      ]),
    ),
    mcp: {
      protocol: pin.ok ? pin.value.protocol : '',
      tools: Object.fromEntries(tools.map(({ tool, hash }) => [tool, hash])),
    },
  }
}

/** The entry a package's files give, read as data only: nothing in the package is imported or run. */
export function entryOf(folder: string, source: VerifiedSource): VerifiedEntry {
  const manifest = manifestAt(join(folder, 'package.json')) as {
    name: string
    version: string
    baori: ConnectorMetadata
  }
  const { baori: block } = manifest
  const tools = Object.fromEntries(
    Object.entries(block.tools).map(([tool, { access, scopes }]) => [
      tool,
      { access, scopes: sorted(scopes) },
    ]),
  )
  return {
    name: manifest.name,
    version: manifest.version,
    source,
    content: contentHash(folder),
    suite: block.suite,
    result: 'pass',
    hosts: sorted(block.hosts),
    scopes: sorted(block.scopes),
    tools,
    ...(block.test_key_help === undefined ? {} : { test_key_help: block.test_key_help }),
    ...mcpParts(folder, block),
  }
}

/** What listing a package gives: its entry when the suite passed, or every failed check. */
export type Listed = { readonly entry: VerifiedEntry } | { readonly findings: readonly Finding[] }

/**
 * The listing entry of the package in a folder: the conformance suite's result and never an
 * opinion. Any finding means no entry. The findings come from the suite run here unless the
 * sandboxed run gives them.
 */
export async function listingEntry(
  folder: string,
  source: VerifiedSource,
  findings: Promise<Finding[]> = connectorFindings(folder),
): Promise<Listed> {
  const found = await findings
  return found.length > 0 ? { findings: found } : { entry: entryOf(folder, source) }
}

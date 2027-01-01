/**
 * Generates reader/*.json from the writer schemas of the new contracts, and reader/protocol/*.json from the
 * connector protocol schemas, so a connector or Egret built on an older minor version reads a newer document.
 * A writer schema is strict: closed objects and closed enums. A reader schema is its tolerant twin, made
 * mechanically so a newer writer never breaks an older reader: every closed object opens, every enum marked
 * x-open: true becomes a string that lists its x-known-values, a digest accepts its x-reader-pattern, and
 * required is kept. The output is committed and a test fails when it differs from a fresh run.
 *
 * With no argument it writes every reader into reader/. With --in <writer.json> --out <reader.json> it
 * makes one reader, which is how a test tries the rules on a schema of its own.
 */
import { mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join, resolve } from 'node:path'
import { format, resolveConfig } from 'prettier'

type Node = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const schemaDir = join(here, '..', 'schema')
const readerDir = join(here, '..', 'reader')

/** The schemas that have a reader, by file name. */
const sources: readonly string[] = [
  'common.json',
  'release.json',
  'trust-policy.json',
  'state.json',
  'case.json',
  'receipt.json',
  'source-upload.json',
  'approval-statement.json',
  'policy-upload.json',
  'case-test.json',
  'attack-library.json',
  'signer-helper.json',
  'project.json',
  'people-map.json',
  'erase-request.json',
  'people-document.json',
  'desired-upload.json',
  'trusted-root-upload.json',
  'people-upload.json',
  'rollback-request.json',
  'view-link.json',
  'pull-request.json',
  'run-log-read.json',
  'run-log.json',
  'environments.json',
  'licence.json',
  'erase-receipt.json',
  'draft.json',
  'code-settings.json',
  'config-version.json',
  'enrol-request.json',
  'config-upload.json',
  'location-request.json',
  'location-upload.json',
  'slice-policy.json',
  'gate-request.json',
  'gate-upload.json',
  'pinned-runs.json',
  'protocol/confirmation.json',
  'protocol/desired-state.json',
  'protocol/egret-statement.json',
  'protocol/identity-statement.json',
  'protocol/key-rotation.json',
  'protocol/observed-state.json',
  'protocol/permission-snapshot.json',
  'protocol/sync-call.json',
  'protocol/sync-reply.json',
  'protocol/trusted-root.json',
]

const writerHost = 'https://baori.ai/schema/'
const readerHost = 'https://baori.ai/schema/reader/'

/** Keys whose value is data, never a schema: nothing inside them is rewritten. */
const dataKeys = new Set(['const', 'enum', 'examples', 'default', 'example', 'required'])

/** Keys whose value maps a name to a schema: the names are not keywords. */
const schemaMaps = new Set(['properties', '$defs', 'patternProperties', 'dependentSchemas'])

function isNode(value: unknown): value is Node {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function rewriteHost(value: string): string {
  return value.startsWith(writerHost) && !value.startsWith(readerHost)
    ? readerHost + value.slice(writerHost.length)
    : value
}

/** One key of a schema and its value, as the reader writes them; undefined drops the key. */
function readerEntry(key: string, value: unknown): unknown {
  if (key === 'additionalProperties' && value === false) return undefined
  if (dataKeys.has(key)) return value
  if (schemaMaps.has(key) && isNode(value)) {
    return Object.fromEntries(Object.entries(value).map(([name, v]) => [name, readerOf(v)]))
  }
  if ((key === '$ref' || key === '$id') && typeof value === 'string') return rewriteHost(value)
  return readerOf(value)
}

/** The keys of a schema that exist only to describe a writer, and are gone from its reader. */
const writerOnly = new Set(['x-open', 'x-reader-pattern'])

function readerOf(node: unknown): unknown {
  if (Array.isArray(node)) return node.map((item) => readerOf(item))
  if (!isNode(node)) return node
  const out: Node = {}
  for (const [key, value] of Object.entries(node)) {
    const kept = writerOnly.has(key) ? undefined : readerEntry(key, value)
    if (kept !== undefined) out[key] = kept
  }
  if (typeof node['x-reader-pattern'] === 'string') out.pattern = node['x-reader-pattern']
  if (node['x-open'] === true && Array.isArray(node.enum)) {
    delete out.enum
    out.type = 'string'
    out['x-known-values'] = node.enum
  }
  return out
}

async function formatted(writer: unknown, target: string): Promise<string> {
  const text = JSON.stringify(readerOf(writer), null, 2) + '\n'
  return format(text, { ...(await resolveConfig(target)), filepath: target })
}

/** Writes a file whole, through a rename, so a reader running at the same time never sees it half written. */
function writeWhole(path: string, text: string): void {
  const next = `${path}.${String(process.pid)}.next`
  writeFileSync(next, text)
  renameSync(next, path)
}

function readJson(path: string): unknown {
  return JSON.parse(readFileSync(path, 'utf8'))
}

async function main(args: string[]): Promise<void> {
  const at = (flag: string): string | undefined => args[args.indexOf(flag) + 1]
  const [from, to] = [at('--in'), at('--out')]
  if (from !== undefined && to !== undefined) {
    writeWhole(resolve(to), await formatted(readJson(resolve(from)), resolve(to)))
    return
  }
  mkdirSync(readerDir, { recursive: true })
  for (const file of sources) {
    const target = join(readerDir, file)
    mkdirSync(dirname(target), { recursive: true })
    writeWhole(target, await formatted(readJson(join(schemaDir, file)), target))
  }
  console.log(`wrote ${String(sources.length)} reader schemas to ${readerDir}`)
}

await main(process.argv.slice(2))

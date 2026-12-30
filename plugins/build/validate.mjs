// What a built plugin has to hold before it is pushed anywhere: a manifest its host reads, every file that manifest
// names, one version and no program. Each check gives its problems as sentences that name the file.
import { Buffer } from 'node:buffer'
import { spawnSync } from 'node:child_process'
import { closeSync, existsSync, openSync, readFileSync, readSync } from 'node:fs'
import { join } from 'node:path'

import { CODEX_FILES, MANIFEST_SCHEMA, SERVERS_SCHEMA } from './codex-tree.mjs'
import { listFiles } from './common.mjs'

const ROOT_VARIABLE = /\$\{(?:CLAUDE_)?PLUGIN_ROOT\}\/([^"'\\\s]+)/gu
const PROGRAM_STARTS = ['7f454c46', 'feedface', 'feedfacf', 'cefaedfe', 'cffaedfe', 'cafebabe']
const WINDOWS_START = '4d5a'
const NAME = /^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$/u
const MANIFEST_FIELDS = new Set([
  ...['$schema', 'name', 'version', 'description', 'author', 'homepage'],
  ...['repository', 'license', 'keywords', 'extensions'],
])

function read(dir, file, problems) {
  try {
    const value = JSON.parse(readFileSync(join(dir, file), 'utf8'))
    if (typeof value === 'object' && value !== null && !Array.isArray(value)) return value
    problems.push(`${file}: it is not a JSON object`)
  } catch (error) {
    problems.push(`${file}: ${error.code === 'ENOENT' ? 'the file is missing' : 'it is not JSON'}`)
  }
  return undefined
}

const startOf = (file) => {
  const open = openSync(file, 'r')
  const bytes = Buffer.alloc(4)
  try {
    readSync(open, bytes, 0, 4, 0)
  } finally {
    closeSync(open)
  }
  return bytes.toString('hex')
}

/** The programs in a built copy. The guard and the deploy program come with the baori package, never with a plugin. */
export const programProblems = (dir) =>
  listFiles(dir)
    .filter((file) => {
      const start = startOf(join(dir, file))
      const named = /(?:^|\/)(?:guard|deploy)(?:\.exe)?$/u.test(file)
      return named || PROGRAM_STARTS.includes(start) || start.startsWith(WINDOWS_START)
    })
    .map((file) => `${file}: a plugin carries no program`)

/** The files a text names under the plugin's root that are not there. */
const missingIn = (dir, file, text) =>
  [...text.matchAll(ROOT_VARIABLE)]
    .filter(([, named]) => !existsSync(join(dir, named)))
    .map(([, named]) => `${file}: it names ${named}, which is not in the plugin`)

const versionProblems = (dir, file, found) => {
  const wanted = JSON.parse(readFileSync(join(dir, 'runtime/baori/package.json'), 'utf8')).version
  return found === wanted
    ? []
    : [`${file}: its version is ${String(found)}, and the baori in it is ${wanted}`]
}

const hookProblems = (dir) => {
  const problems = []
  if (read(dir, 'hooks/hooks.json', problems) === undefined) return problems
  const text = readFileSync(join(dir, 'hooks/hooks.json'), 'utf8')
  return missingIn(dir, 'hooks/hooks.json', text)
}

const formatProblems = (manifest) => [
  ...(manifest.$schema === MANIFEST_SCHEMA ? [] : ['$schema is not the known one']),
  ...(NAME.test(String(manifest.name)) ? [] : ['name is not a plugin name']),
  ...Object.keys(manifest)
    .filter((field) => !MANIFEST_FIELDS.has(field))
    .map((field) => `${field} is not a field of the format`),
]

function codexManifestProblems(dir) {
  const file = CODEX_FILES.manifest
  const problems = []
  const manifest = read(dir, file, problems)
  if (manifest === undefined) return problems
  problems.push(...formatProblems(manifest).map((one) => `${file}: ${one}`))
  const hooks = manifest.extensions?.['com.openai']?.hooks
  if (typeof hooks !== 'string' || !existsSync(join(dir, hooks)))
    problems.push(`${file}: its hooks file is not in the plugin`)
  return [...problems, ...versionProblems(dir, file, manifest.version)]
}

function codexServerProblems(dir) {
  const file = CODEX_FILES.servers
  const problems = []
  const servers = read(dir, file, problems)
  if (servers === undefined) return problems
  if (servers.$schema !== SERVERS_SCHEMA) problems.push(`${file}: $schema is not the known one`)
  const all = Object.values(servers.mcpServers ?? {})
  if (all.length === 0 || all.some((one) => one.type !== 'stdio' || !one.command))
    problems.push(`${file}: each server needs the type stdio and a command`)
  return [...problems, ...missingIn(dir, file, JSON.stringify(servers))]
}

function codexMarketplaceProblems(dir) {
  const file = CODEX_FILES.marketplace
  const problems = []
  const marketplace = read(dir, file, problems)
  if (marketplace === undefined) return problems
  const name = read(dir, CODEX_FILES.manifest, [])?.name
  const own = (marketplace.plugins ?? []).filter((one) => one?.name === name)
  if (own.length !== 1 || own[0].source !== './')
    problems.push(`${file}: it has no one entry for ${String(name)} with the source ./`)
  return problems
}

const codexProblems = (dir) => [
  ...codexManifestProblems(dir),
  ...codexServerProblems(dir),
  ...codexMarketplaceProblems(dir),
]

/** What Claude Code itself says of the copy. A claude that cannot start is a problem too, never a pass. */
function claudeSays(dir, claude) {
  const ran = spawnSync(claude, ['plugin', 'validate', dir], { encoding: 'utf8', timeout: 120_000 })
  if (ran.error !== undefined)
    return [`claude plugin validate did not run (${ran.error.code}): install Claude Code first`]
  return ran.status === 0 ? [] : [`claude plugin validate: ${`${ran.stdout}${ran.stderr}`.trim()}`]
}

function claudeProblems(dir, claude) {
  const file = '.claude-plugin/plugin.json'
  const problems = []
  const manifest = read(dir, file, problems)
  if (manifest === undefined) return problems
  const named = [manifest.hooks, manifest.skills, ...(manifest.agents ?? [])]
  for (const one of named)
    if (typeof one !== 'string' || !existsSync(join(dir, one)))
      problems.push(`${file}: it names ${String(one)}, which is not in the plugin`)
  const servers = read(dir, '.mcp.json', problems)
  if (servers !== undefined) problems.push(...missingIn(dir, '.mcp.json', JSON.stringify(servers)))
  return [...problems, ...versionProblems(dir, file, manifest.version), ...claudeSays(dir, claude)]
}

/** Every problem of the two built copies under a folder, each with its host. */
export function pluginProblems(outDir, claude = 'claude') {
  const hosts = { 'claude-code': (dir) => claudeProblems(dir, claude), codex: codexProblems }
  return Object.entries(hosts).flatMap(([host, problemsOf]) => {
    const dir = join(outDir, host)
    if (!existsSync(dir)) return [`${host}: the copy was not built`]
    return [...problemsOf(dir), ...hookProblems(dir), ...programProblems(dir)].map(
      (one) => `${host}/${one}`,
    )
  })
}

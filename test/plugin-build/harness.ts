// Shared by the plugin build suites: the stand-in paqad-ai package packed as npm packs it, its pin, a small
// packages folder and the typed build script. Nothing here reaches the registry.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

interface Pin {
  version: string
  integrity: string
  fingerprint: string
}
export interface BuildOptions {
  tarball?: string
  paqadDir?: string
  outDir: string
  pinFile?: string
  packagesDir?: string
  pluginDir?: string
  shapesFile?: string
  toolList?: string[]
  standIn?: boolean
}
interface BuildApi {
  buildPlugin(options: BuildOptions): Promise<{ version: string; hosts: string[] }>
  treeFingerprint(dir: string): string
  builtFiles(dir: string): string[]
  skillProblems(options: { pluginDir: string; toolNames: string[] }): Promise<string[]>
}
type Release = Record<'integrityOf', (tarball: string) => string>

export const repo = join(import.meta.dirname, '..', '..')
const standInDir = join(repo, 'test/__fixtures__/paqad-package')
const script = '../../scripts/plugin-build.mjs'
const releaseModule = '../../plugins/build/release.mjs'
export const build = (await import(script)) as BuildApi
const release = (await import(releaseModule)) as Release

/** A tarball of a copy of the stand-in package, changed by edit, packed with the system tar like npm pack. */
export function packStandIn(
  scratch: string,
  edit: (dir: string) => void = () => undefined,
): string {
  const parent = mkdtempSync(join(scratch, 'package-'))
  const dir = join(parent, 'package')
  cpSync(standInDir, dir, { recursive: true })
  edit(dir)
  const tarball = join(mkdtempSync(join(scratch, 'tgz-')), 'paqad-ai.tgz')
  execFileSync('tar', ['-czf', tarball, '-C', parent, 'package'], {
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })
  return tarball
}

/** The pin of a packed package: its version, the sha512 of the tarball and the fingerprint of its tree. */
export const pinOf = (
  tarball: string,
  packageDir = standInDir,
  version = '0.0.0-stand-in',
): Pin => ({
  version,
  integrity: release.integrityOf(tarball),
  fingerprint: build.treeFingerprint(packageDir),
})

/** A pin written to a file of its own, for buildPlugin's pinFile. */
export function pinFileOf(scratch: string, pin: Partial<Pin>): string {
  const file = join(mkdtempSync(join(scratch, 'pin-')), 'paqad-pin.json')
  writeFileSync(file, JSON.stringify(pin))
  return file
}

/** A small packages folder: the build copies bin, dist and package.json of baori and mcp. */
export function fakePackages(scratch: string): string {
  const dir = mkdtempSync(join(scratch, 'packages-'))
  for (const name of ['baori', 'mcp']) {
    for (const part of ['bin', 'dist']) {
      mkdirSync(join(dir, name, part), { recursive: true })
      writeFileSync(join(dir, name, part, 'x.js'), '')
    }
    writeFileSync(join(dir, name, 'package.json'), JSON.stringify({ name, version: '1.2.3' }))
    if (name === 'baori') {
      writeFileSync(join(dir, name, 'runtime-pin.json'), '{"pin":"stand-in"}\n')
      writeFileSync(join(dir, name, 'release-key.pub'), 'stand-in key\n')
    }
  }
  return dir
}

/** Starts the copied MCP server in an empty folder, sends each request on its own line and reads that many answers. */
function askServer(
  scratch: string,
  entry: string,
  requests: object[],
): Promise<Record<string, unknown>[]> {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [entry], {
      cwd: mkdtempSync(join(scratch, 'project-')),
      stdio: ['pipe', 'pipe', 'pipe'],
    })
    let text = '',
      errors = ''
    const timer = setTimeout(() => {
      child.kill()
      reject(new Error(`no answer from the copied server: ${errors}`))
    }, 20_000)
    child.stderr.on('data', (chunk: Buffer) => (errors += chunk.toString()))
    child.stdout.on('data', (chunk: Buffer) => {
      text += chunk.toString()
      const lines = text.split('\n').filter((line) => line.trim() !== '')
      if (lines.length < requests.length) return
      clearTimeout(timer)
      child.kill()
      resolve(lines.map((line) => JSON.parse(line) as Record<string, unknown>))
    })
    child.on('exit', (code) => {
      if (code !== null && code !== 0) {
        clearTimeout(timer)
        reject(new Error(`the copied server exited ${String(code)}: ${errors}`))
      }
    })
    child.stdin.write(requests.map((one) => JSON.stringify(one)).join('\n') + '\n')
  })
}

/** The examples npm pack puts in packages/baori at prepack, which the plugin copies; made here when no pack ran yet. */
async function shippedExamples(): Promise<void> {
  if (existsSync(join(repo, 'packages/baori/examples'))) return
  const ship = '../../packages/baori/scripts/ship-examples.mjs'
  const { shipExamples } = (await import(ship)) as { shipExamples: () => void }
  shipExamples()
}

/** Builds the plugin from the real packages and proves its copy of the MCP server starts and answers. */
export async function proveMcpStarts(scratch: string): Promise<void> {
  await shippedExamples()
  const tarball = packStandIn(scratch)
  const outDir = mkdtempSync(join(scratch, 'out-'))
  await build.buildPlugin({
    tarball,
    outDir,
    pinFile: pinFileOf(scratch, pinOf(tarball)),
    packagesDir: join(repo, 'packages'),
    standIn: true,
  })
  const dir = outDir
  const copy = join(dir, 'claude-code/runtime')
  for (const file of [
    'node_modules/@baori/contract/dist/mcp-standard/index.js',
    'node_modules/baori/dist/api.js',
    'mcp/src/docs/docs-key.pub',
  ])
    assert.ok(existsSync(join(copy, file)), file)
  const answers = await askServer(scratch, join(copy, 'mcp/bin/baori-mcp.js'), [
    { jsonrpc: '2.0', id: 1, method: 'initialize', params: {} },
    {
      jsonrpc: '2.0',
      id: 2,
      method: 'tools/call',
      params: { name: 'docs_search', arguments: { query: 'agent' } },
    },
  ])
  const [started, called] = answers
  assert.equal((started?.result as { serverInfo: { name: string } }).serverInfo.name, 'baori-mcp')
  assert.ok(called?.error === undefined && called?.result !== undefined, JSON.stringify(called))
}

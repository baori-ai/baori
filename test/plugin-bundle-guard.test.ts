/** The app guard in the built plugins (issue 195): which tools of each host it runs for. */
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fakePackages } from './plugin-build/harness.js'

type Json = Record<string, unknown>
interface Entry {
  readonly matcher?: string
  readonly hooks: readonly { readonly command: string }[]
}
interface HooksFile {
  readonly hooks: Readonly<Record<string, readonly Entry[]>>
}
interface AssembleApi {
  copyRuntime: (input: { out: string; packagesDir: string; packageDir: string }) => void
  writeHost: (input: Json) => void
}
interface HooksApi {
  claudeHooks: (input: { paqadHooks: unknown; source: Json }) => HooksFile
}
/** A build module, loaded by path: the .mjs build helpers carry no type declarations. */
const load = async (name: string): Promise<unknown> =>
  (await import(`../plugins/build/${name}.mjs`)) as unknown
const repo = join(import.meta.dirname, '..')
const standIn = join(repo, 'test/__fixtures__/paqad-package')
const assemble = (await load('assemble')) as AssembleApi
const hooksApi = (await load('hooks')) as HooksApi
const json = (path: string): unknown => JSON.parse(readFileSync(path, 'utf8'))
const source = json(join(repo, 'plugins/baori/plugin.json')) as Json
const pin = { version: '0.0.0-stand-in', integrity: 'sha512-stand', fingerprint: 'sha256:stand' }
const scratch = mkdtempSync(join(tmpdir(), 'bundle-guard-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

/** The hooks of one built host copy, each entry with its event. */
function builtHooks(host: string): (Entry & { readonly event: string })[] {
  const out = mkdtempSync(join(scratch, `${host}-`))
  assemble.copyRuntime({ out, packagesDir: fakePackages(scratch), packageDir: standIn })
  const version = '1.2.3'
  assemble.writeHost({ host, out, source, packageDir: standIn, version, pin, standIn: true })
  const { hooks } = json(join(out, 'hooks/hooks.json')) as HooksFile
  return Object.entries(hooks).flatMap(([event, list]) => list.map((one) => ({ event, ...one })))
}

const toolsOf = {
  'claude-code': [
    ...['Read', 'Edit', 'Write', 'NotebookEdit', 'Grep', 'Glob', 'Bash', 'Monitor', 'PowerShell'],
  ],
  codex: ['Bash', 'apply_patch'],
}

for (const [host, tools] of Object.entries(toolsOf))
  void test(`AC-90: the ${host} build runs the app guard for the file, search and shell tools of that host and no others`, () => {
    const own = builtHooks(host).filter((entry) =>
      entry.hooks.some((one) => one.command.includes('hook:app-guard')),
    )
    assert.equal(own.length, 1)
    assert.equal(own[0]?.event, 'PreToolUse')
    assert.ok(String(own[0].hooks[0]?.command).endsWith(`baori.js" hook:app-guard ${host}`))
    const matcher = new RegExp(own[0].matcher ?? '')
    for (const tool of tools) assert.match(tool, matcher)
    const others = ['Task', 'WebFetch', 'Skill', 'mcp__baori__case_save', 'BashOutput', 'TodoWrite']
    for (const tool of others) assert.doesNotMatch(tool, matcher)
  })

void test('AC-90: a hook that names tools for some hosts only is refused, never built to run for all', () => {
  const half = {
    ...source,
    hooks: [{ event: 'PreToolUse', matcher: { codex: '^Bash$' }, program: 'baori', args: ['x'] }],
  }
  const paqadHooks = json(join(standIn, 'runtime/claude-plugin/hooks.json'))
  assert.throws(
    () => hooksApi.claudeHooks({ paqadHooks, source: half }),
    /names no tools for claude-code/u,
  )
})

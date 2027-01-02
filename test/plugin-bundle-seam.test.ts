import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = join(import.meta.dirname, '..')
const pkg = join(root, 'test/__fixtures__/paqad-package')
interface Hook {
  readonly command: string
}
interface HookEntry {
  readonly matcher?: string
  readonly hooks: readonly Hook[]
}
interface Manifest {
  readonly name?: string
  readonly version?: string
  readonly displayName?: string
  readonly namespace?: string
  readonly agent_prefix?: string
  readonly marketplace?: unknown
  readonly session_start?: string
  readonly servers: readonly { readonly name: string }[]
  readonly hooks: readonly unknown[]
  readonly modules?: readonly string[]
}
interface HooksFile {
  readonly modules?: readonly string[]
  readonly hooks: Record<string, readonly HookEntry[]>
}
const manifestAt = (path: string): Manifest => JSON.parse(readFileSync(path, 'utf8')) as Manifest
const hooksAt = (path: string): HooksFile => JSON.parse(readFileSync(path, 'utf8')) as HooksFile

// @obligation AC-0
void test('AC-0 the stand-in Paqad package holds every file the build reads', () => {
  const files = [
    'package.json',
    'stand-in.txt',
    '.claude-plugin/plugin.json',
    'dist/cli/index.js',
    'dist/plugin/manifest-build.js',
    'runtime/claude-plugin/hooks.json',
    'runtime/claude-plugin/agents/paqad-planning.md',
    'runtime/claude-plugin/agents/paqad-checks.md',
    'runtime/claude-plugin/skills/dashboard/SKILL.md',
    'runtime/claude-plugin/skills/join/SKILL.md',
    'runtime/claude-plugin/skills/onboard/SKILL.md',
    'runtime/claude-plugin/bin/paqad-ai',
    'runtime/claude-plugin/mod/register.txt',
    'runtime/hooks/plugin-session-start.mjs',
    'runtime/hooks/stage-agent-start.mjs',
  ]
  for (const file of files) assert.ok(existsSync(join(pkg, file)), `${file} is missing`)
  const manifest = manifestAt(join(pkg, 'package.json'))
  assert.equal(manifest.name, 'paqad-ai')
  assert.equal(manifest.version, '0.0.0-stand-in')
  assert.equal(manifestAt(join(pkg, '.claude-plugin/plugin.json')).name, 'paqad')
})

// @obligation AC-0
void test('AC-0 the stand-in hooks file has the real shape', () => {
  const hooks = hooksAt(join(pkg, 'runtime/claude-plugin/hooks.json'))
  assert.deepEqual(hooks.modules, ['./mod/register.tsx'])
  const start = hooks.hooks.SessionStart?.[0]?.hooks[0]?.command ?? ''
  assert.match(start, /plugin-session-start\.mjs/)
  assert.equal(hooks.hooks.SubagentStart?.[0]?.matcher, '^(paqad:)?paqad-(planning|checks)$')
  assert.equal(hooks.hooks.SubagentStop?.[0]?.matcher, '^(paqad:)?paqad-')
})

// @obligation AC-0
void test('AC-0 the source manifest carries the bundle identity', () => {
  const plugin = manifestAt(join(root, 'plugins/baori/plugin.json'))
  assert.equal(plugin.displayName, 'Baori')
  assert.equal(plugin.namespace, 'baori')
  assert.equal(plugin.agent_prefix, 'baori-')
  assert.deepEqual(plugin.marketplace, { key: 'eliyce', repo: 'Eliyce/plugins' })
  assert.equal(plugin.session_start, 'hooks/bundle-version.mjs')
  assert.deepEqual(
    plugin.servers.map((s) => s.name),
    ['baori'],
  )
  assert.equal(plugin.hooks.length, 5)
  assert.deepEqual(plugin.hooks.at(-1), {
    event: 'SessionStart',
    program: 'baori',
    args: ['sandbox:check'],
  })
})

void test('AC-90: the source names the file, search and shell tools of each host for the app guard, and no others', () => {
  const plugin = manifestAt(join(root, 'plugins/baori/plugin.json'))
  const guard = (plugin.hooks as readonly { readonly args?: readonly string[] }[]).find(
    (hook) => hook.args?.[0] === 'hook:app-guard',
  )
  assert.deepEqual(guard, {
    event: 'PreToolUse',
    matcher: {
      'claude-code': '^(Bash|Edit|Glob|Grep|Monitor|NotebookEdit|PowerShell|Read|Write)$',
      codex: '^(Bash|apply_patch)$',
    },
    program: 'baori',
    args: ['hook:app-guard', '{host}'],
  })
})

// @obligation AC-95
void test('AC-95: the guide says to stop after create in an existing repository and to open a new session in agents/', () => {
  const guide = readFileSync(join(root, 'plugins/baori/skills/baori-guide/SKILL.md'), 'utf8')
  const step = guide.split('\n').find((line) => line.startsWith('3. ')) ?? ''
  for (const words of ['`baori create`', '`app_create`'])
    assert.ok(step.includes(words), `step 3 does not name ${words}`)
  assert.match(
    step,
    /In an existing repository[^:]*: stop, and ask the person to open a new session in `agents\/`/u,
  )
  assert.match(step, /Do not go on in this session/u)
  assert.match(step, /In a new project[^.]* at the top, and the work goes on there/u)
})

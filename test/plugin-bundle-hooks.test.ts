import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  cpSync,
  existsSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { homedir, tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fakePackages } from './plugin-build/harness.js'
import { REAL_STAGES, realHooks } from './plugin-build/real-hooks.js'

type Json = Record<string, unknown>
interface Hook {
  readonly type?: string
  readonly command: string
  readonly commandWindows?: string
}
interface Entry {
  readonly matcher?: string
  readonly hooks: readonly Hook[]
}
interface HooksFile {
  readonly hooks: Record<string, readonly Entry[]>
  readonly modules?: unknown
}
interface AssembleApi {
  copyRuntime: (input: { out: string; packagesDir: string; packageDir: string }) => void
  writeHost: (input: {
    host: string
    out: string
    source: Json
    packageDir: string
    version: string
    pin: Json
    standIn: boolean
  }) => void
}
interface StageModel {
  readonly stages: string
  readonly stageAgent: string
}
interface RebrandApi {
  STAGE_AGENTS: string[]
  stageAgentMatchers: (names: { namespace: string; prefix: string }, items: unknown[]) => StageModel
}
interface HooksApi {
  claudeHooks: (input: { paqadHooks: unknown; source: Json; agents?: string[] }) => HooksFile
}
interface CodexBuilderApi {
  paqadCodexHooks: (packageDir: string) => Json
}
/** A build module, loaded by path: the .mjs build helpers carry no type declarations. */
const load = async (name: string): Promise<unknown> =>
  (await import(`../plugins/build/${name}.mjs`)) as unknown
const repo = join(import.meta.dirname, '..')
const standIn = join(repo, 'test/__fixtures__/paqad-package')
const assemble = (await load('assemble')) as AssembleApi
const hooksApi = (await load('hooks')) as HooksApi
const codexBuilder = (await load('codex-builder')) as CodexBuilderApi
const names = (await load('rebrand')) as RebrandApi
const scratch = mkdtempSync(join(tmpdir(), 'bundle-hooks-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const json = (path: string): Json => JSON.parse(readFileSync(path, 'utf8')) as Json
const hooksAt = (path: string): HooksFile => JSON.parse(readFileSync(path, 'utf8')) as HooksFile
const source = json(join(repo, 'plugins/baori/plugin.json'))
const pin = { version: '0.0.0-stand-in', integrity: 'sha512-stand', fingerprint: 'sha256:stand' }

/** Builds one host copy of the plugin from a Paqad package folder. */
function build(host: string, packageDir = standIn): string {
  const out = mkdtempSync(join(scratch, `${host}-`))
  assemble.copyRuntime({ out, packagesDir: fakePackages(scratch), packageDir })
  assemble.writeHost({ host, out, source, packageDir, version: '1.2.3', pin, standIn: true })
  return out
}

/** A writable copy of the stand-in package, changed by the test. */
function packageCopy(change: (dir: string) => void): string {
  const dir = mkdtempSync(join(scratch, 'package-'))
  cpSync(standIn, dir, { recursive: true })
  change(dir)
  return dir
}

const entries = (hooks: HooksFile): (Entry & { event: string })[] =>
  Object.entries(hooks.hooks).flatMap(([event, list]) => list.map((entry) => ({ event, ...entry })))
const commands = (hooks: HooksFile): string[] =>
  entries(hooks).flatMap((entry) => entry.hooks.map((one) => one.command))
const agentNames = (out: string): string[] =>
  readdirSync(join(out, 'agents')).map((file) => file.replace(/\.md$/u, ''))

const realAgents = names.STAGE_AGENTS.map((one) => `paqad-${one}`)

// @obligation AC-5
for (const host of ['claude-code', 'codex']) {
  void test(`AC-5 every stage-agent matcher of the ${host} build says baori and covers every agent`, () => {
    const out = build(host)
    const hooks = hooksAt(join(out, 'hooks/hooks.json'))
    const claudeAgents = agentNames(build('claude-code'))
    const matchers = entries(hooks)
      .map((entry) => entry.matcher)
      .filter((one): one is string => one?.includes('baori') === true)
    assert.deepEqual(matchers.sort(), ['^(baori:)?baori-', '^(baori:)?baori-(planning|checks)$'])
    const stages = new RegExp(matchers[1] ?? '')
    for (const stage of ['planning', 'checks']) {
      assert.match(`baori:baori-${stage}`, stages)
      assert.match(`baori-${stage}`, stages)
      assert.doesNotMatch(`paqad-${stage}`, stages)
      assert.doesNotMatch(`paqad:paqad-${stage}`, stages)
      assert.ok(claudeAgents.includes(`baori-${stage}`), `baori-${stage}.md is not built`)
    }
    for (const agent of claudeAgents) assert.match(agent, new RegExp(matchers[0] ?? ''))
    assert.ok(!JSON.stringify(hooks).includes('paqad'))
  })
}

// @obligation AC-5
void test('AC-5 the real 1.135.0 matchers are rebuilt for baori by the stageAgentMatchers model', () => {
  const hooks = hooksApi.claudeHooks({ paqadHooks: realHooks, source, agents: realAgents })
  const matcher = hooks.hooks.SubagentStart?.[0]?.matcher
  assert.equal(
    matcher,
    '^(baori:)?baori-(planning|specification|development|review|checks|documentation-sync|onboarding-(docs|modules|rules|analyze|scripts))$',
  )
  const stop = hooks.hooks.SubagentStop ?? []
  assert.equal(stop[0]?.matcher, '^(baori:)?baori-')
  assert.equal(stop[1]?.matcher, '.*')
  const stages = new RegExp(matcher)
  assert.match('baori:baori-onboarding-rules', stages)
  assert.doesNotMatch('baori-expert', stages)
  assert.doesNotMatch('paqad-review', stages)
  const items = [
    'planning',
    'specification',
    'development',
    'review',
    'checks',
    'documentation-sync',
    { lead: 'onboarding-', names: ['docs', 'modules', 'rules', 'analyze', 'scripts'] },
  ]
  const paqad = names.stageAgentMatchers({ namespace: 'paqad', prefix: 'paqad-' }, items)
  assert.equal(paqad.stages, REAL_STAGES)
  assert.equal(paqad.stageAgent, '^(paqad:)?paqad-')
})

// @obligation AC-6
void test('AC-6 Paqad and Baori hooks register together and one SessionStart command chains the sync to Paqad', () => {
  const hooks = hooksAt(join(build('claude-code'), 'hooks/hooks.json'))
  const all = commands(hooks)
  assert.ok(all.some((one) => one.includes('/runtime/hooks/stage-agent-start.mjs')))
  assert.ok(all.some((one) => one.endsWith('baori.js" hook:scrub')))
  assert.ok(all.some((one) => one.endsWith('hooks/erase-sweep.mjs"')))
  assert.ok(all.some((one) => one.endsWith('baori.js" band')))
  const sync = all.filter((one) => one.includes('bundle-version.mjs'))
  assert.deepEqual(sync, ['node "${CLAUDE_PLUGIN_ROOT}/hooks/bundle-version.mjs"'])
  assert.ok(
    (hooks.hooks.SessionStart ?? [])
      .flatMap((entry) => entry.hooks)
      .some((one) => one.command === sync[0]),
  )
  assert.ok(
    !all.some((one) => one.includes('plugin-session-start.mjs')),
    'Paqad session start runs only through the sync',
  )
  assert.ok(!/[;&|]/u.test(sync[0] ?? ''), 'no short-circuit in the session start command')
  const paqadScripts = all
    .filter((one) => one.includes('/runtime/hooks/'))
    .map((one) => /([\w-]+\.mjs)/u.exec(one)?.[1])
  for (const own of all.filter((one) => !one.startsWith('node "')))
    assert.ok(
      !paqadScripts.some((script) => script !== undefined && own.includes(script)),
      `${own} repeats a Paqad hook`,
    )
})

// @obligation AC-6
void test('AC-6 the built session start runs the sync, then Paqad session start with the same stdin', () => {
  const out = build('claude-code')
  const project = mkdtempSync(join(scratch, 'project-'))
  const payload = JSON.stringify({ cwd: project, hook_event_name: 'SessionStart' })
  const run = spawnSync(process.execPath, [join(out, 'hooks/bundle-version.mjs')], {
    cwd: project,
    input: payload,
    encoding: 'utf8',
    env: { ...process.env, NODE_OPTIONS: '' },
  })
  assert.equal(run.status, 0, run.stderr)
  const started = json(join(project, '.paqad/session/stand-in-started'))
  assert.equal(started.stdin, payload)
})

// @obligation AC-6
void test('AC-6 a Baori hook that repeats a Paqad hook is refused', () => {
  const twin = {
    ...source,
    hooks: [
      ...(source.hooks as unknown[]),
      { event: 'Stop', script: 'hooks/stage-agent-start.mjs' },
    ],
  }
  const paqadHooks = hooksAt(join(standIn, 'runtime/claude-plugin/hooks.json'))
  assert.throws(
    () => hooksApi.claudeHooks({ paqadHooks, source: twin }),
    /repeats Paqad's hook stage-agent-start\.mjs/u,
  )
})

// @obligation AC-7
void test('AC-7 the Codex build runs hooks from ${PLUGIN_ROOT}/runtime/hooks, passes codex-cli to the session start and has no agents', () => {
  const out = build('codex')
  const all = commands(hooksAt(join(out, 'hooks/hooks.json')))
  const paqad = all.filter((one) => /runtime\/hooks|bundle-version/u.test(one))
  for (const one of paqad)
    assert.match(one, /^node "\$\{PLUGIN_ROOT\}\/(runtime\/hooks|hooks\/bundle-version\.mjs)/u)
  assert.ok(!all.some((one) => one.includes('CLAUDE_PLUGIN_ROOT')))
  assert.ok(all.includes('node "${PLUGIN_ROOT}/hooks/bundle-version.mjs" codex-cli'))
  assert.ok(!existsSync(join(out, 'agents')))
  const project = mkdtempSync(join(scratch, 'codex-project-'))
  const run = spawnSync(process.execPath, [join(out, 'hooks/bundle-version.mjs'), 'codex-cli'], {
    cwd: project,
    input: JSON.stringify({ cwd: project }),
    encoding: 'utf8',
    env: { ...process.env, NODE_OPTIONS: '' },
  })
  assert.equal(run.status, 0, run.stderr)
  assert.deepEqual(json(join(project, '.paqad/session/stand-in-started')).argv, ['codex-cli'])
})

// @obligation AC-7
void test("AC-7 the Codex hooks come from Paqad's own serializeOpenAIPluginHooksJson when the package has it", () => {
  const codex = {
    hooks: {
      PreToolUse: [
        {
          matcher: '^apply_patch$',
          hooks: [
            {
              type: 'command',
              command: 'node "${PLUGIN_ROOT}/runtime/hooks/stage-agent-start.mjs" codex-cli',
            },
          ],
        },
      ],
      SessionStart: [
        {
          hooks: [
            {
              type: 'command',
              command: 'node "${PLUGIN_ROOT}/runtime/hooks/plugin-session-start.mjs" codex-cli',
              commandWindows:
                'node "%PLUGIN_ROOT%/runtime/hooks/plugin-session-start.mjs" codex-cli',
            },
          ],
        },
      ],
      SubagentStop: [
        {
          matcher: '^(paqad:)?paqad-',
          hooks: [
            {
              type: 'command',
              command: 'node "${PLUGIN_ROOT}/runtime/hooks/stage-agent-start.mjs" codex-cli',
            },
          ],
        },
      ],
    },
  }
  const dir = packageCopy((path) => {
    writeFileSync(join(path, 'dist/plugin/codex-hooks.json'), JSON.stringify(codex))
    writeFileSync(
      join(path, 'dist/plugin/manifest-build.js'),
      "import { readFileSync } from 'node:fs'\n" +
        "export const serializeOpenAIPluginHooksJson = () => readFileSync(new URL('./codex-hooks.json', import.meta.url), 'utf8')\n",
    )
  })
  const hooks = hooksAt(join(build('codex', dir), 'hooks/hooks.json'))
  assert.equal(hooks.hooks.PreToolUse?.[0]?.matcher, '^apply_patch$')
  assert.deepEqual(hooks.hooks.SessionStart?.[0]?.hooks[0], {
    type: 'command',
    command: 'node "${PLUGIN_ROOT}/hooks/bundle-version.mjs" codex-cli',
    commandWindows: 'node "%PLUGIN_ROOT%/hooks/bundle-version.mjs" codex-cli',
  })
  assert.equal(hooks.hooks.SubagentStop?.[0]?.matcher, '^(baori:)?baori-')
})

// @obligation AC-7
void test("AC-7 Paqad's Codex hooks builder runs with PATH and an empty temp HOME only, no token", () => {
  const dir = packageCopy((path) => {
    writeFileSync(
      join(path, 'dist/plugin/manifest-build.js'),
      'export const serializeOpenAIPluginHooksJson = () => JSON.stringify({ env: Object.keys(process.env).sort(), home: process.env.HOME })\n',
    )
  })
  process.env.BAORI_TEST_TOKEN = 'secret'
  try {
    const seen = codexBuilder.paqadCodexHooks(dir) as { env: string[]; home: string }
    assert.deepEqual(
      seen.env.filter((name) => name !== '__CF_USER_TEXT_ENCODING'),
      ['HOME', 'PATH'],
    )
    assert.notEqual(seen.home, homedir())
    assert.equal(existsSync(seen.home), false, 'the temp HOME is removed after the run')
  } finally {
    delete process.env.BAORI_TEST_TOKEN
  }
})

// @obligation AC-106
void test('AC-106 a SessionStart hook runs baori sandbox:check, in the source and in the built copy', () => {
  const hooks = source.hooks as { event: string; program?: string; args?: string[] }[]
  assert.ok(
    hooks.some((hook) => hook.event === 'SessionStart' && hook.args?.[0] === 'sandbox:check'),
  )
  const built = commands(hooksAt(join(build('claude-code'), 'hooks/hooks.json')))
  assert.ok(built.some((one) => one.endsWith('baori.js" sandbox:check')))
})

import assert from 'node:assert/strict'
import {
  appendFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

type Json = Record<string, unknown>
interface BuildInput {
  readonly out: string
  readonly packagesDir?: string
  readonly packageDir: string
}
interface HostInput extends BuildInput {
  readonly host: string
  readonly source: Json
  readonly version: string
  readonly pin: Json
  readonly standIn: boolean
}
interface AssembleApi {
  copyRuntime: (input: BuildInput) => void
  writeHost: (input: HostInput) => void
}
interface NamesApi {
  nameProblems: (dir: string) => string[]
  visibleNameProblems: (dir: string) => string[]
  readAllow: () => { paths: Json[]; names: Json[] }
}
interface HooksApi {
  claudeHooks: (input: { paqadHooks: Json; source: Json; agents: string[] }) => unknown
}
/** A build module, loaded by path: the .mjs build helpers carry no type declarations. */
const load = async (name: string): Promise<unknown> =>
  (await import(`../plugins/build/${name}.mjs`)) as unknown
const repo = join(import.meta.dirname, '..')
const standIn = join(repo, 'test/__fixtures__/paqad-package')
const assemble = (await load('assemble')) as AssembleApi
const names = (await load('names')) as NamesApi
const hooksApi = (await load('hooks')) as HooksApi
const scratch = mkdtempSync(join(tmpdir(), 'bundle-names-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const json = (path: string): Json => JSON.parse(readFileSync(path, 'utf8')) as Json
const source = json(join(repo, 'plugins/baori/plugin.json'))
const pin = { version: '0.0.0-stand-in', integrity: 'sha512-stand', fingerprint: 'sha256:stand' }

function fakePackages(): string {
  const dir = mkdtempSync(join(scratch, 'packages-'))
  for (const name of ['baori', 'mcp']) {
    for (const part of ['bin', 'dist']) {
      mkdirSync(join(dir, name, part), { recursive: true })
      writeFileSync(join(dir, name, part, 'index.js'), '')
    }
    writeFileSync(join(dir, name, 'package.json'), JSON.stringify({ name, version: '1.2.3' }))
  }
  return dir
}

function build(host: string, packageDir = standIn): string {
  const out = mkdtempSync(join(scratch, `${host}-`))
  assemble.copyRuntime({ out, packagesDir: fakePackages(), packageDir })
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

// @obligation AC-10
void test('AC-10 the visible-name scan passes the built stand-in plugin for both hosts', () => {
  for (const host of ['claude-code', 'codex']) {
    const out = build(host)
    assert.deepEqual(names.nameProblems(out), [])
    assert.deepEqual(names.visibleNameProblems(out), [])
  }
})

// @obligation AC-10
void test('AC-10 a planted paqad: agent name fails the scan naming the file and the name', () => {
  const out = build('claude-code')
  appendFileSync(join(out, 'agents/baori-checks.md'), '\nDispatch paqad:paqad-review next.\n')
  const problems = names.nameProblems(out)
  assert.equal(problems.length, 1)
  assert.match(
    problems[0] ?? '',
    /^agents\/baori-checks\.md:\d+: paqad:paqad-review names Paqad outside the allow list/u,
  )
  assert.match(problems[0] ?? '', /plugins\/baori\/name-scan-allow\.json/u)
})

// @obligation AC-10
void test('AC-10 a planted command or file name outside the allow list fails the scan', () => {
  const out = build('codex')
  const hooks = json(join(out, 'hooks/hooks.json')) as { hooks: Record<string, unknown> }
  hooks.hooks.Stop = [{ hooks: [{ type: 'command', command: 'paqad-hud --open' }] }]
  writeFileSync(join(out, 'hooks/hooks.json'), JSON.stringify(hooks, null, 2))
  mkdirSync(join(out, 'skills/paqad-extra'), { recursive: true })
  writeFileSync(join(out, 'skills/paqad-extra/SKILL.md'), 'Run `paqad-ai join` in .paqad/ today.\n')
  const problems = names.nameProblems(out).join('\n')
  assert.match(problems, /hooks\/hooks\.json:\d+: "paqad-hud/u)
  assert.match(
    problems,
    /skills\/paqad-extra\/SKILL\.md:1: skills\/paqad-extra\/SKILL\.md names Paqad/u,
  )
  assert.doesNotMatch(problems, /paqad-ai join/u)
})

// @obligation AC-10
void test('AC-10 the committed allow list gives a reason for every entry and covers the CLI name and .paqad/ paths', () => {
  const allow = names.readAllow()
  for (const entry of [...allow.paths, ...allow.names]) {
    assert.equal(typeof entry.pattern, 'string')
    assert.ok(String(entry.reason).length > 10, `${String(entry.pattern)} has no reason`)
  }
  const dir = mkdtempSync(join(scratch, 'plain-'))
  mkdirSync(join(dir, 'skills/x'), { recursive: true })
  writeFileSync(
    join(dir, 'skills/x/SKILL.md'),
    'Run `paqad-ai checks run`, read .paqad/configs and PAQAD_FRAMEWORK_HOME.\n',
  )
  mkdirSync(join(dir, 'runtime/hooks'), { recursive: true })
  writeFileSync(join(dir, 'runtime/hooks/x.mjs'), "const name = 'paqad'\n")
  assert.deepEqual(names.nameProblems(dir), [])
})

// @obligation AC-11
for (const host of ['claude-code', 'codex']) {
  void test(`AC-11 the ${host} build declares only the baori MCP server and no prefixed tool name`, async () => {
    const out = build(host)
    const file = host === 'codex' ? '.codex-plugin/plugin.json' : '.mcp.json'
    const servers = (json(join(out, file)) as { mcpServers: Record<string, unknown> }).mcpServers
    assert.deepEqual(Object.keys(servers), ['baori'])
    assert.ok(!JSON.stringify(servers).includes('paqad'))
    const mcp = join(repo, 'packages/mcp/dist/index.js')
    if (existsSync(mcp)) {
      const { TOOL_NAMES } = (await import(mcp)) as { TOOL_NAMES: string[] }
      for (const tool of TOOL_NAMES) assert.doesNotMatch(tool, /^(baori|paqad|checks)[_-]/u)
    }
  })
}

// @obligation AC-24
void test('AC-24 a pinned package with an agent the stage list does not know is refused, naming it', () => {
  const dir = packageCopy((path) => {
    writeFileSync(
      join(path, 'runtime/claude-plugin/agents/paqad-launch.md'),
      '---\nname: paqad-launch\n---\n',
    )
    const manifest = json(join(path, '.claude-plugin/plugin.json')) as { agents: string[] }
    manifest.agents.push('./runtime/claude-plugin/agents/paqad-launch.md')
    writeFileSync(join(path, '.claude-plugin/plugin.json'), JSON.stringify(manifest))
  })
  assert.throws(() => build('claude-code', dir), /agent paqad-launch.*Update the stage list/su)
})

// @obligation AC-24
void test('AC-24 a matcher of an unknown shape or naming an unknown stage is refused, naming it', () => {
  const withMatcher = (matcher: string): Json => ({
    hooks: {
      SubagentStart: [
        {
          matcher,
          hooks: [
            {
              type: 'command',
              command: 'node "${CLAUDE_PLUGIN_ROOT}/runtime/hooks/plugin-session-start.mjs"',
            },
          ],
        },
      ],
    },
  })
  const agents = ['paqad-planning', 'paqad-checks']
  assert.throws(
    () => hooksApi.claudeHooks({ paqadHooks: withMatcher('^paqad-.*$'), source, agents }),
    /\^paqad-\.\*\$, a shape the build does not know\. Update the stage list/u,
  )
  assert.throws(
    () =>
      hooksApi.claudeHooks({
        paqadHooks: withMatcher('^(paqad:)?paqad-(planning|launch)$'),
        source,
        agents,
      }),
    /paqad-launch.*Update the stage list/su,
  )
  assert.throws(
    () =>
      hooksApi.claudeHooks({
        paqadHooks: withMatcher('^(paqad:)?paqad-(planning|review)$'),
        source,
        agents,
      }),
    /paqad-review, which is not in the stage list or the package/u,
  )
})

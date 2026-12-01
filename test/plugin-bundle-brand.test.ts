import assert from 'node:assert/strict'
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

type Json = Record<string, unknown>
interface Manifest {
  readonly name?: string
  readonly displayName?: string
  readonly version?: string
  readonly agents: readonly string[]
  readonly bundled: { readonly paqad: Json }
  readonly plugins: readonly { readonly name: string }[]
  readonly dependencies?: unknown
  readonly peerDependencies?: unknown
}
interface HooksFile {
  readonly modules?: unknown
  readonly hooks: Record<
    string,
    readonly { readonly hooks: readonly { readonly command: string }[] }[]
  >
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
interface RebrandApi {
  rebrandAgent: (body: string) => string
  agentFileName: (name: string) => string
  rebrandBin: (body: string) => string
  rebrandSkill: (body: string, host: string) => string
}
/** A build module, loaded by path: the .mjs build helpers carry no type declarations. */
const load = async (name: string): Promise<unknown> =>
  (await import(`../plugins/build/${name}.mjs`)) as unknown
const repo = join(import.meta.dirname, '..')
const standIn = join(repo, 'test/__fixtures__/paqad-package')
const assemble = (await load('assemble')) as AssembleApi
const rebrand = (await load('rebrand')) as RebrandApi
const scratch = mkdtempSync(join(tmpdir(), 'bundle-brand-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const json = (path: string): Json => JSON.parse(readFileSync(path, 'utf8')) as Json
const manifestAt = (path: string): Manifest => JSON.parse(readFileSync(path, 'utf8')) as Manifest
const hooksAt = (path: string): HooksFile => JSON.parse(readFileSync(path, 'utf8')) as HooksFile
const text = (path: string): string => readFileSync(path, 'utf8')
const source = json(join(repo, 'plugins/baori/plugin.json'))
const pin = { version: '0.0.0-stand-in', integrity: 'sha512-stand', fingerprint: 'sha256:stand' }

/** A small packages folder: the build copies bin, dist and package.json of baori and mcp. */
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

const runtimeOnly = (): string => {
  const out = mkdtempSync(join(scratch, 'out-'))
  assemble.copyRuntime({ out, packagesDir: fakePackages(), packageDir: standIn })
  return out
}

function build(
  host: string,
  change: (out: string) => void = () => undefined,
  hostPin: Json = pin,
): string {
  const out = runtimeOnly()
  change(out)
  assemble.writeHost({
    host,
    out,
    source,
    packageDir: standIn,
    version: '1.2.3',
    pin: hostPin,
    standIn: true,
  })
  return out
}

const claude = build('claude-code')
const codex = build('codex')
const agentsDir = join(standIn, 'runtime/claude-plugin/agents')
const keptLines = (body: string): string[] =>
  body.split('\n').filter((line) => /^(tools|model):/u.test(line))

// @obligation AC-8
void test('AC-8 each paqad-*.md agent ships as baori-*.md with Baori names and the tools and model lines kept', () => {
  const originals = readdirSync(agentsDir).sort()
  const built = readdirSync(join(claude, 'agents')).sort()
  assert.deepEqual(
    built,
    originals.map((name) => name.replace(/^paqad-/u, 'baori-')),
  )
  for (const name of originals) {
    const before = text(join(agentsDir, name))
    const after = text(join(claude, 'agents', name.replace(/^paqad-/u, 'baori-')))
    assert.match(
      after,
      new RegExp(`^name: ${name.replace(/^paqad-/u, 'baori-').replace('.md', '')}$`, 'mu'),
    )
    assert.deepEqual(keptLines(after), keptLines(before))
    assert.ok(after.includes('baori:baori-checks'))
    assert.ok(after.includes('The Baori orchestrator'))
    assert.ok(after.includes('`paqad-ai stage begin'))
    assert.ok(
      !after.includes('paqad:') && !/paqad/iu.test(after.replace(/paqad-ai|\.paqad\//gu, '')),
    )
  }
  assert.deepEqual(
    manifestAt(join(claude, '.claude-plugin/plugin.json')).agents,
    manifestAt(join(standIn, '.claude-plugin/plugin.json')).agents.map((path) =>
      path.replace('./runtime/claude-plugin/agents/paqad-', './agents/baori-'),
    ),
  )
})

// @obligation AC-8
void test('AC-8 the agent rewrite keeps the CLI name, .paqad/ paths, PAQAD_ names and the tools line byte for byte', () => {
  const body = [
    'tools: Read, paqad-thing, Bash',
    'model: paqad',
    'Run `paqad-ai stage end` and read .paqad/configs/bundle.yaml with PAQAD_FRAMEWORK_HOME set.',
    'Dispatch paqad:paqad-review, then Paqad says paqad-development is done.',
    '// @paqad-rule-script',
  ].join('\n')
  const out = rebrand.rebrandAgent(body)
  const lines = out.split('\n')
  assert.equal(lines[0], 'tools: Read, paqad-thing, Bash')
  assert.equal(lines[1], 'model: paqad')
  assert.equal(
    lines[2],
    'Run `paqad-ai stage end` and read .paqad/configs/bundle.yaml with PAQAD_FRAMEWORK_HOME set.',
  )
  assert.equal(lines[3], 'Dispatch baori:baori-review, then Baori says baori-development is done.')
  assert.equal(lines[4], '// @paqad-rule-script')
  assert.equal(rebrand.agentFileName('paqad-checks.md'), 'baori-checks.md')
})

// @obligation AC-9
void test('AC-9 the manifest, marketplace file, skills and bin fallback say Baori', () => {
  const manifest = manifestAt(join(claude, '.claude-plugin/plugin.json'))
  assert.equal(manifest.name, 'baori')
  assert.equal(manifest.displayName, 'Baori')
  assert.equal(manifestAt(join(codex, '.codex-plugin/plugin.json')).name, 'baori')
  const market = manifestAt(join(claude, '.claude-plugin/marketplace.json')) as Manifest & {
    name: string
  }
  assert.equal(market.name, 'eliyce')
  assert.deepEqual(
    market.plugins.map((one) => one.name),
    ['baori'],
  )
  for (const skill of ['dashboard', 'join', 'onboard'])
    assert.match(text(join(claude, 'skills', skill, 'SKILL.md')), /^description: .*Baori/mu)
  for (const out of [claude, codex]) {
    const bin = text(join(out, 'runtime/claude-plugin/bin/paqad-ai'))
    assert.ok(bin.includes('plugins/data/baori-eliyce'))
    assert.ok(!bin.includes('paqad-eliyce'))
  }
  assert.equal(
    rebrand.rebrandBin('set "D=%USERPROFILE%\\.claude\\plugins\\data\\paqad-eliyce"'),
    'set "D=%USERPROFILE%\\.claude\\plugins\\data\\baori-eliyce"',
  )
})

// @obligation AC-12
void test("AC-12 Paqad's package.json, dist and runtime sit at the plugin root and the manifest records the pin", () => {
  for (const out of [claude, codex]) {
    assert.equal(manifestAt(join(out, 'package.json')).name, 'paqad-ai')
    assert.ok(existsSync(join(out, 'dist/cli/index.js')))
    assert.ok(existsSync(join(out, 'runtime/hooks/plugin-session-start.mjs')))
    assert.ok(existsSync(join(out, 'runtime/baori/package.json')))
    assert.ok(existsSync(join(out, 'runtime/mcp/package.json')))
    assert.ok(!existsSync(join(out, 'runtime/paqad')))
  }
  for (const manifest of [
    manifestAt(join(claude, '.claude-plugin/plugin.json')),
    manifestAt(join(codex, '.codex-plugin/plugin.json')),
  ]) {
    assert.deepEqual(manifest.bundled.paqad, {
      version: pin.version,
      integrity: pin.integrity,
      fingerprint: pin.fingerprint,
    })
    assert.equal(manifest.version, '1.2.3')
    assert.equal(manifest.dependencies, undefined)
    assert.equal(manifest.peerDependencies, undefined)
  }
})

// @obligation AC-12
void test('AC-12 the build fails when the root package.json version and the pin differ', () => {
  for (const host of ['claude-code', 'codex']) {
    assert.throws(
      () =>
        build(host, (out) => {
          writeFileSync(
            join(out, 'package.json'),
            JSON.stringify({ name: 'paqad-ai', version: '9.9.9' }),
          )
        }),
      /The bundled Paqad is 9\.9\.9, the pin says 0\.0\.0-stand-in/u,
    )
    assert.throws(
      () => build(host, undefined, { ...pin, version: '1.135.0' }),
      /the pin says 1\.135\.0/u,
    )
  }
})

// @obligation AC-23
void test("AC-23 no band module, no /paqad or /paqad-hud command, Baori's band is the only band, no /paqad tray", () => {
  for (const out of [claude, codex]) {
    const hooks = hooksAt(join(out, 'hooks/hooks.json'))
    assert.equal(hooks.modules, undefined)
    assert.ok(!existsSync(join(out, 'runtime/claude-plugin/mod')))
    const visible = [
      'hooks/hooks.json',
      ...readdirSync(join(out, 'skills')).map((one) => `skills/${one}/SKILL.md`),
    ].map((file) => text(join(out, file)))
    for (const body of visible) assert.doesNotMatch(body, /\/paqad(-hud)?\b/u)
    const bands = Object.values(hooks.hooks)
      .flatMap((list) => list.flatMap((entry) => entry.hooks.map((one) => one.command)))
      .filter((command) => command.endsWith(' band'))
    assert.equal(bands.length, 1)
    const onboard = text(join(out, 'skills/onboard/SKILL.md'))
    assert.ok(!onboard.includes('tray'), 'the onboard skill no longer points at the /paqad tray')
  }
  const real =
    "Opens the one-click paqad onboarding journey: takes the /paqad onboard tray answer or asks one question about the team's AI tools. Use when the project has not been onboarded yet, after the /paqad onboard tray, or to resume an onboarding journey."
  assert.equal(
    rebrand.rebrandSkill(real, 'claude-code'),
    "Opens the one-click Baori onboarding journey: asks one question about the team's AI tools. Use when the project has not been onboarded yet, or to resume an onboarding journey.",
  )
  assert.equal(
    rebrand.rebrandSkill('the tray sends `/paqad:onboard claude-code`', 'codex'),
    'the tray sends `/baori:onboard claude-code`',
  )
})

// @obligation AC-26
void test('AC-26 dashboard, join and onboard ship as /baori: skills with their names and model invocation setting kept', () => {
  for (const out of [claude, codex]) {
    assert.deepEqual(readdirSync(join(out, 'skills')).sort(), [
      'baori-guide',
      'dashboard',
      'join',
      'onboard',
    ])
    for (const skill of ['dashboard', 'join', 'onboard']) {
      const before = text(join(standIn, 'runtime/claude-plugin/skills', skill, 'SKILL.md'))
      const after = text(join(out, 'skills', skill, 'SKILL.md'))
      assert.match(after, new RegExp(`^name: ${skill}$`, 'mu'))
      assert.match(after, /^disable-model-invocation: true$/mu)
      assert.equal(
        before.match(/paqad-ai[^\n]*/gu)?.length,
        after.match(/paqad-ai[^\n]*/gu)?.length,
      )
      assert.ok(
        !after
          .replace(/paqad-ai|\.paqad\//gu, '')
          .toLowerCase()
          .includes('paqad'),
        `${skill} still says paqad`,
      )
      if (out === codex)
        assert.ok(!after.includes('Claude Code:'), `${skill} for Codex says Claude Code:`)
    }
  }
  assert.ok(
    text(join(claude, 'skills/dashboard/SKILL.md')).includes(
      'Claude Code: Open the Baori dashboard',
    ),
  )
  const guide = text(join(claude, 'skills/baori-guide/SKILL.md'))
  assert.ok(
    guide.includes('`baori create`') &&
      guide.includes('`/baori:onboard`') &&
      guide.includes('`/baori:join`'),
  )
  assert.match(guide, /^description: .*baori create.*\/baori:onboard or \/baori:join/mu)
})

// @obligation AC-26
void test('AC-26 the Codex skill rewrite drops the Claude Code wording', () => {
  const skill =
    "description: 'Claude Code: Set up a paqad project.'\ncompatibility: 'Claude Code with a project folder open (needs a shell)'"
  assert.equal(
    rebrand.rebrandSkill(skill, 'codex'),
    "description: 'Set up a Baori project.'\ncompatibility: 'Codex with a project folder open (needs a shell)'",
  )
})

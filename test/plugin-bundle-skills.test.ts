import assert from 'node:assert/strict'
import {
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
import { createHash } from 'node:crypto'

type Json = Record<string, unknown>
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
interface SkillsApi {
  skillProblems: (input: { pluginDir: string; toolNames: string[] }) => Promise<string[]>
  bundledProblems: (input: { outDir: string }) => string[]
}
/** A build module, loaded by path: the .mjs build helpers carry no type declarations. */
const load = async (name: string): Promise<unknown> =>
  (await import(`../plugins/build/${name}.mjs`)) as unknown
const repo = join(import.meta.dirname, '..')
const standIn = join(repo, 'test/__fixtures__/paqad-package')
const pluginDir = join(repo, 'plugins/baori')
const assemble = (await load('assemble')) as AssembleApi
const skills = (await load('skills')) as SkillsApi
const scratch = mkdtempSync(join(tmpdir(), 'bundle-skills-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const json = (path: string): Json => JSON.parse(readFileSync(path, 'utf8')) as Json
const source = json(join(pluginDir, 'plugin.json'))
const pin = { version: '0.0.0-stand-in', integrity: 'sha512-stand', fingerprint: 'sha256:stand' }
const mcpIndex = join(repo, 'packages/mcp/dist/index.js')
const toolNames = async (): Promise<string[]> => {
  assert.ok(
    existsSync(mcpIndex),
    'packages/mcp is not built: run npm run build at the repository root first.',
  )
  return ((await import(mcpIndex)) as { TOOL_NAMES: string[] }).TOOL_NAMES
}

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

/** Both hosts built into one folder, as the build lays them out. */
function buildBoth(): string {
  const outDir = mkdtempSync(join(scratch, 'out-'))
  const packagesDir = fakePackages()
  for (const host of ['claude-code', 'codex']) {
    const out = join(outDir, host)
    assemble.copyRuntime({ out, packagesDir, packageDir: standIn })
    assemble.writeHost({
      host,
      out,
      source,
      packageDir: standIn,
      version: '1.2.3',
      pin,
      standIn: true,
    })
  }
  return outDir
}

// @obligation AC-25
void test("AC-25 the skill rule passes Baori's own skills folder with its full-lane record", async () => {
  assert.deepEqual(await skills.skillProblems({ pluginDir, toolNames: await toolNames() }), [])
  const record = json(join(pluginDir, 'skills/baori-guide/authoring.json'))
  const hash = createHash('sha256')
    .update(readFileSync(join(pluginDir, 'skills/baori-guide/SKILL.md')))
    .digest('hex')
  assert.equal(record.lane, 'full')
  assert.equal(record.content_hash, `sha256:${hash}`)
})

// @obligation AC-25
void test('AC-25 the skill rule keeps its strictness for plugins/baori/skills only', async () => {
  const copy = mkdtempSync(join(scratch, 'plugin-'))
  cpSync(pluginDir, copy, { recursive: true })
  writeFileSync(
    join(copy, 'skills/baori-guide/SKILL.md'),
    'changed outside the authoring flow, call `fix_it_propose`\n',
  )
  mkdirSync(join(copy, 'skills/second'), { recursive: true })
  const problems = await skills.skillProblems({
    pluginDir: copy,
    toolNames: await toolNames(),
  })
  assert.ok(problems.includes('skills: more than the one guide skill'))
  assert.ok(
    problems.includes(
      'skills/baori-guide: no authoring record from the full lane matches this file',
    ),
  )
  assert.ok(problems.includes('skills/baori-guide: fix_it_propose is not in tools/list'))
  assert.ok(problems.includes('skills/second: SKILL.md is missing'))
})

// @obligation AC-25
void test('AC-25 a separate rule checks the bundled Paqad skills and agents of the built plugin', () => {
  const outDir = buildBoth()
  assert.deepEqual(skills.bundledProblems({ outDir }), [])
  assert.deepEqual(skills.bundledProblems({ outDir: join(outDir, 'claude-code') }), [])
  writeFileSync(
    join(outDir, 'claude-code/agents/paqad-review.md'),
    '---\nname: paqad-review\n---\nRun paqad:paqad-review.\n',
  )
  mkdirSync(join(outDir, 'codex/agents'))
  writeFileSync(
    join(outDir, 'codex/skills/join/SKILL.md'),
    "---\nname: join\ndescription: 'Claude Code: join'\n---\n",
  )
  const problems = skills.bundledProblems({ outDir })
  assert.ok(
    problems.includes('claude-code/agents/paqad-review.md: a bundled agent is named baori-*.md'),
  )
  assert.ok(problems.includes('claude-code/agents/paqad-review.md: still says paqad:'))
  assert.ok(
    problems.includes('claude-code/agents/paqad-review.md: not listed in plugin.json agents'),
  )
  assert.ok(problems.includes('codex/agents: the Codex copy has no agents folder'))
  assert.ok(problems.includes('codex/skills/join: the Codex copy says Claude Code:'))
})

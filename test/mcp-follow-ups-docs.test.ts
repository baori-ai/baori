import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Tracker conditions of change 01M8MD61M6GYZ5EN3E92KKDDJC (MCP standard and
// set-up follow-ups for Egret). They check what is present, so they hold after
// a merge.

const repo = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(repo, path), 'utf8')

const CHANGE = '01M8MD61M6GYZ5EN3E92KKDDJC'
const TITLE = 'MCP standard and set-up follow-ups for Egret'
const ENTRY = `## 2026-11-29: ${TITLE} (change ${CHANGE})`
/** The long dash character, written as a code so this file holds none. */
const EM_DASH = new RegExp(String.fromCharCode(0x2014), 'u')

/** The section of a file from a heading to the next heading of the same level. */
function section(text: string, heading: string, next: string): string {
  assert.equal(text.split('\n').filter((line) => line === heading).length, 1, heading)
  const from = text.indexOf(`${heading}\n`)
  const stop = text.indexOf(next, from + 1)
  return text.slice(from, stop < 0 ? undefined : stop)
}

/** The merge base of HEAD with origin/main, else with main; the test fails when neither gives one. */
function mergeBase(): string {
  for (const ref of ['origin/main', 'main']) {
    const ran = spawnSync('git', ['merge-base', 'HEAD', ref], { cwd: repo, encoding: 'utf8' })
    if (ran.status === 0 && ran.stdout.trim() !== '') return ran.stdout.trim()
  }
  return assert.fail(
    'HEAD has no merge base with origin/main or main: fetch main, then run this test again',
  )
}

/** A file as it stood at the merge base with main, so the comparison holds before and after this change commits. */
const atBase = (path: string): string =>
  execFileSync('git', ['show', `${mergeBase()}:${path}`], {
    cwd: repo,
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  })

// Each named test title is written in its file, so the tracker cannot drift.
// @obligation AC-49 MS-60
void test('AC-49 (MS-60): progress.md has the section with the change, EC-Q5, EC-Q7, negotiation and all five items', () => {
  const now = read('docs/progress.md')
  const added = section(now, `### 2026-11-29, ${TITLE} (change ${CHANGE})`, '\n### ')
  for (const word of ['EC-Q5', 'EC-Q7', 'negotiation']) assert.ok(added.includes(word), word)
  for (const item of [
    'Submit (EC-Q7)',
    'Set-up library (EC-Q5)',
    'Standard in the rc tarballs',
    'Plugin layout',
    'Revision negotiation',
  ])
    assert.ok(added.includes(`**${item}:** Built`), item)
  assert.match(added, /\*\*Still open:\*\*/u)
  assert.match(added, /\*\*Found, not fixed:\*\*/u)
  assert.doesNotMatch(added, EM_DASH)
  for (const file of [
    'packages/mcp/test/standard-actions.test.ts',
    'packages/baori/test/deploy-api.test.ts',
    'packages/contract/test/mcp-standard.test.ts',
    'test/plugin-layout.test.ts',
    'packages/mcp/test/mcp-server.test.ts',
  ]) {
    assert.ok(added.includes(file), file)
    const body = read(file)
    const titles = [...added.matchAll(/"(AC-[^"]+)"/gu)].map((found) => found[1] ?? '')
    const own = titles.filter((title) => body.includes(title))
    assert.ok(own.length > 0, `${file} has none of the titles progress.md names`)
  }
})

// @obligation AC-50 MS-40
void test('AC-50 (MS-40): the decisions log has the entry once, accepted, with rulings a to g, the layout and what Egret must do', () => {
  const log = read('docs/decisions-during-build.md')
  const added = section(log, ENTRY, '\n## ')
  assert.match(added, /^Status: accepted\. The owner delegated every ruling/mu)
  for (const letter of ['a', 'b', 'c', 'd', 'e', 'f', 'g'])
    assert.match(added, new RegExp(`^- \\*\\*${letter}\\. `, 'mu'), `ruling ${letter}`)
  assert.match(added, /^- \*\*Item 4, one folder per host/mu)
  for (const cite of ['AF-D68', 'AF-D87', 'I11']) assert.ok(added.includes(cite), cite)
  for (const word of [
    'other_revision_answer',
    'next_step_actions',
    'openWorldHint',
    '{ requested, answered }',
    'runtime-pin.json',
    'release-key.pub',
    'plugins/shared',
    'OpenAI',
    '${CLAUDE_PLUGIN_ROOT}',
    'scripts/deploy-pin.mjs',
    'baori/deploy',
    'protocol_revision_unsupported',
  ])
    assert.ok(added.includes(word), word)
  assert.doesNotMatch(added, EM_DASH)
})

// @obligation AC-50 MS-40
void test('AC-50 (MS-40): the decisions log only gained text, every earlier byte is the same as at the merge base with main', () => {
  const before = atBase('docs/decisions-during-build.md')
  const now = read('docs/decisions-during-build.md')
  assert.ok(
    now.startsWith(before.includes(ENTRY) ? before.slice(0, before.indexOf(ENTRY)) : before),
  )
})

// @obligation AC-51
void test('AC-51: the module summaries and the contract and mcp READMEs name baori/deploy and ./mcp-standard', () => {
  const standard = /@baori\/contract\/mcp-standard/u
  const fromContract = /now comes from the contract package/u
  const framework = read('docs/modules/framework/index/summary.md')
  assert.match(framework, /`baori\/deploy`/u)
  assert.match(framework, standard)
  const contract = read('docs/modules/contract/index/summary.md')
  assert.match(contract, /`\.\/mcp-standard`/u)
  assert.match(contract, standard)
  assert.match(contract, fromContract)
  const contractReadme = read('packages/contract/README.md')
  assert.match(contractReadme, standard)
  assert.match(contractReadme, /`baori\/deploy`/u)
  assert.match(contractReadme, fromContract)
  const mcpReadme = read('packages/mcp/README.md')
  assert.match(mcpReadme, /`\.\/mcp-standard`/u)
  assert.match(mcpReadme, /`baori\/deploy`/u)
  assert.match(mcpReadme, fromContract)
})

// @obligation AC-53
void test('AC-53: no Baori screen file and no site-map journey changed in this change', () => {
  const listed = (args: string[]): string[] => {
    try {
      return execFileSync('git', args, { cwd: repo, encoding: 'utf8' }).split('\n').filter(Boolean)
    } catch {
      return []
    }
  }
  const changed = [
    ...listed(['diff', '--name-only', 'HEAD']),
    ...listed(['ls-files', '--others', '--exclude-standard']),
  ]
  for (const file of changed) {
    assert.ok(!file.startsWith('docs/site-map/journeys/'), file)
    assert.ok(!/^packages\/(console|view)\/src\/.*\.(tsx|css)$/u.test(file), file)
  }
})

/** The decisions entry of this change, read once. */
const entryText = (): string => section(read('docs/decisions-during-build.md'), ENTRY, '\n## ')

// @obligation AC-35 MS-42
void test('AC-35 (MS-42): the decisions entry records one folder per host and cites AF-D68, AF-D87 and I11', () => {
  const added = entryText()
  assert.match(added, /one folder per host/u)
  assert.match(added, /<out>\/claude-code/u)
  assert.match(added, /<out>\/codex/u)
  for (const cite of ['AF-D68', 'AF-D87', 'I11']) assert.ok(added.includes(cite), cite)
})

/**
 * The words of three earlier lines that the owner ruled out on 30 December 2026 (issue 193, ruling 1: the app folder is
 * always agents/), and of the two lines that named the least Node before it became 26 (issue 218,
 * D-01MBAP9E7BCNTS2DQ8BGWCG7JT), with the words that took their place. Every other word of those lines is still held.
 */
const RULED_OUT: readonly (readonly [string, string])[] = [
  [' (default name `agents/`, any name allowed), laid out', ', always named `agents/`, laid out'],
  [
    "the app folder's default name is `agents/`, any name allowed. Whether",
    'the app folder is always `agents/` too, as the owner confirmed on 30 December 2026 (ruling 1 of baori-ai/baori#193). When the repository already has an `agents/` folder, `baori create <parent>` puts the app in `<parent>/agents`. Whether',
  ],
  [
    'as the default name of the Baori app folder (the folder holding `baori.config.ts`), any name allowed, while',
    'as the Baori app folder (the folder holding `baori.config.ts`), while',
  ],
  [
    'when no Node 25 or newer is found, the official Node 25 tarball',
    'when no Node 26 or newer is found (the least Node since 2 January 2027, D-01MBAP9E7BCNTS2DQ8BGWCG7JT), the official Node 26 tarball',
  ],
  ['the private Node 25', 'the private Node 26'],
]

/** The lines, without the blanks that fill the last cell of a table row: they follow from the other cells. */
const linesOf = (text: string): string[] =>
  text.split('\n').map((line) => line.replace(/ +\|$/u, ' |'))

// @obligation AC-36
void test('AC-36: ai-first.md keeps every line it had at the merge base with main in order and gains one Ruled 29 November 2026 block in I11', () => {
  const before = linesOf(atBase('docs/design/ai-first.md'))
  const now = linesOf(read('docs/design/ai-first.md'))
  let at = 0
  for (const earlier of before) {
    const line = RULED_OUT.reduce((text, [out, kept]) => text.replace(out, kept), earlier)
    const found = now.indexOf(line, at)
    assert.ok(found >= 0, `an earlier line is missing or moved: ${line.slice(0, 80)}`)
    at = found + 1
  }
  const text = now.join('\n')
  const ruled = '- **Ruled 29 November 2026 (Egret'
  assert.equal(text.split(ruled).length - 1, 1)
  const i11 = text.indexOf('### I11.')
  assert.ok(i11 >= 0 && text.indexOf(ruled) > i11 && text.indexOf(ruled) < text.indexOf('### I12.'))
})

// @obligation AC-37
void test('AC-37: the decisions entry lists the found-not-fixed items', () => {
  const added = entryText()
  const found = added.slice(added.indexOf('Found, not fixed.'), added.indexOf('What Egret must do'))
  assert.ok(found.length > 20)
  for (const word of [
    'plugins/baori',
    'plugins/shared',
    'OpenAI',
    '`codex`',
    '${CLAUDE_PLUGIN_ROOT}',
    'Paqad U-2',
    'built deploy program',
  ])
    assert.ok(found.includes(word), word)
})

// @obligation AC-54
void test('AC-54: the root package still wires lint, knip, typecheck, rules and test (the checks stage runs them)', () => {
  const scripts = (JSON.parse(read('package.json')) as { scripts: Record<string, string> }).scripts
  assert.equal(scripts.lint, 'eslint .')
  assert.equal(scripts.knip, 'knip')
  assert.equal(scripts.typecheck, 'tsc -b')
  assert.equal(scripts.rules, 'node scripts/rules.mjs')
  assert.match(scripts.test ?? '', /npm run test --workspaces/u)
})

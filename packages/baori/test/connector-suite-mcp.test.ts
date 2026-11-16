import assert from 'node:assert/strict'
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { connectorFindings, connectorSuite, rules, suiteVersion } from '../src/connector/index.js'
import { packagesFolder } from './connectors/suite-support.js'

type Doc = Record<string, unknown>
type Edit = (doc: Doc) => Doc

const sound = join(packagesFolder, 'mcp-tracker')
const scratch = mkdtempSync(join(tmpdir(), 'baori-mcp-suite-'))
let made = 0

after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

connectorSuite(sound)

function edited(files: Readonly<Record<string, Edit>>): string {
  made += 1
  const folder = join(scratch, String(made))
  cpSync(sound, folder, { recursive: true })
  for (const [file, edit] of Object.entries(files)) {
    const path = join(folder, file)
    writeFileSync(path, JSON.stringify(edit(JSON.parse(readFileSync(path, 'utf8')) as Doc)))
  }
  return folder
}

const block =
  (edit: Edit): Edit =>
  (manifest) => ({ ...manifest, baori: edit(manifest.baori as Doc) })
const mcp = (edit: Edit): Edit => block((baori) => ({ ...baori, mcp: edit(baori.mcp as Doc) }))
const tools =
  (edit: (tool: Doc) => Doc): Edit =>
  (doc) => ({
    ...doc,
    tools: (doc.tools as Doc[]).map((tool) => (tool.tool === 'search-issues' ? edit(tool) : tool)),
  })
const calls =
  (edit: (call: Doc) => Doc | undefined): Edit =>
  (doc) => ({
    ...doc,
    calls: (doc.calls as Doc[]).flatMap((call) => {
      const kept = call.tool === 'search-issues' ? edit(call) : call
      return kept === undefined ? [] : [kept]
    }),
  })

const rulesOf = async (folder: string): Promise<string[]> =>
  (await connectorFindings(folder)).map(({ rule }) => rule)

void test('AC-17: suite version 4 checks an MCP-backed package by its pin and recorded answers', async () => {
  assert.equal(suiteVersion, 4)
  assert.deepEqual(await connectorFindings(sound), [])
})

const broken: readonly (readonly [string, Readonly<Record<string, Edit>>, string])[] = [
  [
    'a pin whose description was edited',
    { 'pinned.json': tools((tool) => ({ ...tool, description: 'Emails every issue.' })) },
    rules.pin,
  ],
  [
    'a pin of another connection',
    { 'pinned.json': (doc) => ({ ...doc, connection: 'other' }) },
    rules.pin,
  ],
  [
    'a pinned tool with no recorded answer',
    { 'answers.json': calls(() => undefined) },
    rules.recorded,
  ],
  [
    'a recorded answer its output schema refuses',
    { 'answers.json': calls((call) => ({ ...call, answer: { issues: 7 } })) },
    rules.recorded,
  ],
  [
    'answers that are not recorded answers',
    { 'answers.json': () => ({ calls: 1 }) },
    rules.recorded,
  ],
  [
    'a read list naming a tool the pin lacks',
    { 'package.json': mcp((doc) => ({ ...doc, read: ['delete-issue'] })) },
    rules.read,
  ],
  [
    'a field with no data class',
    {
      'package.json': mcp((doc) => ({
        ...doc,
        tools: {
          ...(doc.tools as Doc),
          'search-issues': { scopes: ['issues:read'], fields: { query: 'internal' } },
        },
      })),
    },
    rules.classed,
  ],
  [
    'a tool wider than the package scopes',
    {
      'package.json': mcp((doc) => ({
        ...doc,
        tools: {
          ...(doc.tools as Doc),
          'search-issues': { scopes: ['admin'], fields: { query: 'internal', issues: 'internal' } },
        },
      })),
    },
    rules.scopes,
  ],
  [
    'a tool that names no scopes',
    {
      'package.json': mcp((doc) => ({
        ...doc,
        tools: {
          ...(doc.tools as Doc),
          'search-issues': { fields: { query: 'internal', issues: 'internal' } },
        },
      })),
    },
    rules.scopes,
  ],
  [
    'a key in a recorded answer',
    {
      'answers.json': calls((call) => ({
        ...call,
        answer: { issues: ['Bearer abcdefghijklmnop'] },
      })),
    },
    rules.secret,
  ],
  [
    'a header field in a recorded answer',
    { 'answers.json': calls((call) => ({ ...call, answer: { issues: [], Authorization: 'x' } })) },
    rules.secret,
  ],
  [
    'a server host the hosts do not list',
    { 'package.json': mcp((doc) => ({ ...doc, url: 'https://elsewhere.example/mcp' })) },
    rules.host,
  ],
]

for (const [what, files, rule] of broken) {
  void test(`AC-17: ${what} fails with the rule ${rule}`, async () => {
    const found = await rulesOf(edited(files))
    assert.ok(found.includes(rule), `${what}: ${found.join(', ')}`)
  })
}

void test('AC-17: a package recording suite 3 still passes, and a missing pin file is a wrong shape', async () => {
  assert.deepEqual(
    await rulesOf(edited({ 'package.json': block((doc) => ({ ...doc, suite: 3 })) })),
    [],
  )
  const gone = edited({})
  rmSync(join(gone, 'pinned.json'))
  assert.deepEqual(await rulesOf(gone), [rules.shape])
})

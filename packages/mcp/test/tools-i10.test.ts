import assert from 'node:assert/strict'
import { readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import * as api from 'baori/api'

import { docsSearch } from '../src/docs/search.ts'
import { callTool, type ToolDeps } from '../src/tools.ts'
import {
  canary,
  docsSource,
  fixedNow,
  project,
  toolDeps,
  removeProjects,
} from './tools/tool-support.ts'

const root = project()
after(removeProjects)

/** What the CLI command prints when the terminal runs it in the same project. */
async function printed(run: (io: api.Io) => Promise<number> | number): Promise<unknown> {
  const out: string[] = []
  const err: string[] = []
  const io: api.Io = { cwd: root, out: (line) => out.push(line), err: (line) => err.push(line) }
  try {
    return { exit_code: await run(io), out, err }
  } catch (error) {
    err.push((error as Error).message)
    return { exit_code: 1, out, err }
  }
}

const output = async (
  deps: ToolDeps,
  name: string,
  args: unknown,
): Promise<Readonly<Record<string, unknown>>> =>
  (await callTool(deps, name, args)).structuredContent

const linesOf = (output: Readonly<Record<string, unknown>>): unknown => ({
  exit_code: output.exit_code,
  out: output.out,
  err: output.err,
})

const caseId = 'C-01M89HTRXP29V1Q0SWGP814FR5'
const scan = { scanner: api.scanText, clock: () => fixedNow }

const commandCases: readonly (readonly [
  string,
  Record<string, unknown>,
  (io: api.Io) => Promise<number> | number,
])[] = [
  [
    'app_create',
    { draft: 'draft.json' },
    (io) => api.createCommand(api.createFlagsOf(['--draft', 'draft.json']), io, api.createSeams()),
  ],
  [
    'case_save',
    { file: 'case.yaml', made_up_of: caseId },
    (io) => api.caseAddCommand(api.caseAddFlagsOf(['case.yaml', '--made-up-of', caseId]), io, scan),
  ],
  ['step_explain', { agent: 'refund' }, (io) => api.explainCommand('refund', io)],
  [
    'test_run',
    { made_up: true },
    (io) => api.testThroughGuard(['--made-up'], io, toolDeps(root).seams),
  ],
  ['view_open', {}, (io) => api.previewCommand(io, { open: () => Promise.resolve() })],
  ['band_state_read', {}, (io) => api.bandCommand(io, () => fixedNow)],
]

// @obligation AC-91
void test('AC-91 (PI-22): each command tool says what its CLI command prints in the same project', async () => {
  writeFileSync(join(root, 'case.yaml'), 'input: {}\n')
  for (const [name, args, cli] of commandCases) {
    const tool = await output(toolDeps(root), name, args)
    assert.match(String(tool.command), /^baori /u, name)
    assert.deepEqual(linesOf(tool), await printed(cli), name)
  }
})

// @obligation AC-91
void test('AC-91 (PI-22): environment_list, try_cost_estimate and connector_write match the code their commands run', async () => {
  const deps = toolDeps(root)
  const environments = await output(deps, 'environment_list', { target: 'staging' })
  const doc = await api.loadEnvironments(root, 'staging')
  assert.deepEqual(
    (environments.environments as { name: string }[]).map((one) => one.name),
    Object.keys(doc.environments),
  )
  const cost = await output(deps, 'try_cost_estimate', {
    context_chars: 8000,
    price_input: 3,
    price_output: 15,
    past_tries: [0.2, 0.4, 0.3],
  })
  assert.deepEqual(
    cost,
    api.estimateTryCost({
      contextChars: 8000,
      pricePerMillion: { input: 3, output: 15 },
      pastTries: [0.2, 0.4, 0.3],
    }),
  )
  const written = await output(deps, 'connector_write', {
    driver: 'shopkeep',
    hosts: ['api.shopkeep.example'],
    env: ['SHOPKEEP_API_KEY'],
  })
  const skeleton = api.connectorSkeleton({
    driver: 'shopkeep',
    name: '@baori/connector-shopkeep',
    hosts: ['api.shopkeep.example'],
    env: ['SHOPKEEP_API_KEY'],
  })
  assert.deepEqual(written.files, Object.keys(skeleton).sort())
  assert.ok(readdirSync(join(root, 'connector-shopkeep')).includes('package.json'))
  const again = await callTool(deps, 'connector_write', { driver: 'shopkeep' })
  assert.equal(again.structuredContent.code, 'input_invalid')
})

// @obligation AC-91
void test('AC-91 (PI-22): docs_search answers what the docs bundle holds and refuses a bundle the shipped key does not verify', async () => {
  const source = docsSource('2026-11-25T00:00:00.000Z')
  const found = await output(toolDeps(root, { docs: source }), 'docs_search', { query: 'case' })
  assert.deepEqual(found, { ...docsSearch(source, { query: 'case' }) })
  assert.equal((found.answers as readonly { old: boolean }[])[0]?.old, true)
  const real = { ...toolDeps(root), docs: undefined }
  const unset = await callTool(real, 'docs_search', { query: 'case' })
  assert.equal(unset.structuredContent.code, 'docs_bundle_refused')
})

// @obligation AC-91
// @obligation AC-18
void test('AC-91 (PI-22): a canary finds no key, code or fingerprint in any tool output', async () => {
  const deps = toolDeps(root)
  const calls: readonly (readonly [string, Record<string, unknown>])[] = [
    ['project_status', {}],
    ['release_propose', {}],
    ['release_rollback_propose', {}],
    ['fix_propose', {}],
    ['fix_try_list', {}],
    ['run_log_list', {}],
    ['docs_search', { query: 'release' }],
    ['environment_list', {}],
    ['try_cost_estimate', { context_chars: 10, price_input: 1, price_output: 1 }],
    ...commandCases.map(([name, args]) => [name, args] as const),
  ]
  for (const [name, args] of calls) {
    const seen = { ...(await callTool(deps, name, args)).structuredContent, next_cursor: undefined }
    const text = JSON.stringify(seen).replaceAll(root, '<project>')
    assert.doesNotMatch(text, new RegExp(canary, 'u'), name)
    assert.doesNotMatch(
      text,
      /-----BEGIN|PRIVATE KEY|\b[0-9a-f]{40,}\b|[A-Za-z0-9+/]{44,}|policyDigest|sha256:a1/u,
      name,
    )
  }
})

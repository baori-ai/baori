import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, symlinkSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { ConnectorTool } from '@baori/contract'

import { toolsTable } from '../../baori/src/connectors/compile-tools.js'
import { compileAgent } from '../../baori/src/index.js'
import { loadProject } from '../../baori/src/project/load-project.js'
import { runConfig } from '../../baori/src/compile/config/run-config.js'
import { connectionsFile, within } from '../../baori/test/config-support.js'
import { momoTools } from '../src/index.js'

const app = join(import.meta.dirname, '../app/momo')
const read = (file: string): string =>
  readFileSync(join(app, file), 'utf8').replaceAll("'baori'", "'BAORI'")

const folder = 'vendor/momo/app/momo'

const project = (): Record<string, string> => ({
  'baori.config.ts': "export const config = { modules: ['@baori/momo'] }\n",
  'app/support/agents/desk/agent.yaml': 'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\n',
  'config/connections.ts': connectionsFile("{ baori: { driver: 'baori' } }"),
  'vendor/momo/package.json': '{ "name": "@baori/momo", "version": "0.1.0", "type": "module" }\n',
  [`${folder}/agents/momo/agent.yaml`]: read('agents/momo/agent.yaml'),
  [`${folder}/agents/momo/Momo.ts`]: read('agents/momo/Momo.ts'),
  [`${folder}/approvals/Lesson.ts`]: read('approvals/Lesson.ts'),
  [`${folder}/schemas/MomoInput.ts`]: read('schemas/MomoInput.ts'),
  [`${folder}/schemas/MomoOutput.ts`]: read('schemas/MomoOutput.ts'),
})

const tools = () =>
  toolsTable(
    momoTools.map((one): readonly [string, ConnectorTool] => [
      `baori/${one.tool}`,
      {
        connection: 'baori',
        source: 'package',
        access: one.access,
        name: one.tool,
        description: one.description,
        input: { type: 'object', additionalProperties: true },
        output: { type: 'object', additionalProperties: true },
        hash: `sha256:${'0'.repeat(64)}`,
      },
    ]),
  )

// @obligation AC-86
void test('AC: Momo compiles as a Baori agent', () =>
  within(project(), async (root) => {
    mkdirSync(join(root, 'node_modules/@baori'), { recursive: true })
    symlinkSync(join(root, 'vendor/momo'), join(root, 'node_modules/@baori/momo'), 'dir')
    const config = await runConfig(root)
    const loaded = await loadProject(root, config.connections, config.project)
    assert.deepEqual([...(loaded.readOnlyAgents ?? [])], ['momo'])
    const manifest = loaded.manifest('momo')
    assert.deepEqual([...(manifest.connections ?? [])].sort(), ['baori:read', 'baori:write'])
    assert.deepEqual(manifest.entry, ['schedule'])
    const approval = manifest.approvals?.lesson
    assert.ok(approval)
    assert.deepEqual(approval.approvers, ['approve-lessons'])
    assert.equal(approval.count, 1)
    assert.equal(approval.within, '7d')
    const kept = manifest.metadata?.momo as {
      schedule: { day: string; hour: number; zone: string }
      budgetShare: number
    }
    assert.deepEqual(kept.schedule, { day: 'monday', hour: 9, zone: 'business' })
    assert.ok(kept.budgetShare > 0 && kept.budgetShare <= 0.1)
    const plan = await compileAgent({ root, agent: 'momo', tools: tools() })
    assert.equal(plan.agent, 'momo')
    const kinds = plan.steps.map((step) => step.kind)
    assert.ok(kinds.includes('approval'), 'one approval line holds the proposal')
    assert.ok(kinds.includes('gate'), 'a gate stops the run when Momo may not run')
    assert.equal(plan.steps[0].kind, 'tool')
  }))

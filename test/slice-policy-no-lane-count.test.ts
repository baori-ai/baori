import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test, type TestContext } from 'node:test'

import { checkSlicePolicy } from '@baori/contract'

import { stageContext } from '../packages/baori/src/cli/build/image/image-context.js'
import { agentDockerfile } from '../packages/baori/src/cli/build/image/dockerfile.js'
import { bin, repo } from './cli-harness.js'
import { repoProject } from './cli-projects.js'
import { goProof } from './go-proofs/runner.js'

const agentFile = 'app/agents/solo/Solo.ts'
const manifest = 'app/agents/solo/agent.yaml'
const policyText = '{"contract_version":"1","lanes":8}'

interface Looped {
  readonly root: string
  readonly write: (file: string, text: string) => void
  /** Writes the agent with this in place of the end of its loop line. */
  readonly loopEnds: (end: string) => void
  readonly plan: () => string
  readonly build: (env?: NodeJS.ProcessEnv) => {
    readonly status: number | null
    readonly said: string
  }
}

function looped(t: TestContext): Looped {
  const { root, drop } = repoProject('loop-project')
  t.after(drop)
  const write = (file: string, text: string): void => {
    writeFileSync(join(root, file), text)
  }
  const flow = readFileSync(join(root, agentFile), 'utf8')
  return {
    root,
    write,
    loopEnds: (end) => {
      const changed = flow.replace('words, count)', `words, count${end}`)
      assert.notEqual(changed, flow)
      write(agentFile, changed)
    },
    plan: () => readFileSync(join(root, '.baori/plans/solo.json'), 'utf8'),
    build: (env = {}) => {
      const ran = spawnSync(process.execPath, [bin, 'build'], {
        cwd: root,
        encoding: 'utf8',
        env: { ...process.env, ...env },
      })
      return { status: ran.status, said: ran.stdout + ran.stderr }
    },
  }
}

void test('AC-58: agent.yaml that names lanes is refused, and a flow line has no lanes to call', (t) => {
  const project = looped(t)
  const yaml = readFileSync(join(project.root, manifest), 'utf8')
  project.write(manifest, `${yaml}lanes: 2\n`)
  const refused = project.build()
  assert.equal(refused.status, 1)
  assert.match(
    refused.said,
    /agent\.yaml is not a valid manifest: \/ must NOT have additional property lanes\. Fix the field the path points to\./,
  )
  project.write(manifest, yaml)
  project.loopEnds(').lanes(2)')
  const line = project.build()
  assert.equal(line.status, 1)
  assert.match(line.said, /lanes is not a function/)
})

void test('AC-58: baori.config.ts, a loop argument and environment variables that name lanes change nothing in the plan', (t) => {
  const project = looped(t)
  const first = project.build()
  assert.equal(first.status, 0, first.said)
  const plan = project.plan()
  assert.match(plan, /"kind": ?"each"/)
  assert.doesNotMatch(plan, /lanes/)
  const same = (env?: NodeJS.ProcessEnv): void => {
    const ran = project.build(env)
    assert.equal(ran.status, 0, ran.said)
    assert.equal(project.plan(), plan)
  }
  same({ BAORI_LANES: '2', BAORI_SLICE_POLICY: policyText })
  project.write('baori.config.ts', 'export const config = { lanes: 2 }\n')
  same()
  project.loopEnds(', { lanes: 2 } as never)')
  same()
})

void test('AC-58: a slice-policy.json in the project never reaches the agent image, which keeps the one of its base', (t) => {
  const project = looped(t)
  project.write('slice-policy.json', policyText)
  const built = project.build()
  assert.equal(built.status, 0, built.said)
  project.write('.baori/slice-policy.json', policyText)
  const context = stageContext(project.root)
  t.after(context.drop)
  assert.ok(existsSync(join(context.dir, '.baori/plans/solo.json')))
  for (const file of ['slice-policy.json', '.baori/slice-policy.json'])
    assert.equal(existsSync(join(context.dir, file)), false, file)
  const text = agentDockerfile({ runtimeImage: 'baori-runtime', port: 4317, store: true })
  assert.doesNotMatch(text, /slice-policy/)
  const base = readFileSync(join(repo, 'docker/runtime/Dockerfile'), 'utf8')
  assert.match(base, /^COPY docker\/runtime\/slice-policy\.json \/var\/task\/slice-policy\.json$/mu)
  const held: unknown = JSON.parse(
    readFileSync(join(repo, 'docker/runtime/slice-policy.json'), 'utf8'),
  )
  assert.deepEqual(held, { contract_version: '1', lanes: 4, checkpoint_seconds: 60 })
  assert.equal(checkSlicePolicy(held).ok, true)
})

void test(
  'AC-58: an in-order loop runs one lane whatever the slice policy says',
  goProof('internal/engine/slice/TestAC21AnInOrderLoopGetsOneLaneWhateverThePolicySays'),
)

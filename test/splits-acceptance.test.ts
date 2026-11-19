import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const split = 'internal/engine/split/'

void test(
  'AC-64: only a wait over the threshold or time left under 60 seconds splits',
  goProof(`${split}TestAC64OnlyAWaitOverTheThresholdOrTimeLeftUnderSixtySecondsSplits`),
)
void test(
  'AC-65: parallel branches stay in one process on a server, pinned under the recorded debt',
  goProof(`${split}TestAC65ParallelBranchesStayInOneProcessOnAServer`),
)

const read = (file: string): string => readFileSync(`${root}${file}`, 'utf8')

void test('AC-68: no step, flow or config option requests a split; only parkThresholdSeconds tunes rule 1', () => {
  const places = [
    'packages/contract/schema/plan.json',
    'packages/baori/src/project/define-config.ts',
    'packages/baori/src/steps/AiStep.ts',
    'packages/baori/src/steps/Tool.ts',
    'packages/baori/src/steps/Agent.ts',
  ]
  for (const file of places) assert.doesNotMatch(read(file), /split/i, file)
  assert.match(
    read('packages/baori/src/project/define-config.ts'),
    /readonly parkThresholdSeconds\?: number/,
  )
})

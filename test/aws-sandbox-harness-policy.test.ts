import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Inputs } from './aws-sandbox/harness.js'
import { ACCOUNT, inputsFor, listOf, load, statements } from './aws-sandbox/harness.js'

const base = ['setup', '--account', ACCOUNT, '--alert-email', 'ops@example.com']

// @obligation AC-31
// @obligation LW-11
void test('AC-31: the harness policy holds one desk statement with exactly four rights on baori-sandbox-desk-* tables', async () => {
  const { harnessPolicy } = await load<{
    harnessPolicy: (inputs: Inputs, secretArn: string) => string
  }>('aws-sandbox/policies.mjs')
  const inputs = await inputsFor([...base])
  const dynamo = statements(harnessPolicy(inputs, 'arn:secret')).filter((one) =>
    listOf(one.Action).some((a) => a.startsWith('dynamodb:')),
  )
  assert.equal(dynamo.length, 1)
  assert.deepEqual(listOf(dynamo[0]?.Action ?? []).sort(), [
    'dynamodb:DeleteTable',
    'dynamodb:GetItem',
    'dynamodb:PutItem',
    'dynamodb:UpdateItem',
  ])
  assert.deepEqual(
    dynamo[0]?.Resource,
    `arn:aws:dynamodb:eu-west-3:${ACCOUNT}:table/baori-sandbox-desk-*`,
  )
})

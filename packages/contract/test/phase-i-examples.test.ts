import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  checkEnvironments,
  checkEraseReceipt,
  checkEraseRequest,
  checkLicence,
  explain,
  type Checked,
} from '../src/index.js'

const example = (path: string): unknown =>
  JSON.parse(readFileSync(new URL(`../examples/${path}`, import.meta.url), 'utf8')) as unknown

const passes = (result: Checked<unknown>, label: string): void => {
  assert.ok(result.ok, result.ok ? label : `${label}: ${explain(result.problems)}`)
}

// @obligation AC-2
void test('AC-2: the environments example widens reach and limits and validates', () => {
  const doc = example('environments/environments.json') as {
    environments: Record<string, { widening?: { allow: string[] } }>
  }
  passes(checkEnvironments(doc), 'environments.json')
  assert.deepEqual(doc.environments.production?.widening?.allow, ['reach', 'limits'])
})

// @obligation AC-2
void test('AC-2: a branch route to production, prod or live is refused', () => {
  const refused = example('environments/refused-branch-routes.json') as {
    routes: { to: string }[]
  }[]
  assert.deepEqual(
    refused.map((doc) => doc.routes[0]?.to),
    ['production', 'prod', 'live'],
  )
  for (const doc of refused) assert.equal(checkEnvironments(doc).ok, false)
})

// @obligation AC-2
void test('AC-2: the erase examples of a case and a subject validate', () => {
  passes(checkEraseRequest(example('erase-request/case.json')), 'erase-request/case.json')
  passes(checkEraseReceipt(example('erase-receipt/case.json')), 'erase-receipt/case.json')
  const subject = example('erase-receipt/subject.json') as { still_held: { where: string }[] }
  passes(checkEraseReceipt(subject), 'erase-receipt/subject.json')
  assert.deepEqual(
    subject.still_held.map((held) => held.where),
    ['signed_release', 'backup'],
  )
})

// @obligation AC-2
void test('AC-2: a licence of an account with a problem validates', () => {
  const licence = example('licence/problem-account.json') as { account_state: string }
  passes(checkLicence(licence), 'licence/problem-account.json')
  assert.equal(licence.account_state, 'problem')
})

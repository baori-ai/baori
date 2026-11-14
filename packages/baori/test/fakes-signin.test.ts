import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import { committedTools } from '../src/connectors/committed-tools.js'
import { connectorAnswer, useAnswers } from '../src/connectors/fakes/answer.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'
import { packageFiles, paymentsBlock } from './connectors/package-support.js'

const PAYMENTS = '@baori/connector-payments'
const connections: Connections = {
  format: 1,
  connections: { pay: { driver: 'payments', settings: {}, env: [] } },
}
const perPerson =
  'export const seen = []\n' +
  'export default {\n' +
  "  'retrieve-customer': (input, signedIn) => { seen.push(signedIn); " +
  "return { id: signedIn.person, email: signedIn.person + '@example.com' } },\n" +
  '}\n'

void test('AC-57: on fakes a per-person fake is given the run person and never a token, and no person is refused', () =>
  within(packageFiles(PAYMENTS, paymentsBlock(), { fake: perPerson }), async (root) => {
    setToolTable(committedTools(root, connections))
    useAnswers(root)
    for (const person of ['ann', 'bob']) {
      const answer = await connectorAnswer('pay/retrieve-customer', { customer: 'c' }, person)
      assert.deepEqual(answer, {
        output: { id: person, email: `${person}@example.com` },
        source: 'fake',
      })
    }
    const fake = (await import(`${root}/node_modules/${PAYMENTS}/fake.js`)) as {
      seen: object[]
    }
    assert.deepEqual(fake.seen, [{ person: 'ann' }, { person: 'bob' }])
    const call = (): Promise<unknown> =>
      Promise.resolve().then(() => connectorAnswer('pay/retrieve-customer', { customer: 'c' }))
    const message = await refuses(call(), 'connector-fake-sign-in')
    assert.match(message, /^connection pay needs a person to sign in before it can be used/u)
    assert.match(message, /baori connect pay --as <person>/u)
    setToolTable(undefined)
  }))

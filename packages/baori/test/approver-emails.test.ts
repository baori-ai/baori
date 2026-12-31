import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import { compileApprovers, type ApproverSources } from '../src/approvers/compile-approvers.js'
import type { ApproverSpecs } from '../src/approvers/define-approvers.js'
import type { ConnectorPackage } from '../src/connectors/package/registry.js'

const refusal = (error: Error, ...parts: RegExp[]): boolean => {
  for (const part of parts) assert.match(error.message, part)
  return true
}

const mailSources: ApproverSources = {
  connections: {
    format: 1,
    connections: { mail: { driver: 'email' }, slack: { driver: 'slack' } },
  } as unknown as Connections,
  packages: [
    { block: { driver: 'email', transport: 'mail' } },
    { block: { driver: 'slack', approvals: { channel: 'slack' } } },
  ] as unknown as readonly ConnectorPackage[],
}
const compileMailed = (specs: unknown) => compileApprovers(specs as ApproverSpecs, mailSources)

void test('AC-154: a mail connection keeps the address approval emails go to, apart from the user ids', () => {
  const compiled = compileMailed({ sara: { slack: 'U01', mail: 'sara@shop.example' } })
  assert.deepEqual(compiled.people, {
    sara: { roles: [], channels: { slack: 'U01' }, emails: { mail: 'sara@shop.example' } },
  })
})

void test('AC-154: a value that is not one plain address, or an address two people share, is refused', () => {
  for (const wrong of ['U01', 'Sara <sara@shop.example>', 'a@b.example, c@d.example', true]) {
    assert.throws(
      () => compileMailed({ sara: { mail: wrong } }),
      (e: Error) =>
        refusal(
          e,
          /not one plain email address/u,
          /Write the address alone, like sara@shop\.example/u,
        ),
    )
  }
  assert.throws(
    () =>
      compileMailed({
        ann: { mail: 'team@shop.example' },
        sara: { mail: 'Team@shop.example' },
      }),
    (e: Error) =>
      refusal(e, /Approver sara/u, /the address Team@shop\.example, which ann has too/u),
  )
})

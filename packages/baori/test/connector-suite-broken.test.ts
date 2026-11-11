import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorFindings, rules, type Rule } from '../src/connector/index.js'

const fixtures = join(import.meta.dirname, '__fixtures__/connector-packages')
const found = (name: string): ReturnType<typeof connectorFindings> =>
  connectorFindings(join(fixtures, name))

const broken: readonly (readonly [string, Rule, string | undefined, RegExp])[] = [
  ['secret-echoed', rules.secret, 'get-note', /the value of NOTES_SIGNING_KEY was found/u],
  ['write-unmarked', rules.write, 'create-note', /its operation is a POST/u],
  ['host-undeclared', rules.host, undefined, /server host files\.notes\.example/u],
  ['no-fake', rules.fake, 'create-note', /the fake has no function of that name/u],
  ['wrong-shape', rules.shape, undefined, /its baori block is not what a connector declares/u],
  ['webhook-no-scheme', rules.signing, undefined, /names no signing scheme/u],
  ['webhook-unknown-scheme', rules.signing, undefined, /names the signing scheme "md5"/u],
  [
    'webhook-undeclared-secret',
    rules.signing,
    undefined,
    /NOTES_HOOK_SECRET, which its env does not list/u,
  ],
]

void test('AC-43: a sound package passes every check of the suite', async () => {
  assert.deepEqual(await found('sound'), [])
})

for (const [name, rule, tool, sentence] of broken) {
  void test(`AC-43, AC-24: the ${name} package fails naming ${rule} and no other rule`, async () => {
    const findings = await found(name)
    assert.deepEqual(
      findings.map((one) => [one.rule, one.tool]),
      [[rule, tool]],
    )
    assert.match(findings[0]?.sentence ?? '', sentence)
    const who = `@baori/connector-${name}${tool === undefined ? '' : `, tool ${tool}`}: ${rule}: `
    assert.equal(findings[0]?.sentence.startsWith(who), true)
  })
}

void test('AC-44: a marker is set for every declared key and found on the error path of the fake', async () => {
  const before = process.env.NOTES_SIGNING_KEY
  const [leak] = await found('secret-echoed')
  assert.equal(
    leak?.sentence,
    '@baori/connector-secret-echoed, tool get-note: secret in output: the value of ' +
      'NOTES_SIGNING_KEY was found in what the fake answered, threw or printed. A fake never ' +
      'reads a key.',
  )
  assert.doesNotMatch(leak.sentence, /suite-marker/u)
  assert.equal(process.env.NOTES_SIGNING_KEY, before)
})

void test('AC-45: a write that states nothing about idempotency fails naming the tool and the statement', async () => {
  const findings = await found('no-idempotency')
  assert.deepEqual(
    findings.map((one) => [one.rule, one.tool]),
    [[rules.idempotency, 'create-note']],
  )
  assert.equal(
    findings[0]?.sentence,
    '@baori/connector-no-idempotency, tool create-note: write with no idempotency statement: ' +
      'it is a write that does not say whether the far side accepts an idempotency key. Add ' +
      'idempotency: { accepted: false }, or accepted: true with the header or the field.',
  )
})

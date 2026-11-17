import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { addresseeFindings } from '../src/connector/checks-approvals.js'
import { readPackage, rules, type Checked } from '../src/connector/checks-shape.js'
import { addresseesOf } from '../src/connectors/addressees.js'

const packages = join(import.meta.dirname, '..', '..')
const shipped = readdirSync(packages)
  .filter((name) => name.startsWith('connector-'))
  .sort()

const checked = (folder: string): Checked => {
  const pack = readPackage(join(packages, folder))
  assert.ok(!('rule' in pack) && !('mcp' in pack))
  return pack
}

const withTool = (pack: Checked, tool: string, edit: (declared: object) => object): Checked => {
  const declared = pack.block.tools[tool] ?? assert.fail(tool)
  const tools = { ...pack.block.tools, [tool]: edit(declared) as typeof declared }
  return { ...pack, block: { ...pack.block, tools } }
}

void test('AC-4: a send write with no addressee declaration is refused by the package checker', () => {
  const bare = withTool(checked('connector-email'), 'send-mail', (declared) => {
    const { addresses, sender, ...rest } = declared as Record<string, unknown>
    assert.ok(addresses !== undefined && sender !== undefined)
    return rest
  })
  const findings = addresseeFindings(bare)
  assert.deepEqual(
    findings.map((one) => [one.rule, one.tool]),
    [[rules.addresses, 'send-mail']],
  )
  assert.match(findings[0]?.sentence ?? '', /input field to can name the people it sends to/u)
})

void test('AC-4: a declaration naming a field the write does not take is refused', () => {
  const wrong = withTool(checked('connector-twilio'), 'send-sms', (declared) => ({
    ...declared,
    addresses: { Whom: 'to' },
    sender: { field: 'Sender.number' },
  }))
  const findings = addresseeFindings(wrong)
  assert.equal(findings.length, 1)
  assert.match(findings[0]?.sentence ?? '', /names the input field Whom/u)
})

void test('AC-4: every shipped send, invite and post write passes the addressee check', () => {
  const sound = shipped.flatMap((folder) => {
    const pack = readPackage(join(packages, folder))
    return 'rule' in pack || 'mcp' in pack ? [] : addresseeFindings(pack)
  })
  assert.deepEqual(
    sound.map(({ sentence }) => sentence),
    [],
  )
})

void test('AC-5: the framework reads the same addressee fields from every shipped package as the guard', () => {
  const read: Record<string, unknown> = {}
  for (const folder of shipped) {
    const manifest = JSON.parse(readFileSync(join(packages, folder, 'package.json'), 'utf8')) as {
      name: string
      baori: { tools?: Record<string, Parameters<typeof addresseesOf>[0]> }
    }
    for (const [tool, declared] of Object.entries(manifest.baori.tools ?? {})) {
      const stated = addresseesOf(declared)
      if (stated.addresses !== undefined || stated.sender !== undefined)
        read[`${manifest.name}/${tool}`] = stated
    }
  }
  const record = join(
    packages,
    '..',
    'runtime',
    'internal',
    'connections',
    'testdata',
    'addressees.json',
  )
  assert.deepEqual(read, JSON.parse(readFileSync(record, 'utf8')))
  assert.ok(Object.keys(read).length >= 12)
})

import assert from 'node:assert/strict'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const goTests = (folder: string): string[] =>
  readdirSync(folder).flatMap((name) => {
    const path = join(folder, name)
    if (statSync(path).isDirectory()) return goTests(path)
    return name.endsWith('_test.go') ? [path] : []
  })

const REAL_SENDER = /(anthropic|openai|adapter)\.New\([^)]*http\.DefaultClient/
const REAL_KEY = /os\.Getenv\("(ANTHROPIC|OPENAI)_API_KEY"\)/

void test('AC-1: no Go test sends to a provider through a real client or reads a real provider key', () => {
  const files = goTests('runtime')
  assert.ok(files.length > 50)
  for (const file of files) {
    const text = readFileSync(file, 'utf8')
    assert.ok(!REAL_SENDER.test(text), `${file} sends to a provider through a real client`)
    assert.ok(!REAL_KEY.test(text), `${file} reads a real provider key`)
  }
})

void test('AC-1: each driver test reaches its model through a stub or a loopback httptest server', () => {
  for (const driver of ['anthropic', 'openai', 'local', 'chat', 'compatible']) {
    const folder = join('runtime/internal/models', driver)
    const texts = goTests(folder).map((file) => readFileSync(file, 'utf8'))
    assert.ok(texts.length > 0, `${driver} has tests`)
    assert.ok(
      /type stub struct|httptest\.NewServer/.test(texts.join('\n')),
      `${driver} tests use a stub or httptest`,
    )
  }
})

const connectorFolders = [
  'packages/connector-stripe',
  'packages/connector-slack',
  'packages/connector-zendesk',
  'packages/connector-hubspot',
  'packages/connector-intercom',
  'packages/connector-gohighlevel',
  'packages/connector-perspective',
  'packages/connector-jira',
  'packages/connector-linear',
  'packages/connector-mailchimp',
  'packages/connector-s3',
  'packages/connector-airtable',
  'packages/connector-calendly',
  'packages/connector-microsoft-365',
  'packages/connector-confluence',
  'packages/connector-github',
  'packages/connector-google-workspace',
  'packages/connector-email',
  'packages/connector-postgres',
  'packages/connector-mysql',
  'packages/connector-shopify',
  'packages/connector-woocommerce',
  'packages/connector-mollie',
  'packages/connector-twilio',
  'packages/connector-telegram',
  'packages/connector-whatsapp',
]
const REACHES = /\bfetch\s*\(|XMLHttpRequest|WebSocket|process\.env|\bimport\s*\(/
const ALLOWED = /^(node:(assert\/strict|fs|path|test)|baori\/connector|\.{1,2}\/[\w./-]+)$/

const scripts = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, encoding: 'utf8' })
    .filter((name) => name.endsWith('.js') && !name.includes('node_modules'))
    .map((name) => join(folder, name))

const imported = (text: string): string[] =>
  [...text.matchAll(/\bfrom\s+'([^']+)'/g)].map((match) => match[1] ?? '')

void test('AC-54: no file of the Stripe or Slack package can reach a host, so no test can reach Stripe or Slack', () => {
  for (const folder of connectorFolders) {
    const files = scripts(folder)
    assert.ok(files.length >= 4, `${folder} has its modules and its tests`)
    for (const file of files) {
      const text = readFileSync(file, 'utf8')
      assert.ok(!REACHES.test(text), `${file} can make a call or read a key`)
      for (const name of imported(text)) {
        assert.match(name, ALLOWED, `${file} imports ${name}`)
      }
    }
  }
})

void test('AC-54: each connector package runs its own tests under the 95 percent thresholds', () => {
  for (const folder of connectorFolders) {
    const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as {
      scripts: Record<string, string>
    }
    for (const kind of ['lines', 'branches', 'functions']) {
      assert.match(manifest.scripts.test ?? '', new RegExp(`--test-coverage-${kind}=95`), folder)
    }
    assert.deepEqual(Object.keys(manifest.scripts), ['test'])
  }
})

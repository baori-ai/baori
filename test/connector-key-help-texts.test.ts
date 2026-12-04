import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

// Docker pass P5-01 (AC-401, AC-402) and P5-10 (AC-403): every connector and model package carries a plain
// test_key_help the contract schema accepts, and the source-only READMEs say what the guard proves.

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

interface Field {
  readonly maxLength: number
  readonly pattern: string
}
const schema = JSON.parse(read('packages/contract/schema/connector.json')) as {
  properties: { test_key_help: Field }
}
const field = schema.properties.test_key_help
const pattern = new RegExp(field.pattern, 'u')

const owners = readdirSync(join(root, 'packages')).filter(
  (name) => name.startsWith('connector-') || name === 'model-anthropic' || name === 'model-openai',
)

const helpOf = (name: string): unknown =>
  (JSON.parse(read(`packages/${name}/package.json`)) as { baori: Record<string, unknown> }).baori
    .test_key_help

// @obligation AC-401
void test('AC-401: every connector package and the Anthropic and OpenAI model packages carry a valid test_key_help', () => {
  assert.ok(owners.length >= 32)
  for (const name of owners) {
    const help = helpOf(name)
    assert.equal(typeof help, 'string', name)
    const text = help as string
    assert.ok(text.length >= 1 && text.length <= field.maxLength, `${name} length`)
    assert.ok(pattern.test(text), `${name} markup, brackets or control characters`)
    assert.doesNotMatch(text, /https?:|www\./u, `${name} link`)
  }
})

// @obligation AC-402
void test('AC-402: Stripe, HubSpot, email and Anthropic name where the vendor gives a test key', () => {
  assert.match(helpOf('connector-stripe') as string, /sandbox.*sk_test_/u)
  assert.match(helpOf('connector-hubspot') as string, /developer test account/u)
  assert.match(helpOf('connector-email') as string, /throwaway mailbox/u)
  assert.match(helpOf('model-anthropic') as string, /Claude Console.*API keys/u)
})

// @obligation AC-403
void test('AC-403: the Notion, SharePoint and Google Drive READMEs say source-only tools are never live-callable through an agent grant', () => {
  const tools: Record<string, readonly string[]> = {
    'connector-notion': ['notion/query-database', 'notion/read-blocks', 'notion/search-pages'],
    'connector-sharepoint': ['sharepoint/list-changes', 'sharepoint/download-file'],
    'connector-google-drive': [
      'google-drive/list-files',
      'google-drive/download-file',
      'google-drive/export-file',
    ],
  }
  for (const [name, list] of Object.entries(tools)) {
    const text = read(`packages/${name}/README.md`)
    assert.match(text, /source-only tools/u, name)
    assert.match(text, /is not live-callable/u, name)
    assert.match(text, /TestAgentGrantOfASourceOnlyToolIsNotLiveCallable/u, name)
    for (const tool of list) assert.ok(text.includes(`\`${tool}\``), `${name} ${tool}`)
    assert.doesNotMatch(text, /an agent grant does not reach them live/u, name)
  }
})

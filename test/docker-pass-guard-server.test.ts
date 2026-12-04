import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProofs } from './go-proofs/runner.js'

// Docker pass fixes of the guard's server: the run search (P2-06), form webhooks (P5-03), the repeat key and the
// delivery address (P3-09), the console sign-in example (P3-07) and source-only connector tools (P5-10).

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

const server = 'internal/server/'
const connector = 'internal/connector/'

/** The tools the connector packages' source blocks name, as live_test.go lists them (the source-tool-live-proof seam). */
const SOURCE_ONLY: Readonly<Record<string, readonly string[]>> = {
  'google-drive': [
    'google-drive/download-file',
    'google-drive/export-file',
    'google-drive/list-files',
  ],
  notion: ['notion/query-database', 'notion/read-blocks', 'notion/search-pages'],
  sharepoint: ['sharepoint/download-file', 'sharepoint/list-changes'],
}

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-1001
  'AC-1001: a knowledge sync run is found by agent knowledge:<set>, the refusal names the prefix, and visible() still filters':
    [`${server}TestAC1001AKnowledgeSyncRunIsFoundByItsAgentNameAndStillOnlyByWhoMaySeeIt`],
  // @obligation AC-1002
  'AC-1002: Mollie and Twilio form webhooks reach the door through the full server, and every other form POST is still 415':
    [
      `${server}TestAC1002AMollieFormNoticeReachesTheDoorThroughTheFullServer`,
      `${server}TestAC1002ATwilioFormIsCheckedForItsSignatureBeforeItsBodyIsUsed`,
      `${server}TestAC1002OnlyAFormPostToOneWebhookIsLetPastTheJSONCheck`,
      `${server}TestAC1002AFormPostIsLetPastTheJSONCheckOnlyOnOneWebhookPath`,
    ],
  // @obligation AC-1003
  'AC-1003: the same Idempotency-Key and body to another Baori-Deliver-To address is 422, the same address replays':
    [
      `${server}TestAC1003TheSameIdempotencyKeyAndBodyToAnotherDeliveryAddressIs422`,
      'internal/door/TestAC1003ACallsRepeatDigestCoversTheDeliveryAddressItPicked',
    ],
  // @obligation AC-1004
  'AC-1004: the entries README console sign-in names environment and company and loads verbatim': [
    'internal/callers/TestAC1004TheEntriesReadmeConsoleSignInNamesEnvironmentAndCompanyAndLoads',
  ],
  // @obligation AC-1005
  'AC-1005: an agent step granted notion/read-blocks is not live-callable, in Callable and at its live check':
    [`${connector}TestAgentGrantOfASourceOnlyToolIsNotLiveCallable`],
  // @obligation AC-1006
  'AC-1006: the source-only tools of the connector manifests are the list the Go proof asserts': [
    `${connector}TestAC1006TheSourceOnlyToolsOfTheConnectorManifestsAreTheListTheReadmesQuote`,
  ],
})

// @obligation AC-1003
void test('AC-1003: the idempotency guide says the delivery address is part of the request', () => {
  const guide = read('docs/instructions/idempotency/README.md')
  assert.match(guide, /same body and another `Baori-Deliver-To` address/u)
  assert.match(guide, /TestAC1003TheSameIdempotencyKeyAndBodyToAnotherDeliveryAddressIs422/u)
})

// @obligation AC-1004
void test('AC-1004: the entries README says every console sign-in names environment and company', () => {
  const guide = read('docs/instructions/entries/README.md')
  assert.match(guide, /environment: env\('CONSOLE_ENVIRONMENT'\)/u)
  assert.match(guide, /company: env\('CONSOLE_COMPANY'\)/u)
  assert.match(guide, /Every console sign-in names the one `environment` and one `company`/u)
})

// @obligation AC-1006
void test('AC-1006: each source package README names every one of its source-only tools', () => {
  const proof = read('runtime/internal/connector/live_test.go')
  for (const [driver, tools] of Object.entries(SOURCE_ONLY)) {
    const readme = read(`packages/connector-${driver}/README.md`)
    for (const tool of tools) {
      assert.ok(proof.includes(`"${tool}"`), `live_test.go lists ${tool}`)
      assert.ok(readme.includes(`\`${tool}\``), `the ${driver} README names ${tool}`)
    }
  }
})

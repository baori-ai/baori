import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProofs } from './go-proofs/runner.js'

const goldens = join(
  dirname(fileURLToPath(import.meta.url)),
  '..',
  'runtime',
  'internal',
  'connector',
  'testdata',
)

interface Golden {
  tools: Record<string, { input: { required?: string[]; properties: Record<string, unknown> } }>
}

const accountFields: readonly (readonly [string, string])[] = [
  ['twilio', 'AccountSid'],
  ['whatsapp', 'phone_number_id'],
  ['s3', 'Bucket'],
]

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-1901
  'AC-1901: GET /api/runs and a filtered search both carry state and never status, with the same keys':
    ['internal/server/TestAC1901BothRunListShapesCarryStateAndNeverStatus'],
  // @obligation AC-1902
  'AC-1902: a run held by either hold path carries its reason, and a release clears it': [
    'internal/engine/control/TestAC1902AHeldRunCarriesItsReasonAndAReleaseClearsIt',
  ],
  // @obligation AC-1903
  'AC-1903: a guard started with --parent-pid stops when stdin closes or the parent is gone, and without the flag keeps running':
    [
      'cmd/guard/parentwatch/TestAC1903TheParentPidFlagIsTakenOutAndOnlyWhenGiven',
      'cmd/guard/parentwatch/TestAC1903AGuardWithAParentPidStopsWhenStandardInputClosesOrItsParentChanges',
      'cmd/guard/parentwatch/TestAC1903WithoutTheFlagAGuardKeepsRunningWithStandardInputClosed',
      'cmd/guard/TestAC1903TheServeUsageNamesTheParentPidFlag',
    ],
  // @obligation AC-1904
  'AC-1904: the Go checker takes the draft-07 Jira and Linear schemas, with definitions and tuple items':
    [
      'internal/schema/TestAC1904Draft07SchemaWithDefinitionsAndTupleItemsIsChecked',
      'internal/schema/TestAC1904ThePinnedJiraAndLinearSchemasCompileAndCheck',
    ],
  // @obligation AC-1906
  'AC-1906: the Twilio live proofs stay green on the goldens because withFixed fills the account': [
    'internal/connector/TestAC24ASMSIsAFormPostUnderTheConnectionsAccountWithTheKeyAsBasicAuth',
    'internal/connector/TestAC41AnotherAccountACallbackOrAWidenedSidIsRefusedBeforeAnyRequest',
  ],
})

// @obligation AC-1905
void test('AC-1905: the account field is not required in the goldens, and keeps its const and default', () => {
  for (const [name, field] of accountFields) {
    const held = JSON.parse(readFileSync(join(goldens, `${name}-tools.json`), 'utf8')) as Golden
    assert.notEqual(Object.keys(held.tools).length, 0, name)
    for (const [tool, built] of Object.entries(held.tools)) {
      assert.equal(
        built.input.required?.includes(field) ?? false,
        false,
        `${tool} requires ${field}`,
      )
      const account = built.input.properties[field] as { const?: string; default?: string }
      assert.equal(typeof account.const, 'string', `${tool} keeps its const`)
      assert.equal(account.default, account.const, `${tool} keeps its default`)
    }
  }
})

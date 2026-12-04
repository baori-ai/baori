import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { goProofs } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const telemetryGuide = readFileSync(join(root, 'docs/instructions/telemetry/README.md'), 'utf8')

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-1201
  'AC-1201: an answer pressed on the email confirm page is recorded on the real engine and store at revision 1':
    [
      'internal/mailconfirm/TestAC1201AnAnswerFromTheEmailPageIsRecordedOnTheRealEngineAndStore',
      'internal/engine/outbox/TestAC1201TheLinkCarriesTheRevisionOfTheValuesTheEmailShowed',
    ],
  // @obligation AC-1202
  'AC-1202: values changed after the link was sealed send the person to the console, and other refusals are logged':
    [
      'internal/mailconfirm/TestAC1202ValuesChangedAfterTheLinkWasSealedSendThePersonToTheConsole',
      'internal/mailconfirm/TestAC1202AnAnswerRefusedForAnotherReasonIsLogged',
    ],
  // @obligation AC-1203
  'AC-1203: GET /approve/style/tokens.css answers 200 text/css from the guard view folder': [
    'cmd/guard/framewire/TestAC1203TheConfirmPageServesTheTokenStylesheetFromTheViewFolder',
  ],
  // @obligation AC-1204
  'AC-1204: five traces queued for an unreachable collector are all dropped within the window, reason=unreachable':
    [
      'internal/telemetry/TestAC1204FiveTracesQueuedForAnUnreachableCollectorAreAllDroppedWithinTheWindow',
    ],
  // @obligation AC-1206
  'AC-1206: a Postgres or MySQL connection declared on 127.0.0.1 passes the fence at its host and port':
    [
      'internal/connections/TestAC1206ADatabaseDeclaredOnThisMachinesAddressPassesTheFenceAtItsHostAndPort',
      'internal/engine/grant/TestAC1206AC1207ALiveStepOnADatabaseAddressPassesOnlyForThatDatabase',
    ],
  // @obligation AC-1207
  'AC-1207: an http connection with an address, another address or another database port is still refused':
    [
      'internal/connections/TestAC1207EveryOtherPrivateDestinationIsStillRefused',
      'internal/engine/grant/TestAC1206AC1207ALiveStepOnADatabaseAddressPassesOnlyForThatDatabase',
    ],
})

// @obligation AC-1205
void test('AC-1205: the telemetry guide says where execute_tool spans come from and that transport errors are retried', () => {
  assert.match(telemetryGuide, /`execute_tool <tool>`: each connector tool call/)
  assert.match(telemetryGuide, /A tool the project wrote has none/)
  assert.match(telemetryGuide, /Transport errors, when no collector answers, are retried/)
  assert.match(telemetryGuide, /reason=unreachable/)
})

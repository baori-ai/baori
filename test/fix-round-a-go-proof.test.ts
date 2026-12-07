import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import { goProof } from './go-proofs/runner.js'

const root = join(import.meta.dirname, '..')
const connector = (name: string): string => `cmd/connector/${name}`
const guard = (name: string): string => `cmd/guard/${name}`
const apply = (name: string): string => `internal/egret/apply/${name}`
const serverid = (name: string): string => `internal/egret/serverid/${name}`
const settings = (name: string): string => `internal/egret/settings/${name}`
const admitted = (name: string): string => `internal/engine/admitted/${name}`
const engine = (name: string): string => `internal/engine/${name}`

interface Service {
  environment?: Record<string, string>
  volumes?: string[]
}

const services = (
  parse(readFileSync(join(root, 'docker/compose.yaml'), 'utf8')) as {
    services: Record<string, Service>
  }
).services

interface Mount {
  target: string
  readOnly: boolean
}

const mountOf = (service: Service | undefined, volume: string): Mount | undefined => {
  const line = (service?.volumes ?? []).find((one) => one.split(':')[0] === volume)
  if (line === undefined) return undefined
  const [, target = '', mode] = line.split(':')
  return { target, readOnly: mode === 'ro' }
}

// @obligation AC-91
void test('AC-91: the guard reads the applied folder read-only and never mounts the connector folder', () => {
  const guardService = services['connector-runtime']
  const connectorService = services.connector
  const guardEnv = guardService?.environment ?? {}
  const connectorEnv = connectorService?.environment ?? {}
  const applied = connectorEnv.BAORI_APPLIED_DIR
  assert.equal(applied, '/var/lib/connector-applied')
  assert.deepEqual(mountOf(connectorService, 'connector-applied'), {
    target: applied,
    readOnly: false,
  })
  assert.equal(guardEnv.BAORI_APPLIED_DIR, applied)
  assert.deepEqual(mountOf(guardService, 'connector-applied'), { target: applied, readOnly: true })
  assert.equal(mountOf(guardService, 'connector-state'), undefined)
  assert.ok(
    !(guardService?.volumes ?? []).some((line) => line.split(':')[1] === '/var/lib/connector'),
    'the guard mounts nothing at the connector folder',
  )
  assert.equal(guardEnv.BAORI_CONNECTOR_DIR, undefined)
  assert.equal(guardEnv.BAORI_CONNECTOR_STATE, undefined)
  const state = guardEnv.BAORI_GUARD_STATE_DIR
  assert.equal(state, '/var/lib/guard')
  assert.deepEqual(mountOf(guardService, 'guard-state'), { target: state, readOnly: false })
  assert.equal(mountOf(connectorService, 'guard-state'), undefined)
  assert.notEqual(state, applied)
  assert.equal(guardEnv.BAORI_ENVIRONMENT, connectorEnv.BAORI_ENVIRONMENT)
  const image = readFileSync(join(root, 'docker/runtime/Dockerfile'), 'utf8')
  assert.match(image, /install -d -o 2000 -g 2000 [^\n]*\/var\/lib\/connector-applied /)
  assert.match(image, /install -d -o 2000 -g 2000 [^\n]*\/var\/lib\/guard /)
  assert.doesNotMatch(image, /\/var\/lib\/connector[ \n]/)
  const connectorImage = readFileSync(join(root, 'docker/runtime/connector.Dockerfile'), 'utf8')
  assert.match(connectorImage, /--chown=2000:2000 \S+ \/var\/lib\/connector-applied\n/)
})

// @obligation AC-70
void test(
  'AC-70: a server with no origin takes a statement for its enrolled id and refuses another id',
  goProof(
    connector('TestAC70AServerWithNoOriginTakesAStatementForItsEnrolledIDAndRefusesAnotherID'),
  ),
)

// @obligation AC-70
void test(
  'AC-70: the pipeline takes a statement for its enrolled id and refuses another id',
  goProof(apply('TestAC70AStatementForTheEnrolledIDAppliesAndAnotherIDIsRefused')),
)

// @obligation AC-20
void test(
  'AC-20: an invalid name falls back to the host and a name with no origin gives no name',
  goProof(serverid('TestAC20AnInvalidNameFallsBackToTheHostAndNoOriginGivesNoName')),
)

// @obligation AC-91
void test(
  'AC-91: the connector refuses to start with no folder and writes applied settings to the applied folder',
  goProof(
    connector(
      'TestAC91TheConnectorRefusesToStartWithNoFolderAndWritesAppliedSettingsToTheAppliedFolder',
    ),
  ),
)

// @obligation AC-91
void test(
  'AC-91: a guard with no applied folder says the applied settings and daily limit are off',
  goProof(guard('TestAC91AGuardWithNoAppliedFolderSaysTheAppliedSettingsAndDailyLimitAreOff')),
)

// @obligation AC-90
void test(
  'AC-90: a signed location call creates and attaches through the mounted mux',
  goProof(connector('TestAC90ASignedLocationCallCreatesAndAttachesThroughTheMountedMux')),
)

// @obligation AC-90
void test(
  'AC-90: a signed compare and samples link opens through the served pages with a passkey',
  goProof(connector('TestAC90ASignedCompareAndSamplesLinkOpensThroughTheServedPagesWithAPasskey')),
)

// @obligation AC-13
void test(
  'AC-13: a run the control refuses at start never reaches AdmitPlan',
  goProof(admitted('TestAC13ARunTheControlRefusesAtStartNeverReachesAdmitPlan')),
)

// @obligation AC-13
void test(
  'AC-13: a run admitted but not recorded is given back',
  goProof(engine('TestAC13ARunAdmittedButNotRecordedIsGivenBack')),
)

// @obligation AC-13
void test(
  'AC-13: a guard with an applied folder gives back a run it could not record',
  goProof(guard('TestAC13AGuardWithAnAppliedFolderGivesBackARunItCouldNotRecord')),
)

// @obligation AC-13
void test(
  'AC-13: a run given back lets one more start across guards',
  goProof(settings('TestAC13ARunGivenBackLetsOneMoreStartAcrossGuards')),
)

// @obligation AC-13
void test(
  'AC-13: a count given back across midnight leaves the new day as it is',
  goProof(settings('TestAC13AGiveBackAcrossMidnightLeavesTheNewDayAsItIs')),
)

// @obligation AC-91
void test(
  'AC-91: giving back while another guard counts loses no count',
  goProof(settings('TestAC91GivingBackWhileAnotherGuardCountsLosesNoCount')),
)

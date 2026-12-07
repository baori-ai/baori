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

const mountOf = (service: Service | undefined, volume: string): string | undefined => {
  const line = (service?.volumes ?? []).find((one) => one.split(':')[0] === volume)
  if (line === undefined) return undefined
  const [, target, mode] = line.split(':')
  return mode === 'ro' ? undefined : target
}

// @obligation AC-91
void test('AC-91: the guard mounts the connector folder read-write and both name it alike', () => {
  const guardService = services['connector-runtime']
  const connectorService = services.connector
  const guardEnv = guardService?.environment ?? {}
  const connectorEnv = connectorService?.environment ?? {}
  const folder = connectorEnv.BAORI_CONNECTOR_DIR
  assert.equal(folder, '/var/lib/connector')
  assert.equal(mountOf(connectorService, 'connector-state'), folder)
  assert.equal(guardEnv.BAORI_CONNECTOR_DIR, folder)
  assert.equal(mountOf(guardService, 'connector-state'), folder)
  assert.equal(guardEnv.BAORI_ENVIRONMENT, connectorEnv.BAORI_ENVIRONMENT)
  const image = readFileSync(join(root, 'docker/runtime/Dockerfile'), 'utf8')
  assert.match(image, /install -d -o 2000 -g 2000 [^\n]*\/var\/lib\/connector/)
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
  'AC-91: the connector refuses to start with no folder and reads it as the guard does',
  goProof(
    connector('TestAC91TheConnectorRefusesToStartWithNoFolderAndReadsTheFolderAsTheGuardDoes'),
  ),
)

// @obligation AC-91
void test(
  'AC-91: a guard with no connector folder says the applied settings and daily limit are off',
  goProof(guard('TestAC91AGuardWithNoConnectorFolderSaysTheAppliedSettingsAndDailyLimitAreOff')),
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
  'AC-13: a guard with a connector folder gives back a run it could not record',
  goProof(guard('TestAC13AGuardWithAConnectorFolderGivesBackARunItCouldNotRecord')),
)

// @obligation AC-13
void test(
  'AC-13: a run given back lets one more start across guards',
  goProof(settings('TestAC13ARunGivenBackLetsOneMoreStartAcrossGuards')),
)

// @obligation AC-91
void test(
  'AC-91: giving back while another guard counts loses no count',
  goProof(settings('TestAC91GivingBackWhileAnotherGuardCountsLosesNoCount')),
)

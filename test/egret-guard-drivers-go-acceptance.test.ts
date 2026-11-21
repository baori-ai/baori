import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { GO_PROOF_LIMIT_MS, goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const callers = (name: string): string => `internal/callers/${name}`
const server = (name: string): string => `internal/server/${name}`
const engine = (name: string): string => `internal/engine/${name}`
const aws = (name: string): string => `internal/drivers/aws/${name}`
const emulator = 'internal/drivers/aws/emulator'
const emulatorFile = `runtime/${emulator}/emulator_dockerproofs_test.go`

const listed = (name: string): Promise<string> =>
  new Promise((resolve) => {
    const args = ['test', '-tags', 'dockerproofs', '-list', `^${name}$`, `./${emulator}`]
    execFile(
      'go',
      args,
      { cwd: join(root, 'runtime'), timeout: GO_PROOF_LIMIT_MS },
      (error, stdout, stderr) => {
        resolve(error === null ? stdout : `${error.message}\n${stderr}`)
      },
    )
  })

const dockerProof =
  (name: string): (() => Promise<void>) =>
  async () => {
    const source = readFileSync(join(root, emulatorFile), 'utf8')
    assert.ok(source.startsWith('//go:build dockerproofs\n'), `${emulatorFile} is not dockerproofs`)
    assert.match(source, new RegExp(`\\nfunc ${name}\\(t \\*testing\\.T\\) \\{`, 'u'))
    const script = readFileSync(join(root, 'scripts/dockerproofs.mjs'), 'utf8')
    assert.match(
      script,
      /\['test', '-race', '-tags', 'dockerproofs', '-count=1', .*'\.\/\.\.\.'\]/u,
    )
    const out = await listed(name)
    assert.match(out, new RegExp(`^${name}$`, 'mu'), `go test -list did not find ${name}:\n${out}`)
  }

// @obligation AC-28
void test(
  'AC-28: every route that changes secrets, deploys, deletes, approvers, cloud accounts or a person is wrapped by stepup.Require',
  goProof(
    'cmd/guard/TestTheConsoleSignInCarriesTheStepUpGate',
    'cmd/guard/framewire/TestSignInGatesEveryConsole',
    'internal/egret/TestAc28AbandonedEnrolmentStaysUntrusted',
    engine('TestALaterChangeNeedsTheEarlierApproverAgainBeforeTheWriteRuns'),
    server('guarded/TestEveryGuardTableRouteAsksAConsolePerson'),
    server('TestEveryGuardedRouteUsesTheGate'),
    server('TestAc28EveryChangingRouteIsGuardedOrReviewed'),
    server('TestMountedRoutesAreGuardedTheSameWay'),
    'internal/store/approval/TestAChangeInvalidatesEarlierApprovalsOnlyWhenItChangesSomething',
  ),
)

// @obligation AC-31
void test(
  'AC-31: each case of the brief 28 attack list has its own named test and is refused',
  goProof(
    callers('egret/TestAttackReplayedStatement'),
    callers('egret/TestAttackReplayedCode'),
    callers('egret/TestAttackExpiredStatement'),
    callers('egret/TestAttackOtherEnvironment'),
    callers('egret/TestAttackOtherCompany'),
    callers('egret/TestAttackHostileScriptReadingPaneContent'),
    callers('egret/TestAttackHostileScriptObtainingSession'),
    callers('egret/TestAttackAttemptStartedInAnotherBrowser'),
    callers('egret/TestAttackConfirmationReusedForAnotherAction'),
    callers('egret/TestAttackOldSignInAsFresh'),
    engine('TestANestedStepWithTheSameIdNeverTakesTheBindingFromTheRealWrite'),
    engine('TestABindingNeverCrossesASubAgentInEitherDirection'),
  ),
)

// @obligation AC-35
void test(
  'AC-35: a confirmation replayed through the back button or a second tab for a different action is refused',
  goProof(
    callers('stepup/TestConfirmationReplayFromAnotherTabRefused'),
    engine('TestAFailedAmbiguousApprovalRefusesEveryCandidateWrite'),
    server('TestGuardedRouteConfirmationReplayRefused'),
  ),
)

// @obligation AC-58
void test(
  'AC-58: the server driver schedules with in-process timers and its controls follow the B7 table',
  goProof('internal/drivers/server/TestServerDriverTimersAndControls'),
)

// @obligation AC-60
void test(
  'AC-60: migrations are additive and run before the new image takes traffic, and the older image still reads',
  goProof('internal/drivers/server/TestMigrateBeforeTrafficOlderImageReads'),
)

// @obligation AC-62
void test(
  'AC-62: baori deploy --target aws on the emulator is proven by a Docker proof that npm run test:dockerproofs builds and runs',
  dockerProof('TestDeployTargetAwsAcceptance13'),
)

// @obligation AC-63
void test(
  'AC-63: wakes firing from EventBridge Scheduler with the process stopped are proven by a Docker proof that npm run test:dockerproofs runs',
  dockerProof('TestB9aWakesFireWithProcessStopped'),
)

// @obligation AC-64
void test(
  'AC-64: the DynamoDB front desk passes store/conformance/frontdesk unchanged',
  goProof(aws('frontdesk/TestDynamoFrontDeskConformance')),
)

// @obligation AC-65
void test(
  'AC-65: an AWS call retries only throttling and 5xx with capped backoff and jitter, and a retried create makes no duplicate',
  goProof(aws('driver/TestRetryOnlyThrottlingAnd5xx')),
)

// @obligation AC-66
void test(
  'AC-66: a wake registered twice has one schedule named from the run and wake id, and a late firing is a no-op',
  goProof(aws('driver/TestScheduleNamesIdempotent')),
)

// @obligation AC-67
void test(
  'AC-67: a run whose resolved AWS endpoint is not local fails, so CI never reaches real AWS',
  goProof(aws('TestEndpointMustBeLocalInTests')),
)

// @obligation AC-68
void test(
  'AC-68: AttachEnvironment creates the Lambda with no VpcConfig, bucket, table, APIs, scheduler group and secret, all tagged',
  goProof(aws('driver/TestAttachEnvironmentCreatesTaggedResources')),
)

// @obligation AC-69
void test(
  'AC-69: the AWS driver passes drivertest: remove keeps data, estimates are labelled, unsigned or wrong-key images are refused',
  goProof(aws('driver/TestAwsDriverPassesDrivertest')),
)

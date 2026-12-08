// @obligation AC-25
// @obligation AC-66
// @obligation AC-70
// @obligation AC-71
// @obligation AC-75
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`

void test(
  'AC-25: a request signed by a Baori server is one ECDSA P-256 signature naming its key id and the suite',
  goProof(egret('TestAC25ARequestSignatureIsOneECDSALockNamingItsKeyAndSuite')),
)

void test(
  'AC-66: the Egret-module sites make keys, sign and fingerprint through the jobs with the same bytes',
  goProof(egret('TestAC66EgretSitesGoThroughTheJobs')),
)

void test(
  "AC-70: the Baori server's client to Egret is TLS 1.3 with the suite key exchange through the fence constructor",
  goProof(egret('TestAC70TheClientToEgretIsTLS13WithTheSuiteKeyExchange')),
)

void test(
  'AC-71: the suite is inside the signed request bytes and the enrolment proof',
  goProof(egret('TestAC71TheSuiteIsInsideTheSignedRequestAndTheEnrolmentProof')),
)

void test(
  'AC-75: the Go egret package verifies the shared signed-request vectors',
  goProof(egret('TestAC75GoVerifiesTheSignedRequestVectors')),
)

void test(
  'AC-75: the Go egret package verifies the shared enrolment vectors',
  goProof(egret('TestAC75GoVerifiesTheEnrolVectors')),
)

void test(
  'AC-75: the stand-in Egret refuses an enrolment vector whose suite is missing or below the floor',
  goProof('cmd/standinegret/TestAC75TheStandInRunsTheEnrolVectors'),
)

// @obligation AC-72
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const report = (name: string): string => `internal/cryptojob/report/${name}`

void test(
  'AC-72: the crypto report holds every field and is valid against the report schema',
  goProof(report('TestAC72TheReportHoldsEveryFieldAndIsValidAgainstTheSchema')),
)

void test(
  'AC-72: each job names its algorithm, vendor schemes show use, and spare reads no spare yet',
  goProof(report('TestAC72EachJobNamesItsAlgorithmAndVendorSchemesShowUse')),
)

void test(
  'AC-72: a connection with no agreement yet is not shown as what the suite wants',
  goProof(report('TestAC72AConnectionNotSeenYetIsNotShownAsWhatTheSuiteWants')),
)

void test(
  'AC-72: connections show the version and key exchange really agreed, TLS 1.2 as no post-quantum',
  goProof(report('TestAC72ConnectionsShowWhatWasReallyAgreed')),
)

void test(
  'AC-72: rotation state comes from the key store',
  goProof(report('TestAC72RotationStateComesFromTheKeyStore')),
)

void test(
  'AC-72: no key material appears in the report',
  goProof(report('TestAC72NoKeyMaterialAppearsInTheReport')),
)

void test(
  'AC-72: GET /api/crypto is read-only and writes nothing',
  goProof(report('TestAC72TheHandlerServesGETReadOnlyAndWritesNothing')),
)

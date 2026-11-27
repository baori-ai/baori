import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { GO_PROOF_LIMIT_MS, goProof } from './go-proofs/runner.js'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const egret = (name: string): string => `internal/egret/${name}`
const observe = (name: string): string => `internal/egret/observe/${name}`
const conformance = (name: string): string => `internal/egret/conformance/${name}`
const connector = (name: string): string => `cmd/connector/${name}`
const composeFile = 'runtime/cmd/connector/connector_compose_test.go'

const listed = (name: string): Promise<string> =>
  new Promise((resolve) => {
    const args = ['test', '-tags', 'dockerproofs', '-list', `^${name}$`, './cmd/connector']
    execFile(
      'go',
      args,
      { cwd: join(root, 'runtime'), timeout: GO_PROOF_LIMIT_MS },
      (error, stdout, stderr) => {
        resolve(error === null ? stdout : `${error.message}\n${stderr}`)
      },
    )
  })

/** A compose proof: it lives behind the dockerproofs tag, which npm run test:dockerproofs builds and runs. */
const composeProof =
  (...names: readonly string[]): (() => Promise<void>) =>
  async () => {
    const source = readFileSync(join(root, composeFile), 'utf8')
    assert.ok(source.startsWith('//go:build dockerproofs\n'), `${composeFile} is not dockerproofs`)
    for (const name of names) {
      assert.match(source, new RegExp(`\\nfunc ${name}\\(t \\*testing\\.T\\) \\{`, 'u'))
      const out = await listed(name)
      assert.match(
        out,
        new RegExp(`^${name}$`, 'mu'),
        `go test -list did not find ${name}:\n${out}`,
      )
    }
  }

// @obligation AC-41
// @obligation I4-a
void test(
  'AC-41: the compose connector enrols with the stand-in Egret and syncs on DSSE, runs the laptop road with no Egret and the production Go live, and records the Egret statement without changing what runs',
  composeProof('TestComposeLaptopRoadWithNoEgret', 'TestComposeProductionGoLive'),
)

// @obligation AC-42
// @obligation I4-a
void test(
  'AC-42: a compact JWS offered as each C9 document is refused with jws-refused and no other path runs',
  goProof(
    egret('TestJWSIsRefusedForEveryDocument'),
    connector('TestTheConnectorLinkFailuresAreRefused'),
  ),
)

// @obligation AC-43
void test(
  'AC-43: the egret packages verify C9 only through dsse.Verifier and read no payload before Verify returns',
  goProof(egret('TestOnlyDSSEVerifiesC9')),
)

// @obligation AC-44
void test(
  'AC-44: an envelope of one C9 type offered where another is expected is wrong-payload-type for every pair',
  goProof(egret('TestPayloadTypesAreNotInterchangeable')),
)

// @obligation AC-45
// @obligation I4-b
void test(
  'AC-45: the 60 second skew and the 1 hour and 5 minute lifetimes hold to the second',
  goProof(egret('TestFreshnessBoundaries')),
)

// @obligation AC-46
void test(
  'AC-46: a seen nonce is document-replay and leaves the store after expires_at plus 60 seconds',
  goProof(egret('TestNonceReplayAndExpiry')),
)

// @obligation AC-47
// @obligation I4-b
void test(
  'AC-47: sequences hold across a restart per enrolment, signer and document type, and reset on re-enrolment',
  goProof(egret('TestSequenceScopeAndReEnrolment'), egret('TestSequenceIsPerSigner')),
)

// @obligation AC-48
void test(
  'AC-48: a peer still sending JWS is refused with jws-refused, told to update, counted under Signature and never stalls silently',
  goProof(
    egret('TestOldPeerIsToldToUpdate'),
    egret('TestVerifySyncCallChecksTheServerKeyAndFreshness'),
    egret('TestUE14AReplyWithARemovedFieldIsRefused'),
    observe('TestJWSRefusedSyncCountsUnderSignature'),
  ),
)

// @obligation AC-52
void test(
  'AC-52: a newer signed trusted root sent on the road is accepted and persisted, and an expired root fails closed',
  goProof(egret('TestRootRefreshThroughTheRoad')),
)

// @obligation AC-54
void test(
  'AC-54: the Go runner gives every case of the C9 kit on DSSE its expected verdict, code and class',
  goProof(
    conformance('TestKitVerdicts'),
    conformance('TestRunnerRefusalClasses'),
    conformance('TestGoTypesMatchProtocolSchemas'),
  ),
)

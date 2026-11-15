import { laterProofs } from './batch-proofs-later.js'

/**
 * Each automated criterion of the L1 connector batch (Google Workspace, GitHub, email and
 * Postgres), with a file and the name of a test in it that proves it. AC-62 is proven by hand.
 */
export const batchProofs: Record<string, [string, string]> = {
  'AC-1': [
    'packages/connector-google-workspace/test/conformance.test.js',
    'AC-1: the connector suite passes on',
  ],
  'AC-2': [
    'packages/connector-google-workspace/test/package.test.js',
    'AC-2: the hosts are Gmail, Calendar and the',
  ],
  'AC-3': [
    'packages/connector-google-workspace/test/fake.test.js',
    'AC-3: each of the five tools answers on the',
  ],
  'AC-4': [
    'packages/baori/test/google-workspace-tools.test.ts',
    'AC-4: the Go live proofs run the five tools',
  ],
  'AC-5': [
    'packages/baori/test/google-workspace-tools.test.ts',
    'AC-5: the calendar fixture package is gone and',
  ],
  'AC-6': [
    'runtime/internal/engine/workspace_write_test.go',
    'TestAC6AReplyWaitsForItsBoundApprovalWhateverTheMailSaysAndIsSentOnceAsApproved',
  ],
  'AC-7': [
    'packages/connector-google-workspace/test/package.test.js',
    'AC-7: send-message refuses a line break in its',
  ],
  'AC-8': [
    'packages/connector-google-workspace/test/package.test.js',
    'AC-8: create-event invites every guest, says',
  ],
  'AC-9': [
    'packages/connector-google-workspace/test/package.test.js',
    'AC-9 AC-10: the sign-in is Google OAuth with',
  ],
  'AC-10': [
    'runtime/internal/connector/workspace_guard_test.go',
    'TestAC10WithdrawPostsTheRefreshTokenOnceFormEncodedToGooglesRevoke',
  ],
  'AC-11': [
    'runtime/internal/connector/vendorwire/vendorwire_test.go',
    'TestAC11OnlyGooglesRateLimitReasonsMakeA403ALimit',
  ],
  'AC-12': [
    'packages/baori/test/signin-child-env.test.ts',
    'AC-12: the sealed child sees none of the',
  ],
  'AC-13': [
    'test/connector-google-workspace-smoke.test.ts',
    'AC-13: the Google Workspace smoke skips with no',
  ],
  'AC-14': [
    'packages/connector-github/test/conformance.test.js',
    'AC-14: the connector suite passes on',
  ],
  'AC-15': [
    'packages/connector-github/test/package.test.js',
    'AC-15: the hosts are api.github.com and',
  ],
  'AC-16': [
    'packages/connector-github/test/fake.test.js',
    'AC-16: each of the five tools answers on the',
  ],
  'AC-17': [
    'packages/baori/test/github-tools.test.ts',
    'AC-17: a connection lists its repositories, and',
  ],
  'AC-18': [
    'runtime/internal/engine/github_write_test.go',
    'TestAC18ACommentOrIssueWaitsForItsBoundApprovalWhateverTheIssueSaysAndIsSentOnce',
  ],
  'AC-19': [
    'runtime/internal/signing/github_test.go',
    'TestAC19GitHubsDocumentedVectorAndEveryRecordedDeliveryVerify',
  ],
  'AC-20': [
    'runtime/internal/door/github_test.go',
    'TestAC20ARecordedSignedDeliveryStartsARunWithTheEventAndItsPayload',
  ],
  'AC-21': [
    'packages/baori/test/github-tools.test.ts',
    'AC-21 AC-26: the signing names github, its',
  ],
  'AC-22': [
    'packages/connector-github/test/package.test.js',
    'AC-22: the sign-in is GitHub OAuth with PKCE,',
  ],
  'AC-23': [
    'runtime/internal/connector/github_live_test.go',
    'TestAC23AReadWaitsAsGitHubStatesBeforeItsRetryAndAWriteIsNotRetried',
  ],
  'AC-24': [
    'runtime/internal/connector/github_live_test.go',
    'TestAC24NoClientSecretOrTokenReachesALogAnEventOrAnError',
  ],
  'AC-25': ['test/connector-github-smoke.test.ts', 'AC-25: the GitHub smoke skips with no'],
  'AC-26': [
    'packages/baori/test/github-tools.test.ts',
    'AC-26: the connector rule accepts the github',
  ],
  'AC-27': [
    'packages/connector-email/test/conformance.test.js',
    'AC-27: the connector suite passes on',
  ],
  'AC-28': [
    'packages/baori/test/connector-mail-build.test.ts',
    'AC-28, FR-28: a mail connection compiles to its',
  ],
  'AC-29': [
    'packages/baori/test/connector-mail-build.test.ts',
    'AC-29: a plaintext port, a tls setting that is',
  ],
  'AC-30': [
    'runtime/internal/connector/mail/mail_live_test.go',
    'TestAC30EveryConnectionWithoutCompletedVerifiedTLSIsRefusedBeforeAnyCredential',
  ],
  ...laterProofs,
}

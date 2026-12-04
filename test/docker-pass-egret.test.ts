import { goProofs } from './go-proofs/runner.js'

// Docker pass fixes of Egret: the gate pins a CI release's ref and event (A-13), and a try the trust policy refused
// is not a failed try but waits on a person, answered on the fix-it route (A-18).

/** The Go tests that prove each criterion, keyed by the criterion and what it proves; one go test run. */
goProofs({
  // @obligation AC-701
  'AC-701: a pull request run on the right workflow ref is refused identity-mismatch': [
    'internal/egret/gate/TestAC701APullRequestTriggerWithTheRightWorkflowRefIsRefused',
  ],
  // @obligation AC-702
  "AC-702: a push on the policy's named ref passes": [
    'internal/egret/gate/TestAC702APushOnThePolicysNamedRefPasses',
  ],
  // @obligation AC-703
  'AC-703: a try refused action-off-list or release-outside-policy leaves failed_tries as it is': [
    'internal/egret/apply/TestAC703APolicyRefusalIsNotAFailedTryAndWaitsOnAPerson',
  ],
  // @obligation AC-704
  'AC-704: the fix-it route answers waiting_on_person beside failed_tries': [
    'internal/egret/fixit/TestAC704AFixWaitingOnAPersonAnswersTheFlagBesideTheCount',
  ],
  // @obligation AC-704
  'AC-704: an unreadable wait is a 500, never a made-up answer': [
    'internal/egret/fixit/TestAC704AnUnreadableWaitIsAnErrorNotAnAnswer',
  ],
  // @obligation AC-704
  'AC-704: a newly signed trust policy naming the environment ends its wait on a person, the count kept':
    [
      'internal/egret/fixit/TestAC704ANewlySignedPolicyEndsTheWaitOnAPerson',
      'cmd/connector/TestAC704AnAppendedPolicyEndsTheFixLoopsWaitOnTheEnvironmentsItNames',
    ],
})

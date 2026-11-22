import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const learning = (name: string): string => `internal/learning/${name}`

// @obligation AC-53
void test(
  'AC-53: every surprise in a run becomes a signal of its kind, grouped into named issues',
  goProof(learning('signals/TestEverySurpriseBecomesASignal')),
)

// @obligation AC-54
void test(
  'AC-54: twice the median of the last four weeks is not an anomaly and a hair above it is',
  goProof(learning('signals/TestTwiceTheMedianIsTheBoundary')),
)

// @obligation AC-55
void test(
  'AC-55: the anomaly rule reads the four weekly rows and no run, step or event',
  goProof(learning('signals/TestTheAnomalyRuleReadsFourRows')),
)

// @obligation AC-56
void test(
  'AC-56: a scan stopped after three pages resumes from its cursor and never rereads a run',
  goProof(learning('signals/TestTheScanResumesFromItsCursor')),
)

// @obligation AC-57
void test(
  'AC-57: the budget share is a hard stop between pages and the partial row and cursor are kept',
  goProof(learning('signals/TestTheBudgetShareIsAHardStop')),
)

// @obligation AC-58
void test(
  'AC-58: 50 agents of 10,000 runs each are covered in pages of 100 inside the budget share',
  goProof(learning('signals/TestMomoCoversFiftyAgentsOfTenThousandRuns')),
)

// @obligation AC-59
void test(
  'AC-59: only runs that ended well are kept as good cases',
  goProof(learning('cases/TestOnlyRunsThatEndedWellAreKept')),
)

// @obligation AC-60
void test(
  'AC-60: a lesson that names a person or widens a permission, budget or threshold is refused before it exists',
  goProof(learning('lessons/TestNeverANameNeverWiden')),
)

// @obligation AC-61
void test(
  'AC-61: a canary name in a run reaches no lesson, ticket brief or weekly health report',
  goProof(learning('lessons/TestTheCanaryNameReachesNoOutput')),
)

// @obligation AC-62
void test(
  'AC-62: a refused lesson is never proposed again',
  goProof(learning('lessons/TestARefusedLessonIsNotProposedAgain')),
)

// @obligation AC-63
void test(
  'AC-63: no second proposal opens for a lesson whose proposal is still open',
  goProof(learning('lessons/TestNoSecondProposalForAnOpenLesson')),
)

// @obligation AC-64
void test(
  'AC-64: consolidation and cross-agent matching are code, one proposal per affected agent',
  goProof(
    learning('fleet/TestConsolidationRanksWhatSeveralAgentsFoundFirst'),
    learning('fleet/TestConsolidationAndMatchingAreCode'),
  ),
)

// @obligation AC-65
void test(
  'AC-65: the fleet review gives the top five from one query',
  goProof(
    learning('fleet/TestTheFleetReviewGivesTheTopFive'),
    learning('fleet/TestEveryKindOfProposalIsOffered'),
  ),
)

// @obligation AC-66
void test(
  'AC-66: the baori tools are offered to Momo only and every read is scoped to the calling tenant',
  goProof(
    learning('tools/TestOnlyMomoIsOfferedTheBaoriTools'),
    learning('tools/TestBaoriToolsAreMomosOnly'),
  ),
)

// @obligation AC-67
void test(
  'AC-67: once wired, runs.signals and lessons.propose go through the ordinary tool path',
  goProof('cmd/guard/phasehwire/TestMomoSignalsOnceWired'),
)

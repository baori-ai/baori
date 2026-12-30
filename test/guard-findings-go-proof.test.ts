import { test } from 'node:test'

import { goProof, optInProof } from './go-proofs/runner.js'

const approval = (name: string): string => `internal/store/approval/${name}`
const server = (name: string): string => `internal/server/${name}`
const connector = (name: string): string => `internal/connector/${name}`
const mcp = (name: string): string => `internal/mcp/${name}`
const deploy = (name: string): string => `cmd/deploy/${name}`

void test(
  'AC-18: an estimate checks the access and creates, attaches and deploys nothing',
  goProof(
    deploy('TestAC18AnEstimateCreatesAttachesAndDeploysNothing'),
    deploy('TestAC18AServerEstimateWritesNoState'),
  ),
)

void test(
  'AC-19: a refused value is written as JSON, whichever rule refuses it',
  goProof(approval('TestAC19ARefusedValueIsWrittenAsTheJSONThePersonSent')),
)

void test(
  'AC-19: an input refusal starts with the sentence the documents give',
  goProof(server('TestAC19AnInputRefusalReadsAsTheDocumentsSay')),
)

void test(
  'AC-20: a 403 that names a missing scope or a forbidden record states that cause, not the credentials',
  goProof(connector('TestAC20A403NamingAScopeOrARecordStatesThatCauseAndNotTheCredentials')),
)

void test(
  'AC-21: a run past the wait cap is followed by polling alone to its output (acceptance test 15)',
  goProof(server('TestAC21ASlowRunIsFollowedByPollingAloneToItsOutput')),
)

void test(
  'AC-22: a task keeps the times of its run and is forgotten at its ttl, the run untouched',
  goProof(
    mcp('TestAC22ATaskKeepsItsTimesAndIsForgottenAtItsTTL'),
    server('TestAC22AnOutlivedTaskLeavesItsRunUntouched'),
  ),
)

void test(
  'AC-23: a page a knowledge set never held is not reported deleted',
  goProof('internal/knowledge/TestAC23APageTheSetNeverHeldIsNotReportedDeleted'),
)

void test(
  'AC-24: every store finds a run by its agent as soon as it is created',
  optInProof(
    'internal/store/memory/TestStoreConformanceOnTheMemoryStore',
    'internal/store/embedded/TestAC1StoreConformanceOnTheEmbeddedStore',
    'internal/store/sqlstore/TestAC1TheSharedSQLStorePassesTheStoreSuite',
    'internal/store/postgres/TestAC1AC22StoreConformanceOnPostgres',
  ),
)

void test(
  'AC-25: a run list answers UTC with and without a filter',
  goProof(server('TestAC25EveryRunListAnswersUTC')),
)

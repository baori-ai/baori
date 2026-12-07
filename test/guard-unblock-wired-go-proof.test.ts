// @obligation AC-91
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const guard = (name: string): string => `cmd/guard/${name}`
const standIn = (name: string): string => `cmd/standinegret/${name}`
const settings = (name: string): string => `internal/egret/settings/${name}`

void test(
  'AC-91: through guard serve a new run takes the applied config and a running run keeps its own',
  goProof(guard('TestAC91ThroughServeANewRunTakesTheAppliedConfigAndARunningRunKeepsItsOwn')),
)

void test(
  'AC-91: through guard serve a closed licence refuses a store agent and stops its running run',
  goProof(guard('TestAC91ThroughServeAClosedLicenceRefusesAStoreAgentAndStopsItsRunningRun')),
)

void test(
  "AC-91: through guard serve a customer's own agent never reads a licence",
  goProof(guard('TestAC91ThroughServeACustomersOwnAgentNeverReadsALicence')),
)

void test(
  'AC-91: through guard serve runs.max_per_day refuses the next run of the day across a restart',
  goProof(guard('TestAC91ThroughServeRunsMaxPerDayRefusesTheNextRunOfTheDayAcrossARestart')),
)

void test(
  'AC-91: the data API store reads the run database settings',
  goProof(guard('TestAC91TheDataAPIStoreReadsTheRunDatabaseSettings')),
)

void test(
  'AC-91: a data API store with no run database names both places to set it',
  goProof(guard('TestAC91ADataAPIStoreWithNoRunDatabaseNamesBothPlacesToSetIt')),
)

void test(
  'AC-91: the stand-in Egret takes the server identity on enrol and refuses a bad one',
  goProof(standIn('TestAC91TheStandInTakesTheServerIdentityOnEnrolAndRefusesABadOne')),
)

void test(
  'AC-91: the stand-in Egret serves licences on each sync reply exactly as set',
  goProof(standIn('TestAC91TheStandInServesLicencesOnEachSyncReplyExactlyAsSet')),
)

void test(
  'AC-91: two guards sharing one connector folder never admit more than the most runs per day',
  goProof(settings('TestAC91TwoGuardsSharingOneFolderNeverAdmitMoreThanTheMostPerDay')),
)

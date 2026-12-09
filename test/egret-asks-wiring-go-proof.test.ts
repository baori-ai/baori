// @obligation AC-29
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const connector = (name: string): string => `cmd/connector/${name}`
const bootstrap = (name: string): string => `cmd/bootstrap/${name}`
const location = (name: string): string => `internal/egret/location/${name}`
const audit = (name: string): string => `internal/egret/auditfeed/${name}`

void test(
  'AC-29: the served connector reports through the audit sink it was wired with',
  goProof(connector('TestAC29TheServedConnectorReportsThroughTheAuditSinkItWasWiredWith')),
)

void test(
  'AC-29: the settings migrations run as the connector starts',
  goProof(connector('TestAC29TheSettingsMigrationsRunAsTheConnectorStarts')),
)

void test(
  'AC-29: the location gate assumes the customer role and mounts the deploy route',
  goProof(connector('TestAC29TheLocationGateAssumesTheCustomersRoleAndMountsTheDeployRoute')),
)

void test(
  'AC-29: the observer lists the refused releases and the guard approvals',
  goProof(connector('TestAC29TheObserverListsTheRefusedReleasesAndTheGuardsApprovals')),
)

void test(
  'AC-29: the role driver assumes the role per call and the gates keep one per environment',
  goProof(
    location('TestAC29RoleDriverBuildsEachCallOverTheAssumedRoleAndGatesKeepOnePerEnvironment'),
  ),
)

void test(
  'AC-29: start builds the audit feed over the migrated settings database',
  goProof(audit('TestAC29StartBuildsTheFeedOverTheMigratedSettingsDatabase')),
)

void test(
  'AC-29: a job wake checks the console and worker port before anything starts',
  goProof(bootstrap('TestAC29AJobWakeChecksTheConsoleAndWorkerPortBeforeAnythingStarts')),
)

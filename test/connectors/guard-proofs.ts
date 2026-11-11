/**
 * Which Go tests prove which acceptance criterion of the connector change, as package/TestName. paqad's ac-test-mapping
 * gate reads titles in .test.ts files and never scans _test.go, so connector-guard-acceptance.test.ts runs these by name.
 */
const engine = 'internal/engine/'
const grant = 'internal/engine/grant/'

export const connectorProofs: Record<string, string[]> = {
  'AC-20': [
    `${grant}TestAc20AConnectorToolRunsLiveOnlyAsTheBuildCompiledIt`,
    `${engine}TestAc20TheLiveGuardRefusesAConnectorToolBeforeAnythingLeaves`,
  ],
}

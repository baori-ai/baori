/** The suite that holds the batch's own acceptance tests. */
const suite = 'test/connector-batch-acceptance.test.ts'

/** The criteria from AC-31 on, with a file and the name of a test in it that proves each. */
export const laterProofs: Record<string, [string, string]> = {
  'AC-31': [
    'packages/baori/test/connector-mail-build.test.ts',
    'AC-31: the Go live proofs run the three mail',
  ],
  'AC-32': [
    'runtime/internal/connector/mail/mail_live_test.go',
    'TestAC32SendMailSendsTheComposedMessageOnceFromTheConnectionsFixedAddress',
  ],
  'AC-33': [
    'runtime/internal/connector/mail/mail_live_test.go',
    'TestAC33ALostAnswerAfterDataIsUnknownAndNeverSentAgain',
  ],
  'AC-34': [
    'runtime/internal/connections/tlsdial_test.go',
    'TestAC34AMailConnectionDialsOnlyItsDeclaredHostAndPortsWithTLSComplete',
  ],
  'AC-35': [
    'runtime/internal/connector/mail/mail_live_test.go',
    'TestAC35AnIMAPLiteralOverTheLargestAnswerIsRefused',
  ],
  'AC-36': [
    'runtime/internal/connector/mail/mail_live_test.go',
    'TestAC36TheUsernameAndPasswordAppearInNoAnswerErrorOrLog',
  ],
  'AC-37': ['test/lead-follow-up-play.test.ts', 'AC-37: the approved follow-up is sent once'],
  'AC-38': ['test/connector-email-smoke.test.ts', 'AC-38: the email smoke skips with no'],
  'AC-39': [
    'packages/baori/test/connector-statements-build.test.ts',
    'AC-39: the suite calls a statements package',
  ],
  'AC-40': [
    'packages/baori/test/connector-statements-build.test.ts',
    'AC-40: each statement becomes',
  ],
  'AC-41': [
    'packages/baori/test/connector-statements-build.test.ts',
    'AC-41: a statement with no row, size or time',
  ],
  'AC-42': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC42SQLSTATE25006IsTheNamedMislabelledStatementRefusal',
  ],
  'AC-43': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC43AValueOfTheWrongDeclaredTypeIsRefusedBeforeAnyQuery',
  ],
  'AC-44': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC44ExactlyMaxRowsAnswersAndOneMoreRowOrAWideRowIsRefusedWhole',
  ],
  'AC-45': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC45AReadIssuesBeginReadOnlyAndSetLocalLimitsBeforeItsQueryBindsItsValuesAndAlwaysRollsBack',
  ],
  'AC-46': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC46AResultCarryingAnUndeclaredColumnIsRefused',
  ],
  'AC-47': [
    'runtime/internal/engine/postgres_write_test.go',
    'TestAC47AWriteStatementRunsOnlyAfterItsBoundApprovalWhateverTheRowSaysAndOnce',
  ],
  'AC-48': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC48AWriteWhoseCommitAnswerIsLostIsUnknownAndNotStated',
  ],
  'AC-49': [
    'packages/baori/test/connector-postgres-driver.test.ts',
    'AC-49: one project holds the store postgres',
  ],
  'AC-50': [
    'runtime/internal/connections/dbdial_test.go',
    'TestAC50APostgresConnectionDialsItsDeclaredPrivateOrLocalHostAndPortOnly',
  ],
  'AC-51': [
    'packages/baori/test/connector-statements-build.test.ts',
    'AC-51: on fakes a statement answers its example',
  ],
  'AC-52': [
    'runtime/internal/connector/statements/executor_offline_test.go',
    'TestAC52TheUrlAndPasswordAreInNoErrorOrAnswer',
  ],
  'AC-53': ['test/connector-batch-go-acceptance.test.ts', 'AC-53: with no database address the'],
  'AC-54': ['test/connector-postgres-smoke.test.ts', 'AC-54: the Postgres smoke skips with no'],
  'AC-55': [suite, 'AC-55: every criterion of the connector batch names a test that exists'],
  'AC-56': [suite, 'AC-56: doctor lists every connection of both examples with its dot'],
  'AC-57': [suite, 'AC-57: build, test, test:go with -race at the coverage floor'],
  'AC-58': [suite, 'AC-58: every earlier suite this change edits is logged under NFR-4'],
  'AC-59': [suite, 'AC-59: the files this change touches hold no code comment'],
  'AC-60': [suite, 'AC-60: the L1 row names the eight first-party connectors'],
  'AC-61': [suite, 'AC-61: each package has its api, business and technical pages'],
}

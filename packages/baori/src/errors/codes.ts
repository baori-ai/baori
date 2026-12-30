import { approverCodes } from './config/approvers.js'
import { configCodes } from './config/codes.js'
import { signInCodes } from './config/signin.js'
import { storeCodes } from './config/store.js'
import { webhookCodes } from './config/webhooks.js'
import { connectorCodes } from './connectors/codes.js'
import { deployCodes } from './deploy/deploy-errors.js'
import { keyCodes } from './keys.js'
import { memoryCodes } from './memory/codes.js'
import { storyCodes } from './story/story-errors.js'
import { planCodes, workerCodes } from './worker.js'
import { brainCodes } from '../brain/errors.js'
import { learningCodes } from '../learning/errors.js'
import { laptopCodes } from '../release/release-errors.js'
import { usageCodes } from '../usage/errors.js'
import { programCodes } from './programs/codes.js'

/** The catalog entries that loading the project and an agent and building its plan raise. */
export const declarationCodes = [
  'missing-input',
  'ambiguous-input',
  'type-mismatch',
  'later-key',
  'sibling-read',
  'unknown-key',
  'mapping-field-unknown',
  'mapping-field-missing',
  'unique-field',
  'duplicate-key',
  'duplicate-id',
  'reserved-key',
  'two-waits',
  'approval-without-write',
  'approval-after-write',
  'misplaced-modifier',
  'loop-value-at-build',
  'loop-list-not-list',
  'research-bad-caps',
  'loop-key-clash',
  'missing-condition',
  'unreadable-condition',
  'unknown-target',
  'missing-property',
  'invalid-schema',
  'undeclared',
  'write-without-access',
  'access-narrowed',
  'manifest-widens',
  'no-approvers',
  'no-channel',
  'not-a-step',
  'not-an-agent',
  'module-failed',
  'connection-hosts',
  'service-mismatch',
  'no-data-class',
  'sub-agent-wider',
  'sub-agent-fallback',
  'within-not-slow',
  'check-back-not-slow',
  'check-back-too-short',
  'missing-manifest',
  'invalid-manifest',
  'no-app-folder',
  'tool-clash',
  'agent-clash',
  'misplaced-agent',
  'reserved-module',
  'missing-class-file',
  'impure-mapping',
  'denied',
] as const

/** The catalog entries that fakes, the commands and entries raise. */
const commandCodes = [
  'fake-nameless-class',
  'fake-function-from-test',
  'fake-after-worker-start',
  'bad-command',
  'bad-flag',
  'bad-port',
  'no-agents',
  'plans-folder-link',
  'bad-samples',
  'dev-part-died',
  'rebuild-kept',
  'explain-no-plan',
  'explain-unknown-agent',
  'explain-bad-plan',
  'model-bundled',
  'image-unsigned',
  'bad-number-flag',
  'entry-later-kind',
  'entry-bad-way',
  'entry-bad-schedule',
  'entry-bad-rate-limit',
  'entry-bad-group',
  'entry-open-without-public',
  'entry-public-rate-limit',
  'entries-folder-missing',
  'entries-file-failed',
  'entry-unknown-agent',
  'entry-sync-ungranted',
  'invalid-entries',
  'entry-undeclared-kind',
  'entry-duplicate-path',
  'entry-reserved-path',
  'entry-schedule-input',
  'entry-open-route-target',
] as const

/** Every entry of the framework error catalog, one per sentence. */
export const catalogCodes: readonly [
  ...typeof declarationCodes,
  ...typeof planCodes,
  ...typeof storyCodes,
  ...typeof workerCodes,
  ...typeof commandCodes,
  ...typeof programCodes,
  ...typeof webhookCodes,
  ...typeof configCodes,
  ...typeof connectorCodes,
  ...typeof memoryCodes,
  ...typeof approverCodes,
  ...typeof storeCodes,
  ...typeof signInCodes,
  ...typeof keyCodes,
  ...typeof deployCodes,
  ...typeof usageCodes,
  ...typeof learningCodes,
  ...typeof brainCodes,
  ...typeof laptopCodes,
] = [
  ...declarationCodes,
  ...planCodes,
  ...storyCodes,
  ...workerCodes,
  ...commandCodes,
  ...programCodes,
  ...webhookCodes,
  ...configCodes,
  ...connectorCodes,
  ...memoryCodes,
  ...approverCodes,
  ...storeCodes,
  ...signInCodes,
  ...keyCodes,
  ...deployCodes,
  ...usageCodes,
  ...learningCodes,
  ...brainCodes,
  ...laptopCodes,
] as const

export type CatalogCode = (typeof catalogCodes)[number]

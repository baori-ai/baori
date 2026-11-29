import { declarationCodes, type CatalogCode } from '../../errors/codes.js'
import { connectorCodes } from '../../errors/connectors/codes.js'
import { memoryCodes } from '../../errors/memory/codes.js'

/**
 * The catalog codes the compile child can honestly answer: what loading the project and the agent,
 * evaluating its slots and building its plan raise. Any other code in its answer is forged.
 */
export const honestChildCodes: ReadonlySet<CatalogCode> = new Set<CatalogCode>([
  ...declarationCodes,
  'misplaced-fakes',
  'connection-not-granted',
  'connection-undeclared',
  'connection-call',
  'connection-unreachable',
  'model-undeclared-id',
  'model-connection',
  'embedding-undeclared',
  'shaping-unknown-list',
  'prompt-missing',
  'model-mode-breaks-live',
  'model-mode-batch-not-built',
  'config-bad-park-threshold',
  'env-outside-config',
  'env-bad-key',
  'wait-for-bad-within',
  'wait-for-within-short',
  'wait-for-within-long',
  ...connectorCodes,
  ...memoryCodes,
])

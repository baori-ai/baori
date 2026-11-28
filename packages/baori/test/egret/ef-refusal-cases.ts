import type { CatalogCode } from '../../src/index.js'
import {
  badDeliveries,
  badDeliveryName,
  badDeliveryUrl,
  deliveryCredentials,
  deliverySecretValue,
  duplicateDelivery,
  reservedDeliverySecret,
  sharedDeliverySecret,
} from '../../src/errors/config/deliveries.js'
import {
  deployPinMismatch,
  deployPrerequisite,
  imageHoldsFields,
  imageHoldsLink,
} from '../../src/errors/deploy/deploy-errors.js'
import { releaseCiProduction, releaseCiPrompt } from '../../src/release/release-errors.js'
import { serverRefusal, serverRefusalCodes } from '../../src/seams/server-refusals.js'

const raises = (build: () => Error) => async (): Promise<void> => {
  await Promise.resolve()
  throw build()
}

/** The catalog cases of the server refusals, the runtime pin, the CI release (FR-5), deliveries and the agent image. */
export const efRefusalCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  ...serverRefusalCodes.map(
    (code) => [code, `a server refusal ${code}`, raises(() => serverRefusal(code))] as const,
  ),
  ['deploy-pin-mismatch', 'a runtime that is not the pinned one', raises(deployPinMismatch)],
  ['release-ci-production', 'a CI release to production', raises(releaseCiProduction)],
  ['release-ci-prompt', 'a CI release that would ask a question', raises(releaseCiPrompt)],
  [
    'delivery-bad-block',
    'a deliveries block that is not an object',
    raises(() => badDeliveries('it is a list')),
  ],
  [
    'delivery-bad-name',
    'a delivery address name with capitals',
    raises(() => badDeliveryName('Hooks')),
  ],
  [
    'delivery-bad-url',
    'a delivery url over http',
    raises(() => badDeliveryUrl('hooks', 'it is http')),
  ],
  [
    'delivery-url-credentials',
    'a delivery url with a password',
    raises(() => deliveryCredentials('hooks')),
  ],
  [
    'delivery-secret-value',
    'a delivery secret given as a value',
    raises(() => deliverySecretValue('hooks')),
  ],
  [
    'delivery-duplicate',
    'two delivery addresses with one url',
    raises(() => duplicateDelivery('a', 'b')),
  ],
  [
    'delivery-secret-reserved',
    'a BAORI_ delivery secret',
    raises(() => reservedDeliverySecret('hooks')),
  ],
  [
    'delivery-secret-shared',
    'two addresses sharing a secret',
    raises(() => sharedDeliverySecret('a', 'b')),
  ],
  [
    'deploy-prerequisite',
    'baori deploy --target aws without docker',
    raises(() => deployPrerequisite('docker', 'Install Docker.')),
  ],
  [
    'deploy-image-fields',
    'a store.json with a password field',
    raises(() => imageHoldsFields('.baori/store.json', ['top level password'])),
  ],
  [
    'deploy-image-link',
    'a symbolic link under .baori',
    raises(() => imageHoldsLink('.baori/plans/x.json')),
  ],
]

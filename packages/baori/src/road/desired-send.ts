/** The path and the body of a desired state on the runtime road. */
import type { DesiredSend } from '../seams/road.js'

const base64 = (bytes: Uint8Array): string => Buffer.from(bytes).toString('base64')

/** The path of one environment's route on a connected server. */
export const environmentPath = (environment: string, tail: string): string =>
  `/_baori/v1/environments/${environment}/${tail}`

/** Where a desired state goes: the server's own environment, or that environment of a location gate. */
export const desiredPath = (environment: string, location: string | undefined): string =>
  location === undefined
    ? environmentPath(environment, 'desired')
    : `/_baori/v1/locations/${location}/environments/${environment}/desired`

/** The desired upload: the signed state with the bundles it needs, each as base64. */
export const desiredBody = (send: DesiredSend): string =>
  JSON.stringify({
    desired: JSON.parse(Buffer.from(send.desired).toString('utf8')) as unknown,
    release_bundle: base64(send.releaseBundle),
    ...(send.approvalBundle === undefined ? {} : { approval_bundle: base64(send.approvalBundle) }),
    ...(send.desiredBundle === undefined ? {} : { desired_bundle: base64(send.desiredBundle) }),
  })

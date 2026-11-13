import type { ConnectorMetadata } from '@baori/contract'

export type { ConnectorMetadata } from '@baori/contract'

/** The Google Drive connector's metadata, the `baori` block of this package's package.json, read as data. */
export declare const connector: ConnectorMetadata

/** What a sign-in address is made from: the project's own OAuth client id, its redirect address and a state value. */
export interface SignInRequest {
  readonly clientId: string
  readonly redirectUri: string
  readonly state: string
}

/**
 * The address a person opens once to sign in to Google Drive for a connection: the OAuth web-server flow asking for
 * the package's one scope, drive.file, with offline access so Google gives the refresh token the guard alone keeps.
 */
export declare function signInAddress(request: SignInRequest): string

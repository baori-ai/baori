import type { RunLogReply } from './logs.js'

/**
 * The runtime road seam (FR-18): what the laptop sends to a connected Egret server. Slice C implements RoadClient in
 * src/road, slice H reads it for the MCP. A change here goes through the lead as a spec change.
 */

/** The server a project is connected to, kept in serverRecordPath (HT-8). */
export interface ServerRecord {
  readonly origin: string
  readonly policyDigest: string
  readonly recordedAt: string
  /** The server's id from its baori-server header: the fingerprint the connector prints, 64 hex characters. */
  readonly server?: string
}

/** What a server's refusal or acceptance looks like to a person: the status, the server's code and its sentence. */
export interface RoadAnswer {
  readonly status: number
  readonly code?: string
  readonly sentence: string
}

/** The desired state with its release bundle and, when one was made, the approval statement bundle. */
export interface DesiredSend {
  readonly desired: Uint8Array
  readonly releaseBundle: Uint8Array
  readonly approvalBundle?: Uint8Array
}

/** One release the server has approved for an environment. */
export interface ApprovedRelease {
  readonly releaseDigest: string
  readonly approvedAt: string
  readonly serving: boolean
  /** When the release was pulled from the server; a pulled release never serves again (FR-14). */
  readonly pulledAt?: string
  /** The digest of the signed pull request that pulled it. */
  readonly pullRequestDigest?: string
}

/**
 * What a signed rollback request says besides its target: the release serving when the person signed and the time it
 * stops working, at most 300 seconds after issued_at (the server allows 5 seconds of skew).
 */
export interface RollbackBinding {
  readonly servingReleaseDigest: string
  readonly issuedAt: string
  readonly expiresAt: string
}

export interface RoadClient {
  putSource(sourceDigest: string, archive: Uint8Array): Promise<RoadAnswer>
  putDesired(environment: string, send: DesiredSend): Promise<RoadAnswer>
  /** Offers the trusted root the laptop holds; the server takes it only when its own serial is lower (ruling 3). */
  putTrustedRoot(digest: string, root: Uint8Array): Promise<RoadAnswer>
  putPeople(digest: string, bundle: Uint8Array): Promise<RoadAnswer>
  putRollback(environment: string, bundle: Uint8Array): Promise<RoadAnswer>
  /** Asks the server to pull a release, from PUT /_baori/v1/releases/{digest}/pull; the bundle is a signed pull request. */
  putPull(releaseDigest: string, bundle: Uint8Array): Promise<RoadAnswer>
  /** Reads the run log, from POST /_baori/v1/environments/{environment}/run-log; the bundle is a signed read. */
  readRunLog(environment: string, bundle: Uint8Array): Promise<RunLogReply>
  approvedReleases(environment: string): Promise<readonly ApprovedRelease[]>
  fixItCount(environment: string): Promise<number>
}

export type RoadClientFor = (server: ServerRecord, fetch: typeof globalThis.fetch) => RoadClient

/** Where the connected server is recorded, under the project root. Written 0600 and never committed. */
export const serverRecordPath = '.baori/local/connected-server.json'

/** The payload type of a signed pull request, the body of putPull. */
export const pullRequestType = 'application/vnd.baori.pull-request.v1+json'

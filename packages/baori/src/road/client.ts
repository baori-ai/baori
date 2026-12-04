/**
 * The road client (FR-18): what the laptop sends to a connected server. It reuses the address rules of policy:send
 * (https only, a loopback address may use http, never an Eliyce, Egret or Baori host), never follows a redirect, and
 * waits 30 seconds at most. It posts to the recorded origin and to no other host.
 */
import { roadError } from '../errors/road/road.js'
import { runtimeOrigin } from '../cli/policy/send-address.js'
import type {
  DesiredSend,
  RoadAnswer,
  RoadClient,
  RoadClientFor,
  ServerRecord,
} from '../seams/road.js'
import { answerFrom, jsonOf, refusalOf, releasesIn } from './answer.js'
import { marked, runLogOf } from './reads.js'

const waitMs = 30_000
const bundleType = 'application/vnd.dev.sigstore.bundle.v0.3+json'
const desiredType = 'application/vnd.baori.desired-upload.v1+json'
const rootType = 'application/vnd.dev.sigstore.trustedroot+json;version=0.1'
/** The header on which a server says which trust policy it holds. */
export const policyDigestHeader = 'baori-policy-digest'
/** The header on which a server names itself: its fingerprint id, which a desired state names. */
export const serverHeader = 'baori-server'

/** A client that can also hand the signed release bundle along with the source, as the source route requires. */
export interface SourceSending extends RoadClient {
  putSource(
    sourceDigest: string,
    archive: Uint8Array,
    releaseBundle?: Uint8Array,
  ): Promise<RoadAnswer>
}

const base64 = (bytes: Uint8Array): string => Buffer.from(bytes).toString('base64')

const isTimeout = (error: unknown): boolean =>
  error instanceof Error && (error.name === 'TimeoutError' || error.name === 'AbortError')

const isRedirect = (error: unknown): boolean => {
  if (!(error instanceof Error)) return false
  const cause = error.cause instanceof Error ? error.cause.message : ''
  return /redirect/iu.test(`${error.message} ${cause}`)
}

/** The plain refusal of a request that got no answer. */
function failure(error: unknown, origin: string): Error {
  if (isTimeout(error)) return roadError('road-timeout')
  if (isRedirect(error)) return roadError('road-redirect')
  return roadError(
    'road-refused',
    `Nothing answered at ${origin}. Check the address and that the server is up.`,
  )
}

/** One request: where it goes, what it carries and what it says it is. */
interface Request {
  readonly method: 'GET' | 'PUT' | 'POST'
  readonly path: string
  readonly headers?: Record<string, string>
  readonly body?: Uint8Array | string
}

/** Sends one request to the recorded origin and gives the reply, or the plain refusal of a road that failed. */
function carrier(
  origin: string,
  server: ServerRecord,
  fetchWith: typeof globalThis.fetch,
): (request: Request) => Promise<Response> {
  return async ({ method, path, headers, body }) => {
    let response: Response
    try {
      response = await fetchWith(`${origin}${path}`, {
        method,
        headers: headers ?? {},
        ...(body === undefined
          ? {}
          : { body: typeof body === 'string' ? body : new Uint8Array(body) }),
        redirect: 'error',
        signal: AbortSignal.timeout(waitMs),
      })
    } catch (error) {
      throw failure(error, origin)
    }
    if (response.status >= 300 && response.status < 400) throw roadError('road-redirect')
    const held = response.headers.get(policyDigestHeader)
    if (held !== null && held !== server.policyDigest) throw roadError('road-policy-mismatch')
    return response
  }
}

const environmentPath = (environment: string, tail: string): string =>
  `/_baori/v1/environments/${environment}/${tail}`

const desiredBody = (send: DesiredSend): string =>
  JSON.stringify({
    desired: JSON.parse(Buffer.from(send.desired).toString('utf8')) as unknown,
    release_bundle: base64(send.releaseBundle),
    ...(send.approvalBundle === undefined ? {} : { approval_bundle: base64(send.approvalBundle) }),
    ...(send.desiredBundle === undefined ? {} : { desired_bundle: base64(send.desiredBundle) }),
  })

const isCount = (value: unknown): value is number =>
  Number.isSafeInteger(value) && Number(value) >= 0
const unreadable = 'The server answered the fix-it count in a shape Baori cannot read.'

/** The fix-it answer, read strictly: both fields as the route always sends them, or a refusal (A-17, A-18). */
function fixItIn(body: unknown): Awaited<ReturnType<RoadClient['fixIt']>> {
  const held = Object(body) as Record<string, unknown>
  const [tries, waiting] = [held.failed_tries, held.waiting_on_person]
  if (!isCount(tries) || typeof waiting !== 'boolean') throw roadError('road-refused', unreadable)
  return { failedTries: tries, waitingOnPerson: waiting }
}

/** The reads of the road: what the server approved, and how the fix-it loop stands. */
function readers(
  call: (request: Request) => Promise<Response>,
): Pick<RoadClient, 'approvedReleases' | 'fixIt' | 'readRunLog'> {
  return {
    approvedReleases: async (environment) => {
      const response = await call({ method: 'GET', path: environmentPath(environment, 'approved') })
      if (response.status !== 200) throw await refusalOf(response)
      const body = await jsonOf(response)
      return marked(releasesIn(body), body)
    },
    readRunLog: async (environment, bundle) =>
      runLogOf(
        await call({
          method: 'POST',
          path: environmentPath(environment, 'run-log'),
          headers: { 'content-type': bundleType },
          body: bundle,
        }),
      ),
    fixIt: async (environment) => {
      const response = await call({ method: 'GET', path: environmentPath(environment, 'fix-it') })
      if (response.status !== 200) throw await refusalOf(response)
      return fixItIn(await jsonOf(response))
    },
  }
}

/** A client for one recorded server. `server.origin` is checked again with the address rules of policy:send. */
export const roadClientFor: RoadClientFor = (server, fetchWith) => {
  const call = carrier(runtimeOrigin(server.origin), server, fetchWith)
  const put = async (path: string, headers: Record<string, string>, body: Uint8Array | string) =>
    answerFrom(await call({ method: 'PUT', path, headers, body }))
  const client: SourceSending = {
    putSource: (sourceDigest, archive, releaseBundle) =>
      put(
        `/_baori/v1/sources/${sourceDigest}`,
        {
          'content-type': 'application/zstd',
          'baori-release-bundle': Buffer.from(releaseBundle ?? new Uint8Array()).toString(
            'base64url',
          ),
        },
        archive,
      ),
    putDesired: (environment, send) =>
      put(
        environmentPath(environment, 'desired'),
        { 'content-type': desiredType },
        desiredBody(send),
      ),
    putTrustedRoot: (digest, root) =>
      put(`/_baori/v1/trusted-roots/${digest}`, { 'content-type': rootType }, root),
    putPeople: (digest, bundle) =>
      put(`/_baori/v1/people/${digest}`, { 'content-type': bundleType }, bundle),
    putRollback: (environment, bundle) =>
      put(environmentPath(environment, 'rollback'), { 'content-type': bundleType }, bundle),
    putPull: (releaseDigest, bundle) =>
      put(`/_baori/v1/releases/${releaseDigest}/pull`, { 'content-type': bundleType }, bundle),
    ...readers(call),
  }
  return client
}

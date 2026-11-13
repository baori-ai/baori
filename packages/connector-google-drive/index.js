import manifest from './package.json' with { type: 'json' }
import { URL, URLSearchParams } from 'node:url'

/** The Google Drive connector's metadata, the `baori` block of this package's package.json, read as data. */
export const connector = manifest.baori

const named = (value, what) => {
  if (typeof value !== 'string' || value.trim() === '') {
    throw new TypeError(`signInAddress needs ${what}.`)
  }
  return value
}

/**
 * The address a person opens once to sign in to Google Drive for a connection: the OAuth web-server flow asking for
 * the package's one scope, drive.file, with offline access so Google gives the refresh token the guard alone keeps.
 * The state ties the answer to the request that asked for it.
 */
export function signInAddress({ clientId, redirectUri, state }) {
  const address = new URL(connector.signIn.authorize)
  address.search = new URLSearchParams({
    client_id: named(clientId, 'the OAuth client id'),
    redirect_uri: named(redirectUri, 'the redirect address'),
    response_type: 'code',
    scope: connector.signIn.scopes.join(' '),
    access_type: 'offline',
    prompt: 'consent',
    state: named(state, 'a state value'),
  }).toString()
  return address.toString()
}
